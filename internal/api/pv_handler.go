package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/audit"
	"homolog/internal/domain"
)

// PVHandler gère le module Pharmacovigilance Complète (BPPV v2.0 — Arrêté du 10/09/2025).
type PVHandler struct {
	pool     *pgxpool.Pool
	auditSvc *audit.Service
}

// NewPVHandler initialise le handler Pharmacovigilance BPPV v2.0.
func NewPVHandler(pool *pgxpool.Pool, auditSvc *audit.Service) *PVHandler {
	return &PVHandler{pool: pool, auditSvc: auditSvc}
}

func (h *PVHandler) logPVAudit(r *http.Request, action, entityType, entityID string, details map[string]any) {
	if h.auditSvc == nil {
		return
	}
	user := GetSessionUser(r.Context())
	if user == nil {
		return
	}
	_, _ = h.auditSvc.Log(context.Background(), &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         action,
		EntityType:     entityType,
		EntityID:       entityID,
		Details:        details,
		IPAddress:      getClientIP(r),
		UserAgent:      r.UserAgent(),
	})
}

func computeQPPVAlerts(p *domain.PVQPPVProfile) []string {
	alerts := make([]string, 0)
	if strings.TrimSpace(p.FullName) == "" {
		alerts = append(alerts, "QPPV / RLPV Algérie non encore désigné (obligatoire BPPV v2.0)")
	}
	if !p.ResidesInAlgeria {
		alerts = append(alerts, "Non-conformité BPPV v2.0 : le QPPV / RLPV doit résider en Algérie")
	}
	if p.IsMultinational && !p.IsFullTime {
		alerts = append(alerts, "Non-conformité BPPV v2.0 : temps plein obligatoire pour le RLPV d'une multinationale")
	}
	if p.ExperienceYears < 2.0 && (p.TransitionalPeriodEnd == nil || strings.TrimSpace(*p.TransitionalPeriodEnd) == "") {
		alerts = append(alerts, "Expérience < 2 ans : renseigner la date de fin de période transitoire (2 ans max)")
	}
	if strings.TrimSpace(p.OnCallPhone247) == "" {
		alerts = append(alerts, "Numéro d'astreinte téléphonique 24h/24 manquant")
	}
	if p.LastTrainingDate != nil && strings.TrimSpace(*p.LastTrainingDate) != "" {
		if dt, err := time.Parse("2006-01-02", *p.LastTrainingDate); err == nil {
			if time.Since(dt) > 730*24*time.Hour {
				alerts = append(alerts, "Formation continue biennale PV échue (> 2 ans)")
			}
		}
	}
	if len(p.CNPMEReportingUsers) > 3 {
		alerts = append(alerts, "Plafond dépassé : maximum 3 utilisateurs désignés sur e-Reporting CNPM")
	}
	return alerts
}

// GetQPPVProfile retourne le dossier nominatif QPPV / RLPV Algérie.
func (h *PVHandler) GetQPPVProfile(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	p, err := h.fetchQPPVProfile(r.Context(), user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *PVHandler) fetchQPPVProfile(ctx context.Context, orgID uuid.UUID) (*domain.PVQPPVProfile, error) {
	p := &domain.PVQPPVProfile{
		OrganizationID:       orgID,
		Qualification:        "Docteur en Pharmacie",
		ResidesInAlgeria:     true,
		IsFullTime:           true,
		ExperienceYears:      2.0,
		PerformanceTargetPct: 90.0,
		CNPMEReportingUsers:  []string{},
	}
	var usersRaw []byte
	var transEnd, lastTrain, lastNotif *time.Time
	err := h.pool.QueryRow(ctx, `
		SELECT full_name, qualification, resides_in_algeria, is_multinational, is_full_time,
		       experience_years, transitional_period_end, last_training_date, on_call_phone_24_7,
		       email, backup_qppv_name, backup_qppv_phone, cnpm_ereporting_users,
		       delegation_contracts, performance_target_pct, bcp_summary, last_change_notified_at, updated_at
		FROM pv_qppv_profiles WHERE organization_id = $1
	`, orgID).Scan(
		&p.FullName, &p.Qualification, &p.ResidesInAlgeria, &p.IsMultinational, &p.IsFullTime,
		&p.ExperienceYears, &transEnd, &lastTrain, &p.OnCallPhone247,
		&p.Email, &p.BackupQPPVName, &p.BackupQPPVPhone, &usersRaw,
		&p.DelegationContracts, &p.PerformanceTargetPct, &p.BCPSummary, &lastNotif, &p.UpdatedAt,
	)
	if err == nil {
		_ = json.Unmarshal(usersRaw, &p.CNPMEReportingUsers)
		if transEnd != nil {
			s := transEnd.Format("2006-01-02")
			p.TransitionalPeriodEnd = &s
		}
		if lastTrain != nil {
			s := lastTrain.Format("2006-01-02")
			p.LastTrainingDate = &s
		}
		if lastNotif != nil {
			s := lastNotif.Format("2006-01-02")
			p.LastChangeNotifiedAt = &s
		}
	}
	p.ComplianceAlerts = computeQPPVAlerts(p)
	return p, nil
}

// UpsertQPPVProfile enregistre ou met à jour la fiche QPPV / RLPV Algérie.
func (h *PVHandler) UpsertQPPVProfile(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req domain.PVQPPVProfile
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	// Contrôle strict BPPV v2.0 : max 3 utilisateurs e-Reporting CNPM
	cleanUsers := make([]string, 0, len(req.CNPMEReportingUsers))
	for _, u := range req.CNPMEReportingUsers {
		if trimmed := strings.TrimSpace(u); trimmed != "" {
			cleanUsers = append(cleanUsers, trimmed)
		}
	}
	if len(cleanUsers) > 3 {
		writeJSONError(w, http.StatusBadRequest, "Règle CNPM (BPPV v2.0) : maximum 3 utilisateurs désignés autorisés sur e-Reporting")
		return
	}
	if req.PerformanceTargetPct <= 0 {
		req.PerformanceTargetPct = 90.0
	}
	usersJSON, _ := json.Marshal(cleanUsers)
	var transEnd, lastTrain, lastNotif *time.Time
	if req.TransitionalPeriodEnd != nil && strings.TrimSpace(*req.TransitionalPeriodEnd) != "" {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(*req.TransitionalPeriodEnd)); err == nil {
			transEnd = &t
		}
	}
	if req.LastTrainingDate != nil && strings.TrimSpace(*req.LastTrainingDate) != "" {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(*req.LastTrainingDate)); err == nil {
			lastTrain = &t
		}
	}
	if req.LastChangeNotifiedAt != nil && strings.TrimSpace(*req.LastChangeNotifiedAt) != "" {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(*req.LastChangeNotifiedAt)); err == nil {
			lastNotif = &t
		}
	}

	_, err := h.pool.Exec(r.Context(), `
		INSERT INTO pv_qppv_profiles (
			organization_id, full_name, qualification, resides_in_algeria, is_multinational, is_full_time,
			experience_years, transitional_period_end, last_training_date, on_call_phone_24_7,
			email, backup_qppv_name, backup_qppv_phone, cnpm_ereporting_users,
			delegation_contracts, performance_target_pct, bcp_summary, last_change_notified_at,
			updated_by, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,NOW())
		ON CONFLICT (organization_id) DO UPDATE SET
			full_name = EXCLUDED.full_name,
			qualification = EXCLUDED.qualification,
			resides_in_algeria = EXCLUDED.resides_in_algeria,
			is_multinational = EXCLUDED.is_multinational,
			is_full_time = EXCLUDED.is_full_time,
			experience_years = EXCLUDED.experience_years,
			transitional_period_end = EXCLUDED.transitional_period_end,
			last_training_date = EXCLUDED.last_training_date,
			on_call_phone_24_7 = EXCLUDED.on_call_phone_24_7,
			email = EXCLUDED.email,
			backup_qppv_name = EXCLUDED.backup_qppv_name,
			backup_qppv_phone = EXCLUDED.backup_qppv_phone,
			cnpm_ereporting_users = EXCLUDED.cnpm_ereporting_users,
			delegation_contracts = EXCLUDED.delegation_contracts,
			performance_target_pct = EXCLUDED.performance_target_pct,
			bcp_summary = EXCLUDED.bcp_summary,
			last_change_notified_at = EXCLUDED.last_change_notified_at,
			updated_by = EXCLUDED.updated_by,
			updated_at = NOW()
	`, user.OrganizationID, strings.TrimSpace(req.FullName), strings.TrimSpace(req.Qualification),
		req.ResidesInAlgeria, req.IsMultinational, req.IsFullTime, req.ExperienceYears,
		transEnd, lastTrain, strings.TrimSpace(req.OnCallPhone247), strings.TrimSpace(req.Email),
		strings.TrimSpace(req.BackupQPPVName), strings.TrimSpace(req.BackupQPPVPhone), usersJSON,
		strings.TrimSpace(req.DelegationContracts), req.PerformanceTargetPct, strings.TrimSpace(req.BCPSummary),
		lastNotif, user.UserID,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.logPVAudit(r, "PV_QPPV_UPDATED", "pv_qppv_profile", user.OrganizationID.String(), map[string]any{
		"full_name":              req.FullName,
		"resides_in_algeria":     req.ResidesInAlgeria,
		"cnpm_users_count":       len(cleanUsers),
		"performance_target_pct": req.PerformanceTargetPct,
	})

	p, _ := h.fetchQPPVProfile(r.Context(), user.OrganizationID)
	writeJSON(w, http.StatusOK, p)
}

// GetPSMF retourne le PSMF structuré (7 sections + 9 Annexes A-I) et le Logbook 5 ans.
func (h *PVHandler) GetPSMF(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rec, err := h.fetchPSMF(r.Context(), user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (h *PVHandler) fetchPSMF(ctx context.Context, orgID uuid.UUID) (*domain.PVPSMFRecord, error) {
	rec := &domain.PVPSMFRecord{
		OrganizationID:     orgID,
		PSMFCode:           "PSMF-DZ-001",
		VersionLabel:       "1.0",
		ScopeMode:          "NATIONAL_ALGERIE",
		Status:             "brouillon",
		RetentionYearsPost: 5,
		Sections:           map[string]string{},
		Annexes:            map[string]string{},
		Logbook:            []domain.PVPSMFLogEntry{},
	}
	var secRaw, annRaw []byte
	err := h.pool.QueryRow(ctx, `
		SELECT psmf_code, version_label, scope_mode, global_psmf_ref, status,
		       retention_years_post_end, anpp_summary_text, sections_json, annexes_json, signed_at, updated_at
		FROM pv_psmf_records WHERE organization_id = $1
	`, orgID).Scan(
		&rec.PSMFCode, &rec.VersionLabel, &rec.ScopeMode, &rec.GlobalPSMFRef, &rec.Status,
		&rec.RetentionYearsPost, &rec.ANPPSummaryText, &secRaw, &annRaw, &rec.SignedAt, &rec.UpdatedAt,
	)
	if err == nil {
		_ = json.Unmarshal(secRaw, &rec.Sections)
		_ = json.Unmarshal(annRaw, &rec.Annexes)
	}
	rows, err := h.pool.Query(ctx, `
		SELECT id, version_label, section_ref, change_summary, reason, changed_by_name, created_at
		FROM pv_psmf_logbook WHERE organization_id = $1 ORDER BY created_at DESC LIMIT 50
	`, orgID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var entry domain.PVPSMFLogEntry
			if scanErr := rows.Scan(&entry.ID, &entry.VersionLabel, &entry.SectionRef, &entry.ChangeSummary, &entry.Reason, &entry.ChangedByName, &entry.CreatedAt); scanErr == nil {
				rec.Logbook = append(rec.Logbook, entry)
			}
		}
	}
	return rec, nil
}

// UpsertPSMF met à jour le PSMF et inscrit automatiquement l'évolution dans le Logbook 5 ans.
func (h *PVHandler) UpsertPSMF(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		PSMFCode        string            `json:"psmf_code"`
		VersionLabel    string            `json:"version_label"`
		ScopeMode       string            `json:"scope_mode"`
		GlobalPSMFRef   string            `json:"global_psmf_ref"`
		Status          string            `json:"status"`
		ANPPSummaryText string            `json:"anpp_summary_text"`
		Sections        map[string]string `json:"sections"`
		Annexes         map[string]string `json:"annexes"`
		ChangeSection   string            `json:"change_section"`
		ChangeSummary   string            `json:"change_summary"`
		ChangeReason    string            `json:"change_reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if strings.TrimSpace(req.PSMFCode) == "" {
		req.PSMFCode = "PSMF-DZ-001"
	}
	if strings.TrimSpace(req.VersionLabel) == "" {
		req.VersionLabel = "1.0"
	}
	if req.ScopeMode != "DUAL_GLOBAL_ALGERIE" {
		req.ScopeMode = "NATIONAL_ALGERIE"
	}
	if req.Status != "en_vigueur" && req.Status != "archive" {
		req.Status = "brouillon"
	}
	secJSON, _ := json.Marshal(req.Sections)
	annJSON, _ := json.Marshal(req.Annexes)

	_, err := h.pool.Exec(r.Context(), `
		INSERT INTO pv_psmf_records (
			organization_id, psmf_code, version_label, scope_mode, global_psmf_ref,
			status, retention_years_post_end, anpp_summary_text, sections_json, annexes_json,
			updated_by, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,5,$7,$8,$9,$10,NOW())
		ON CONFLICT (organization_id) DO UPDATE SET
			psmf_code = EXCLUDED.psmf_code,
			version_label = EXCLUDED.version_label,
			scope_mode = EXCLUDED.scope_mode,
			global_psmf_ref = EXCLUDED.global_psmf_ref,
			status = EXCLUDED.status,
			anpp_summary_text = EXCLUDED.anpp_summary_text,
			sections_json = EXCLUDED.sections_json,
			annexes_json = EXCLUDED.annexes_json,
			updated_by = EXCLUDED.updated_by,
			updated_at = NOW()
	`, user.OrganizationID, strings.TrimSpace(req.PSMFCode), strings.TrimSpace(req.VersionLabel),
		req.ScopeMode, strings.TrimSpace(req.GlobalPSMFRef), req.Status,
		strings.TrimSpace(req.ANPPSummaryText), secJSON, annJSON, user.UserID,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	sectionRef := strings.TrimSpace(req.ChangeSection)
	if sectionRef == "" {
		sectionRef = "PSMF Global"
	}
	changeSummary := strings.TrimSpace(req.ChangeSummary)
	if changeSummary == "" {
		changeSummary = "Mise à jour du PSMF v" + req.VersionLabel
	}
	_, _ = h.pool.Exec(r.Context(), `
		INSERT INTO pv_psmf_logbook (organization_id, version_label, section_ref, change_summary, reason, changed_by, changed_by_name)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, user.OrganizationID, req.VersionLabel, sectionRef, changeSummary, strings.TrimSpace(req.ChangeReason), user.UserID, user.Email)

	h.logPVAudit(r, "PV_PSMF_UPDATED", "pv_psmf", user.OrganizationID.String(), map[string]any{
		"version_label": req.VersionLabel,
		"scope_mode":    req.ScopeMode,
		"section_ref":   sectionRef,
	})

	rec, _ := h.fetchPSMF(r.Context(), user.OrganizationID)
	writeJSON(w, http.StatusOK, rec)
}

// RenderPSMFSummary rend le Résumé Officiel PSMF (ES-PV-03) imprimable pour l'ANPP.
func (h *PVHandler) RenderPSMFSummary(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var orgName string
	_ = h.pool.QueryRow(r.Context(), `SELECT legal_name FROM organizations WHERE id = $1`, user.OrganizationID).Scan(&orgName)
	qppv, _ := h.fetchQPPVProfile(r.Context(), user.OrganizationID)
	psmf, _ := h.fetchPSMF(r.Context(), user.OrganizationID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(RenderPSMFSummaryHTML(orgName, qppv, psmf)))
}

var fullNameLikePattern = regexp.MustCompile(`^[A-Za-zÀ-ÖØ-öø-ÿ]{3,}\s+[A-Za-zÀ-ÖØ-öø-ÿ]{3,}`)

// ListICSRs retourne la liste des cas ICSR de l'organisation avec statut SLA en temps réel.
func (h *PVHandler) ListICSRs(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, organization_id, worldwide_case_id, case_version, report_type, status, retention_policy,
		       reporting_channel, day_zero, sla_due_at, miph_due_at, submitted_at, cnpm_ack_ref,
		       patient_code_anon, patient_age_value, patient_age_unit, patient_age_group, patient_sex,
		       patient_weight_kg, is_pregnancy_case, parent_case_ref,
		       reporter_qualification, reporter_wilaya, reporter_institution, literature_vancouver_ref,
		       suspect_brand_name, suspect_inn_dci, suspect_de_number, is_biological, suspect_batch_number,
		       suspect_dosage, suspect_route, suspect_indication, suspect_idmp_code,
		       action_taken, dechallenge_positive, rechallenge_positive, is_quality_defect,
		       reaction_term, meddra_version, meddra_llt_code, meddra_pt_code, meddra_soc_name,
		       reaction_outcome, is_serious, serious_death, serious_life_threatening, serious_hospitalization,
		       serious_disability, serious_congenital, serious_other_medically, narrative_chronological,
		       oms_umc_score, french_method_score, oms_aefi_score, nullification_reason, created_at, updated_at
		FROM pv_icsr_cases
		WHERE organization_id = $1
		ORDER BY created_at DESC LIMIT 200
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	now := time.Now()
	items := make([]domain.PVICSRCase, 0)
	for rows.Next() {
		var c domain.PVICSRCase
		if err := rows.Scan(
			&c.ID, &c.OrganizationID, &c.WorldwideCaseID, &c.CaseVersion, &c.ReportType, &c.Status, &c.RetentionPolicy,
			&c.ReportingChannel, &c.DayZero, &c.SLADueAt, &c.MIPHDueAt, &c.SubmittedAt, &c.CNPMAckRef,
			&c.PatientCodeAnon, &c.PatientAgeValue, &c.PatientAgeUnit, &c.PatientAgeGroup, &c.PatientSex,
			&c.PatientWeightKg, &c.IsPregnancyCase, &c.ParentCaseRef,
			&c.ReporterQualification, &c.ReporterWilaya, &c.ReporterInstitution, &c.LiteratureVancouverRef,
			&c.SuspectBrandName, &c.SuspectINNDCI, &c.SuspectDENumber, &c.IsBiological, &c.SuspectBatchNumber,
			&c.SuspectDosage, &c.SuspectRoute, &c.SuspectIndication, &c.SuspectIDMPCode,
			&c.ActionTaken, &c.DechallengePositive, &c.RechallengePositive, &c.IsQualityDefect,
			&c.ReactionTerm, &c.MedDRAVersion, &c.MedDRALLTCode, &c.MedDRAPTCode, &c.MedDRASOCName,
			&c.ReactionOutcome, &c.IsSerious, &c.SeriousDeath, &c.SeriousLifeThreatening, &c.SeriousHospitalization,
			&c.SeriousDisability, &c.SeriousCongenital, &c.SeriousOtherMedically, &c.NarrativeChronological,
			&c.OMSUMCScore, &c.FrenchMethodScore, &c.OMSAEFIScore, &c.NullificationReason, &c.CreatedAt, &c.UpdatedAt,
		); err == nil {
			sla := ComputePVSLA(c.ReportingChannel, c.DayZero, c.IsSerious, c.SeriousDeath || c.SeriousLifeThreatening)
			c.SLARuleLabel = sla.SLARuleLabel
			c.SLAStatus = ComputePVSLAStatus(&c, now)
			items = append(items, c)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"cases": items})
}

// CreateICSR enregistre un nouveau cas ICSR en appliquant les 4 critères ICH-E2D,
// l'anonymisation Loi 18-07/25-11, la règle biologique (nom + lot) et le moteur SLA BPPV v2.0.
func (h *PVHandler) CreateICSR(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req domain.PVICSRCase
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}

	// Validation des 4 critères minimes ICH-E2D (BPPV v2.0)
	patientCode := strings.TrimSpace(req.PatientCodeAnon)
	if patientCode == "" {
		writeJSONError(w, http.StatusBadRequest, "Critère 1 ICH-E2D manquant : code patient anonymisé obligatoire (ex: DZ-PAT-001 ou MSK)")
		return
	}
	if fullNameLikePattern.MatchString(patientCode) {
		writeJSONError(w, http.StatusBadRequest, "Conformité Loi 18-07 / Loi 25-11 : ne jamais saisir le nom complet du patient en clair — utilisez un code anonymisé ou MSK")
		return
	}
	if strings.TrimSpace(req.ReporterQualification) == "" {
		writeJSONError(w, http.StatusBadRequest, "Critère 2 ICH-E2D manquant : qualification du notificateur obligatoire")
		return
	}
	if strings.TrimSpace(req.SuspectBrandName) == "" {
		writeJSONError(w, http.StatusBadRequest, "Critère 3 ICH-E2D manquant : nom commercial du médicament suspect obligatoire")
		return
	}
	if req.IsBiological && strings.TrimSpace(req.SuspectBatchNumber) == "" {
		writeJSONError(w, http.StatusBadRequest, "Exigence BPPV v2.0 (Produits Biologiques / Biosimilaires) : le nom commercial ET le numéro de lot sont strictement obligatoires")
		return
	}
	if strings.TrimSpace(req.ReactionTerm) == "" {
		writeJSONError(w, http.StatusBadRequest, "Critère 4 ICH-E2D manquant : effet indésirable (terme/MedDRA) obligatoire")
		return
	}

	isSerious := req.IsSerious || req.SeriousDeath || req.SeriousLifeThreatening ||
		req.SeriousHospitalization || req.SeriousDisability || req.SeriousCongenital || req.SeriousOtherMedically

	dayZero := req.DayZero
	if dayZero.IsZero() {
		dayZero = time.Now().UTC()
	}
	channel := strings.ToUpper(strings.TrimSpace(req.ReportingChannel))
	if channel != "EUL_URGENCE" && channel != "ESSAI_CLINIQUE_SUSAR" {
		channel = "POST_AMM"
	}
	sla := ComputePVSLA(channel, dayZero, isSerious, req.SeriousDeath || req.SeriousLifeThreatening)

	if strings.TrimSpace(req.MedDRAVersion) == "" {
		req.MedDRAVersion = "27.1"
	}
	if strings.TrimSpace(req.PatientAgeUnit) == "" {
		req.PatientAgeUnit = "a"
	}
	if strings.TrimSpace(req.PatientSex) == "" {
		req.PatientSex = "UNK"
	}
	if strings.TrimSpace(req.OMSUMCScore) == "" {
		req.OMSUMCScore = "Inclassable"
	}

	id := uuid.New()
	worldwideID := strings.TrimSpace(req.WorldwideCaseID)
	if worldwideID == "" {
		worldwideID = fmt.Sprintf("DZ-SANAD-%d-%s", time.Now().Year(), strings.ToUpper(id.String()[:8]))
	}

	_, err := h.pool.Exec(r.Context(), `
		INSERT INTO pv_icsr_cases (
			id, organization_id, worldwide_case_id, case_version, report_type, status, retention_policy,
			reporting_channel, day_zero, sla_due_at, miph_due_at,
			patient_code_anon, patient_age_value, patient_age_unit, patient_age_group, patient_sex,
			patient_weight_kg, is_pregnancy_case, parent_case_ref,
			reporter_qualification, reporter_wilaya, reporter_institution, literature_vancouver_ref,
			suspect_brand_name, suspect_inn_dci, suspect_de_number, is_biological, suspect_batch_number,
			suspect_dosage, suspect_route, suspect_indication, suspect_idmp_code,
			action_taken, dechallenge_positive, rechallenge_positive, is_quality_defect,
			reaction_term, meddra_version, meddra_llt_code, meddra_pt_code, meddra_soc_name,
			reaction_outcome, is_serious, serious_death, serious_life_threatening, serious_hospitalization,
			serious_disability, serious_congenital, serious_other_medically, narrative_chronological,
			oms_umc_score, french_method_score, oms_aefi_score, created_by
		) VALUES (
			$1,$2,$3,1,'initial','brouillon','PERMANENT',
			$4,$5,$6,$7,
			$8,$9,$10,$11,$12,
			$13,$14,$15,
			$16,$17,$18,$19,
			$20,$21,$22,$23,$24,
			$25,$26,$27,$28,
			$29,$30,$31,$32,
			$33,$34,$35,$36,$37,
			$38,$39,$40,$41,$42,
			$43,$44,$45,$46,
			$47,$48,$49,$50
		)
	`, id, user.OrganizationID, worldwideID,
		channel, dayZero, sla.SLADueAt, sla.MIPHDueAt,
		patientCode, req.PatientAgeValue, req.PatientAgeUnit, strings.TrimSpace(req.PatientAgeGroup), strings.ToUpper(strings.TrimSpace(req.PatientSex)),
		req.PatientWeightKg, req.IsPregnancyCase, strings.TrimSpace(req.ParentCaseRef),
		strings.TrimSpace(req.ReporterQualification), strings.TrimSpace(req.ReporterWilaya), strings.TrimSpace(req.ReporterInstitution), strings.TrimSpace(req.LiteratureVancouverRef),
		strings.TrimSpace(req.SuspectBrandName), strings.TrimSpace(req.SuspectINNDCI), strings.TrimSpace(req.SuspectDENumber), req.IsBiological, strings.TrimSpace(req.SuspectBatchNumber),
		strings.TrimSpace(req.SuspectDosage), strings.TrimSpace(req.SuspectRoute), strings.TrimSpace(req.SuspectIndication), strings.TrimSpace(req.SuspectIDMPCode),
		strings.TrimSpace(req.ActionTaken), strings.TrimSpace(req.DechallengePositive), strings.TrimSpace(req.RechallengePositive), req.IsQualityDefect,
		strings.TrimSpace(req.ReactionTerm), strings.TrimSpace(req.MedDRAVersion), strings.TrimSpace(req.MedDRALLTCode), strings.TrimSpace(req.MedDRAPTCode), strings.TrimSpace(req.MedDRASOCName),
		strings.TrimSpace(req.ReactionOutcome), isSerious, req.SeriousDeath, req.SeriousLifeThreatening, req.SeriousHospitalization,
		req.SeriousDisability, req.SeriousCongenital, req.SeriousOtherMedically, strings.TrimSpace(req.NarrativeChronological),
		strings.TrimSpace(req.OMSUMCScore), strings.TrimSpace(req.FrenchMethodScore), strings.TrimSpace(req.OMSAEFIScore), user.UserID,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.logPVAudit(r, "PV_ICSR_CREATED", "pv_icsr", id.String(), map[string]any{
		"worldwide_case_id": worldwideID,
		"channel":           channel,
		"is_serious":        isSerious,
		"is_biological":     req.IsBiological,
		"sla_due_at":        sla.SLADueAt.Format(time.RFC3339),
	})

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                id.String(),
		"worldwide_case_id": worldwideID,
		"is_serious":        isSerious,
		"sla_due_at":        sla.SLADueAt,
		"miph_due_at":       sla.MIPHDueAt,
		"sla_rule_label":    sla.SLARuleLabel,
		"retention_policy":  "PERMANENT",
	})
}

// SubmitICSR marque un ICSR comme transmis au CNPM / CIOMS avec son accusé de réception (GXP-06 : réservé PDT / QPPV / AR).
func (h *PVHandler) SubmitICSR(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !user.HasPermission(string(domain.PermDocApprovePDT)) &&
		user.Role != string(domain.RoleDirecteurTechnique) &&
		user.Role != string(domain.RolePharmacienAssistant) &&
		user.Role != "responsable_ar" &&
		user.Role != "manager_affaires_reglementaires" &&
		user.Role != string(domain.RoleSuperAdminEditeur) {
		writeJSONError(w, http.StatusForbidden, "BPPV v2.0 / GXP-06 : la transmission officielle d'un ICSR au CNPM est réservée au QPPV / Pharmacien DT / Responsable AR")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant ICSR invalide")
		return
	}
	var req struct {
		CNPMAckRef string `json:"cnpm_ack_ref"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	ackRef := strings.TrimSpace(req.CNPMAckRef)
	if ackRef == "" {
		ackRef = "CNPM-ACK-" + time.Now().Format("20060102-1504")
	}

	tag, err := h.pool.Exec(r.Context(), `
		UPDATE pv_icsr_cases
		SET status = 'soumis_cnpm', submitted_at = NOW(), cnpm_ack_ref = $3, validated_by = $4, updated_at = NOW()
		WHERE id = $1 AND organization_id = $2 AND status <> 'annule'
	`, id, user.OrganizationID, ackRef, user.UserID)
	if err != nil || tag.RowsAffected() == 0 {
		writeJSONError(w, http.StatusNotFound, "ICSR introuvable ou annulé")
		return
	}

	h.logPVAudit(r, "PV_ICSR_SUBMITTED", "pv_icsr", id.String(), map[string]any{"cnpm_ack_ref": ackRef})
	writeJSON(w, http.StatusOK, map[string]any{"status": "soumis_cnpm", "cnpm_ack_ref": ackRef})
}

// NullifyICSR annule un ICSR avec motif obligatoire et ré-authentification 21 CFR Part 11 (GXP-06 / BPPV v2.0 — jamais de DELETE).
func (h *PVHandler) NullifyICSR(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !user.HasPermission(string(domain.PermDocApprovePDT)) &&
		user.Role != string(domain.RoleDirecteurTechnique) &&
		user.Role != string(domain.RolePharmacienAssistant) &&
		user.Role != string(domain.RoleSuperAdminEditeur) {
		writeJSONError(w, http.StatusForbidden, "BPPV v2.0 / GXP-06 : l'annulation d'un ICSR est réservée au QPPV / Pharmacien Directeur Technique")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant ICSR invalide")
		return
	}
	var req struct {
		Reason   string `json:"reason"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	reason := strings.TrimSpace(req.Reason)
	if len(reason) < 5 {
		writeJSONError(w, http.StatusBadRequest, "Motif d'annulation obligatoire (≥ 5 caractères) — les ICSRs sont conservés de manière permanente")
		return
	}
	if !verifyElectronicSignatureCredentials(w, r, h.pool, h.auditSvc, user, req.Password, req.TOTPCode, "pv_icsr_nullify", id.String()) {
		return
	}

	tag, err := h.pool.Exec(r.Context(), `
		UPDATE pv_icsr_cases
		SET status = 'annule', report_type = 'nullification', nullification_reason = $3, updated_at = NOW()
		WHERE id = $1 AND organization_id = $2
	`, id, user.OrganizationID, reason)
	if err != nil || tag.RowsAffected() == 0 {
		writeJSONError(w, http.StatusNotFound, "ICSR introuvable")
		return
	}

	h.logPVAudit(r, "PV_ICSR_NULLIFIED", "pv_icsr", id.String(), map[string]any{"reason": reason})
	writeJSON(w, http.StatusOK, map[string]any{"status": "annule", "reason": reason})
}

// ExportICSRE2BXML génère le fichier XML ICH E2B(R3) / ISO 27953-2 (ES-PV-01) pour le CNPM.
func (h *PVHandler) ExportICSRE2BXML(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant ICSR invalide")
		return
	}

	var c domain.PVICSRCase
	var orgName string
	err = h.pool.QueryRow(r.Context(), `
		SELECT c.id, c.worldwide_case_id, c.day_zero, c.patient_code_anon, c.patient_age_value, c.patient_age_unit,
		       c.patient_sex, c.literature_vancouver_ref, c.suspect_brand_name, c.suspect_inn_dci, c.suspect_batch_number,
		       c.suspect_idmp_code, c.reaction_term, c.meddra_version, c.meddra_pt_code, c.is_serious,
		       c.narrative_chronological, c.oms_umc_score, c.french_method_score, c.oms_aefi_score, o.legal_name
		FROM pv_icsr_cases c
		JOIN organizations o ON o.id = c.organization_id
		WHERE c.id = $1 AND c.organization_id = $2
	`, id, user.OrganizationID).Scan(
		&c.ID, &c.WorldwideCaseID, &c.DayZero, &c.PatientCodeAnon, &c.PatientAgeValue, &c.PatientAgeUnit,
		&c.PatientSex, &c.LiteratureVancouverRef, &c.SuspectBrandName, &c.SuspectINNDCI, &c.SuspectBatchNumber,
		&c.SuspectIDMPCode, &c.ReactionTerm, &c.MedDRAVersion, &c.MedDRAPTCode, &c.IsSerious,
		&c.NarrativeChronological, &c.OMSUMCScore, &c.FrenchMethodScore, &c.OMSAEFIScore, &orgName,
	)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "ICSR introuvable")
		return
	}

	xmlOut := GenerateICHE2BR3XML(&c, orgName)
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s_ICH_E2BR3.xml"`, c.WorldwideCaseID))
	_, _ = w.Write([]byte(xmlOut))
}

// ListZeroReports liste les déclarations trimestrielles « Évènements Zéro » (ES-PV-02).
func (h *PVHandler) ListZeroReports(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, organization_id, report_year, report_quarter, icsr_count_in_period,
		       reconciliation_notes, status, submitted_by_name, submitted_at
		FROM pv_zero_reports WHERE organization_id = $1
		ORDER BY report_year DESC, report_quarter DESC
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	items := make([]domain.PVZeroReport, 0)
	for rows.Next() {
		var z domain.PVZeroReport
		if err := rows.Scan(&z.ID, &z.OrganizationID, &z.ReportYear, &z.ReportQuarter, &z.ICSRCountInPeriod,
			&z.ReconciliationNotes, &z.Status, &z.SubmittedByName, &z.SubmittedAt); err == nil {
			items = append(items, z)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": items})
}

// CreateZeroReport enregistre une déclaration trimestrielle « Évènements Zéro » avec comptage automatique des ICSRs du trimestre.
func (h *PVHandler) CreateZeroReport(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		ReportYear          int    `json:"report_year"`
		ReportQuarter       int    `json:"report_quarter"`
		ReconciliationNotes string `json:"reconciliation_notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if req.ReportYear < 2020 || req.ReportQuarter < 1 || req.ReportQuarter > 4 {
		writeJSONError(w, http.StatusBadRequest, "Année ou trimestre invalide (T1 à T4)")
		return
	}
	startMonth := (req.ReportQuarter-1)*3 + 1
	startDate := time.Date(req.ReportYear, time.Month(startMonth), 1, 0, 0, 0, 0, time.UTC)
	endDate := startDate.AddDate(0, 3, 0)

	var icsrCount int
	_ = h.pool.QueryRow(r.Context(), `
		SELECT COUNT(*) FROM pv_icsr_cases
		WHERE organization_id = $1 AND status <> 'annule' AND day_zero >= $2 AND day_zero < $3
	`, user.OrganizationID, startDate, endDate).Scan(&icsrCount)

	var id uuid.UUID
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO pv_zero_reports (organization_id, report_year, report_quarter, icsr_count_in_period, reconciliation_notes, status, submitted_by, submitted_by_name)
		VALUES ($1,$2,$3,$4,$5,'soumis_cnpm',$6,$7)
		ON CONFLICT (organization_id, report_year, report_quarter) DO UPDATE SET
			icsr_count_in_period = EXCLUDED.icsr_count_in_period,
			reconciliation_notes = EXCLUDED.reconciliation_notes,
			submitted_by = EXCLUDED.submitted_by,
			submitted_by_name = EXCLUDED.submitted_by_name,
			submitted_at = NOW()
		RETURNING id
	`, user.OrganizationID, req.ReportYear, req.ReportQuarter, icsrCount, strings.TrimSpace(req.ReconciliationNotes), user.UserID, user.Email).Scan(&id)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.logPVAudit(r, "PV_ZERO_REPORT_SUBMITTED", "pv_zero_report", id.String(), map[string]any{
		"year":       req.ReportYear,
		"quarter":    req.ReportQuarter,
		"icsr_count": icsrCount,
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                   id.String(),
		"report_year":          req.ReportYear,
		"report_quarter":       req.ReportQuarter,
		"icsr_count_in_period": icsrCount,
		"status":               "soumis_cnpm",
	})
}

// RenderZeroReport rend l'attestation trimestrielle imprimable ES-PV-02.
func (h *PVHandler) RenderZeroReport(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}
	var z domain.PVZeroReport
	var orgName string
	err = h.pool.QueryRow(r.Context(), `
		SELECT z.id, z.organization_id, z.report_year, z.report_quarter, z.icsr_count_in_period,
		       z.reconciliation_notes, z.status, z.submitted_by_name, z.submitted_at, o.legal_name
		FROM pv_zero_reports z JOIN organizations o ON o.id = z.organization_id
		WHERE z.id = $1 AND z.organization_id = $2
	`, id, user.OrganizationID).Scan(
		&z.ID, &z.OrganizationID, &z.ReportYear, &z.ReportQuarter, &z.ICSRCountInPeriod,
		&z.ReconciliationNotes, &z.Status, &z.SubmittedByName, &z.SubmittedAt, &orgName,
	)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Déclaration introuvable")
		return
	}
	qppv, _ := h.fetchQPPVProfile(r.Context(), user.OrganizationID)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(RenderZeroReportHTML(orgName, qppv.FullName, &z)))
}

// GetPVDashboard retourne les KPIs synthétiques du module Pharmacovigilance BPPV v2.0.
func (h *PVHandler) GetPVDashboard(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	qppv, _ := h.fetchQPPVProfile(r.Context(), user.OrganizationID)
	psmf, _ := h.fetchPSMF(r.Context(), user.OrganizationID)

	var totalICSR, seriousICSR, overdueSLA, submittedCNPM int
	_ = h.pool.QueryRow(r.Context(), `
		SELECT
			COUNT(*) FILTER (WHERE status <> 'annule'),
			COUNT(*) FILTER (WHERE status <> 'annule' AND is_serious = TRUE),
			COUNT(*) FILTER (WHERE status NOT IN ('soumis_cnpm','annule') AND sla_due_at < NOW()),
			COUNT(*) FILTER (WHERE status = 'soumis_cnpm')
		FROM pv_icsr_cases WHERE organization_id = $1
	`, user.OrganizationID).Scan(&totalICSR, &seriousICSR, &overdueSLA, &submittedCNPM)

	writeJSON(w, http.StatusOK, map[string]any{
		"qppv_name":         qppv.FullName,
		"qppv_alerts_count": len(qppv.ComplianceAlerts),
		"qppv_alerts":       qppv.ComplianceAlerts,
		"psmf_version":      psmf.VersionLabel,
		"psmf_status":       psmf.Status,
		"total_icsr":        totalICSR,
		"serious_icsr":      seriousICSR,
		"overdue_sla":       overdueSLA,
		"submitted_cnpm":    submittedCNPM,
		"retention_rules":   "PSMF +5 ans | Docs PV +10 ans post-DE | ICSRs Permanent",
		"bppv_reference":    "Arrêté interministériel du 10/09/2025 — Guide Algérien BPPV v2.0 (Déc. 2025)",
	})
}
