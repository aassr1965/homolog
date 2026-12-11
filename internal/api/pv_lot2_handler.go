package api

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/domain"
)

// ComputePSURDueDate calcule l'échéance légale PBRER/PSUR (DLP + 70j si <=12m, DLP + 90j si >12m) ou DSUR (+60j).
func ComputePSURDueDate(reportKind string, dlp time.Time, intervalMonths int) time.Time {
	if strings.EqualFold(strings.TrimSpace(reportKind), "DSUR_MIPH") {
		return dlp.AddDate(0, 0, 60)
	}
	if intervalMonths > 12 {
		return dlp.AddDate(0, 0, 90)
	}
	return dlp.AddDate(0, 0, 70)
}

// AddAlgerianBusinessDays ajoute n jours ouvrables algériens (Dimanche à Jeudi, hors Vendredi/Samedi).
func AddAlgerianBusinessDays(start time.Time, n int) time.Time {
	cur := start
	added := 0
	for added < n {
		cur = cur.AddDate(0, 0, 1)
		if cur.Weekday() == time.Friday || cur.Weekday() == time.Saturday {
			continue
		}
		added++
	}
	return cur
}

// ComputeSignalOrEventDueDate applique les délais BPPV v2.0 (Signal +45j, PSE +5j ouvrables, PASS +12 mois).
func ComputeSignalOrEventDueDate(recordType string, eventDate time.Time) *time.Time {
	switch strings.ToUpper(strings.TrimSpace(recordType)) {
	case "SIGNAL":
		d := eventDate.AddDate(0, 0, 45)
		return &d
	case "PSE_ESI":
		d := AddAlgerianBusinessDays(eventDate, 5)
		return &d
	case "PASS_STUDY":
		d := eventDate.AddDate(1, 0, 0)
		return &d
	default:
		return nil
	}
}

func parseOptDate(s *string) *time.Time {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(*s)); err == nil {
		return &t
	}
	return nil
}

func formatOptDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

// ListRMPs retourne les Plans de Gestion des Risques (PGR), MMR/PPG et Triangle Noir (▼).
func (h *PVHandler) ListRMPs(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, organization_id, rmp_code, product_name, inn_dci, de_number, version_label,
		       cnpm_model_type, submission_circuit, parts_json, has_mmrs, mmr_bilingual_ar_fr,
		       mmr_cnpm_deposit_date, mmr_planned_diff_date, has_patient_card, has_controlled_access,
		       has_ppg, ppg_max_prescription_days, ppg_pregnancy_followup_m,
		       is_black_triangle, black_triangle_start_date, black_triangle_end_date,
		       rcp_notice_mention_verified, status, created_at
		FROM pv_rmp_records WHERE organization_id = $1 ORDER BY created_at DESC LIMIT 100
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	items := make([]domain.PVRMPPlan, 0)
	for rows.Next() {
		var p domain.PVRMPPlan
		var partsRaw []byte
		var depDt, diffDt, btStart, btEnd *time.Time
		if err := rows.Scan(
			&p.ID, &p.OrganizationID, &p.RMPCode, &p.ProductName, &p.INNDCI, &p.DENumber, &p.VersionLabel,
			&p.CNPMModelType, &p.SubmissionCircuit, &partsRaw, &p.HasMMRs, &p.MMRBilingualARFR,
			&depDt, &diffDt, &p.HasPatientCard, &p.HasControlledAccess,
			&p.HasPPG, &p.PPGMaxPrescriptionDays, &p.PPGPregnancyFollowupM,
			&p.IsBlackTriangle, &btStart, &btEnd, &p.RCPNoticeMentionVerified, &p.Status, &p.CreatedAt,
		); err == nil {
			_ = json.Unmarshal(partsRaw, &p.Parts)
			p.MMRCNPMDepositDate = formatOptDate(depDt)
			p.MMRPlannedDiffDate = formatOptDate(diffDt)
			p.BlackTriangleStartDate = formatOptDate(btStart)
			p.BlackTriangleEndDate = formatOptDate(btEnd)
			items = append(items, p)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rmps": items})
}

// CreateRMP enregistre un PGR (3 modèles CNPM) avec contrôles stricts MMR (>=60j AR+FR), PPG (<=30j / +3m) et Triangle Noir ▼ (5 ans).
func (h *PVHandler) CreateRMP(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req domain.PVRMPPlan
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if strings.TrimSpace(req.ProductName) == "" {
		writeJSONError(w, http.StatusBadRequest, "Nom du produit obligatoire")
		return
	}
	// Contrôle MMR BPPV v2.0 : dépôt CNPM >= 60 jours avant diffusion & bilingue AR+FR
	depDt := parseOptDate(req.MMRCNPMDepositDate)
	diffDt := parseOptDate(req.MMRPlannedDiffDate)
	if req.HasMMRs {
		if !req.MMRBilingualARFR {
			writeJSONError(w, http.StatusBadRequest, "Exigence BPPV v2.0 (MMRs) : le matériel éducatif doit impérativement être bilingue Arabe + Français")
			return
		}
		if depDt != nil && diffDt != nil && diffDt.Before(depDt.AddDate(0, 0, 60)) {
			writeJSONError(w, http.StatusBadRequest, "Exigence BPPV v2.0 (MMRs) : le dépôt CNPM doit intervenir au moins 60 jours avant la diffusion prévue")
			return
		}
	}
	// Contrôle PPG (Programme de Prévention de la Grossesse)
	if req.HasPPG {
		if req.PPGMaxPrescriptionDays <= 0 {
			req.PPGMaxPrescriptionDays = 30
		}
		if req.PPGMaxPrescriptionDays > 30 {
			writeJSONError(w, http.StatusBadRequest, "Exigence BPPV v2.0 (PPG) : la durée maximale de prescription ne peut pas dépasser 30 jours")
			return
		}
		if req.PPGPregnancyFollowupM <= 0 {
			req.PPGPregnancyFollowupM = 3
		}
		if req.PPGPregnancyFollowupM < 3 {
			writeJSONError(w, http.StatusBadRequest, "Exigence BPPV v2.0 (PPG) : le registre de suivi grossesse doit couvrir au minimum +3 mois post-traitement")
			return
		}
	} else {
		if req.PPGMaxPrescriptionDays <= 0 {
			req.PPGMaxPrescriptionDays = 30
		}
		if req.PPGPregnancyFollowupM <= 0 {
			req.PPGPregnancyFollowupM = 3
		}
	}
	// Triangle noir inversé ▼ (5 ans à compter de la mise sous surveillance)
	btStart := parseOptDate(req.BlackTriangleStartDate)
	btEnd := parseOptDate(req.BlackTriangleEndDate)
	if req.IsBlackTriangle {
		if btStart == nil {
			now := time.Now().UTC()
			btStart = &now
		}
		if btEnd == nil {
			end := btStart.AddDate(5, 0, 0)
			btEnd = &end
		}
	}

	if strings.TrimSpace(req.CNPMModelType) == "" {
		req.CNPMModelType = "PRESENTATION_ALGERIENNE"
	}
	if strings.TrimSpace(req.SubmissionCircuit) == "" {
		req.SubmissionCircuit = "DOUBLE_ANPP_CNPM"
	}
	if strings.TrimSpace(req.VersionLabel) == "" {
		req.VersionLabel = "1.0"
	}
	id := uuid.New()
	rmpCode := strings.TrimSpace(req.RMPCode)
	if rmpCode == "" {
		rmpCode = fmt.Sprintf("PGR-DZ-%d-%s", time.Now().Year(), strings.ToUpper(id.String()[:6]))
	}
	partsJSON, _ := json.Marshal(req.Parts)

	_, err := h.pool.Exec(r.Context(), `
		INSERT INTO pv_rmp_records (
			id, organization_id, rmp_code, product_name, inn_dci, de_number, version_label,
			cnpm_model_type, submission_circuit, parts_json, has_mmrs, mmr_bilingual_ar_fr,
			mmr_cnpm_deposit_date, mmr_planned_diff_date, has_patient_card, has_controlled_access,
			has_ppg, ppg_max_prescription_days, ppg_pregnancy_followup_m,
			is_black_triangle, black_triangle_start_date, black_triangle_end_date,
			rcp_notice_mention_verified, status, created_by
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,'brouillon',$24
		)
	`, id, user.OrganizationID, rmpCode, strings.TrimSpace(req.ProductName), strings.TrimSpace(req.INNDCI),
		strings.TrimSpace(req.DENumber), strings.TrimSpace(req.VersionLabel), req.CNPMModelType, req.SubmissionCircuit,
		partsJSON, req.HasMMRs, req.MMRBilingualARFR, depDt, diffDt, req.HasPatientCard, req.HasControlledAccess,
		req.HasPPG, req.PPGMaxPrescriptionDays, req.PPGPregnancyFollowupM,
		req.IsBlackTriangle, btStart, btEnd, req.RCPNoticeMentionVerified, user.UserID,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.logPVAudit(r, "PV_RMP_CREATED", "pv_rmp", id.String(), map[string]any{
		"rmp_code":          rmpCode,
		"cnpm_model_type":   req.CNPMModelType,
		"has_ppg":           req.HasPPG,
		"is_black_triangle": req.IsBlackTriangle,
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                      id.String(),
		"rmp_code":                rmpCode,
		"black_triangle_end_date": formatOptDate(btEnd),
	})
}

// ListPSURs liste les rapports périodiques PBRER/PSUR (ICH-E2C(R2)) et DSUR (MIPh).
func (h *PVHandler) ListPSURs(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, organization_id, report_kind, product_name, inn_dci, de_number, periodicity_rule,
		       interval_months, dlp_date, submission_due_date, eu_aligned_date, algeria_annex_completed,
		       sections_completed_cnt, summary_conclusions, status, submitted_at, authority_ack_ref, created_at
		FROM pv_psur_records WHERE organization_id = $1 ORDER BY submission_due_date ASC LIMIT 100
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	items := make([]domain.PVPSURReport, 0)
	for rows.Next() {
		var p domain.PVPSURReport
		var dlp, due time.Time
		var euDt *time.Time
		if err := rows.Scan(
			&p.ID, &p.OrganizationID, &p.ReportKind, &p.ProductName, &p.INNDCI, &p.DENumber, &p.PeriodicityRule,
			&p.IntervalMonths, &dlp, &due, &euDt, &p.AlgeriaAnnexCompleted,
			&p.SectionsCompletedCnt, &p.SummaryConclusions, &p.Status, &p.SubmittedAt, &p.AuthorityAckRef, &p.CreatedAt,
		); err == nil {
			p.DLPDate = dlp.Format("2006-01-02")
			p.SubmissionDueDate = due.Format("2006-01-02")
			p.EUAlignedDate = formatOptDate(euDt)
			items = append(items, p)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"psurs": items})
}

// CreatePSUR enregistre un PBRER/PSUR ou DSUR et calcule automatiquement l'échéance DLP+70j / DLP+90j / DSUR+60j.
func (h *PVHandler) CreatePSUR(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req domain.PVPSURReport
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if strings.TrimSpace(req.ProductName) == "" || strings.TrimSpace(req.DLPDate) == "" {
		writeJSONError(w, http.StatusBadRequest, "Nom du produit et date DLP (Data Lock Point) obligatoires")
		return
	}
	dlp, err := time.Parse("2006-01-02", strings.TrimSpace(req.DLPDate))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Format DLP invalide (YYYY-MM-DD)")
		return
	}
	if req.IntervalMonths <= 0 {
		req.IntervalMonths = 6
	}
	if req.ReportKind != "DSUR_MIPH" {
		req.ReportKind = "PBRER_PSUR"
	}
	if strings.TrimSpace(req.PeriodicityRule) == "" {
		req.PeriodicityRule = "SEMESTRIEL_2ANS"
	}
	due := ComputePSURDueDate(req.ReportKind, dlp, req.IntervalMonths)
	euDt := parseOptDate(req.EUAlignedDate)
	id := uuid.New()

	_, err = h.pool.Exec(r.Context(), `
		INSERT INTO pv_psur_records (
			id, organization_id, report_kind, product_name, inn_dci, de_number, periodicity_rule,
			interval_months, dlp_date, submission_due_date, eu_aligned_date, algeria_annex_completed,
			sections_completed_cnt, summary_conclusions, status, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,'en_redaction',$15)
	`, id, user.OrganizationID, req.ReportKind, strings.TrimSpace(req.ProductName), strings.TrimSpace(req.INNDCI),
		strings.TrimSpace(req.DENumber), req.PeriodicityRule, req.IntervalMonths, dlp, due, euDt,
		req.AlgeriaAnnexCompleted, req.SectionsCompletedCnt, strings.TrimSpace(req.SummaryConclusions), user.UserID,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.logPVAudit(r, "PV_PSUR_CREATED", "pv_psur", id.String(), map[string]any{
		"report_kind":         req.ReportKind,
		"dlp_date":            req.DLPDate,
		"submission_due_date": due.Format("2006-01-02"),
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":                  id.String(),
		"submission_due_date": due.Format("2006-01-02"),
	})
}

// RenderPSURHTML génère l'état imprimable ES-PV-04 (Fiche de couverture & Annexe Nationale Algérie PBRER/PSUR).
func (h *PVHandler) RenderPSURHTML(w http.ResponseWriter, r *http.Request) {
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
	var p domain.PVPSURReport
	var dlp, due time.Time
	var orgName string
	err = h.pool.QueryRow(r.Context(), `
		SELECT p.report_kind, p.product_name, p.inn_dci, p.de_number, p.periodicity_rule,
		       p.interval_months, p.dlp_date, p.submission_due_date, p.algeria_annex_completed,
		       p.sections_completed_cnt, p.summary_conclusions, o.legal_name
		FROM pv_psur_records p JOIN organizations o ON o.id = p.organization_id
		WHERE p.id = $1 AND p.organization_id = $2
	`, id, user.OrganizationID).Scan(
		&p.ReportKind, &p.ProductName, &p.INNDCI, &p.DENumber, &p.PeriodicityRule,
		&p.IntervalMonths, &dlp, &due, &p.AlgeriaAnnexCompleted,
		&p.SectionsCompletedCnt, &p.SummaryConclusions, &orgName,
	)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Rapport PBRER/PSUR introuvable")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!DOCTYPE html>
<html lang="fr"><head><meta charset="UTF-8"><title>ES-PV-04 — %s (%s)</title>
<style>body{font-family:Segoe UI,Arial,sans-serif;color:#0f172a;margin:24px;line-height:1.45;}
.hdr{border-bottom:2px solid #0284c7;padding-bottom:10px;margin-bottom:16px;display:flex;justify-content:space-between;}
table{width:100%%;border-collapse:collapse;margin:12px 0;font-size:13px;}
th,td{border:1px solid #cbd5e1;padding:8px 10px;text-align:left;}
th{background:#f1f5f9;width:36%%;}
@media print{.no-print{display:none;}}</style></head><body>
<div class="no-print" style="margin-bottom:12px;"><button onclick="window.print()" style="padding:8px 14px;background:#0284c7;color:#fff;border:none;border-radius:6px;cursor:pointer;font-weight:700;">🖨️ Imprimer / Enregistrer en PDF (ES-PV-04)</button></div>
<div class="hdr">
  <div><strong>ANPP / CNPM / MIPh — Guide Algérien BPPV v2.0</strong><br>Rapport Périodique de Sécurité (%s)</div>
  <div style="text-align:right;"><strong>ES-PV-04</strong><br><small>ICH-E2C(R2) / ICH-E2F</small></div>
</div>
<h2>Fiche de Soumission &amp; Annexe Nationale Algérie — %s</h2>
<table>
  <tr><th>Titulaire / Exploitant DE</th><td><strong>%s</strong></td></tr>
  <tr><th>Spécialité &amp; DCI</th><td><strong>%s</strong> (%s) — DE n° %s</td></tr>
  <tr><th>Périodicité &amp; Intervalle</th><td>%s (%d mois)</td></tr>
  <tr><th>Data Lock Point (DLP)</th><td>%s</td></tr>
  <tr><th>Échéance Légale de Dépôt</th><td><strong>%s</strong> (DLP + %d jours)</td></tr>
  <tr><th>Avancement 20 Sections &amp; Annexe Algérie</th><td>%d / 20 sections · Annexe Nationale Algérie : %s</td></tr>
  <tr><th>Conclusions Bénéfice / Risque</th><td>%s</td></tr>
</table>
</body></html>`,
		html.EscapeString(p.ReportKind), html.EscapeString(p.ProductName),
		html.EscapeString(p.ReportKind), html.EscapeString(p.ProductName),
		html.EscapeString(orgName), html.EscapeString(p.ProductName), html.EscapeString(p.INNDCI), html.EscapeString(p.DENumber),
		html.EscapeString(p.PeriodicityRule), p.IntervalMonths,
		dlp.Format("02/01/2006"), due.Format("02/01/2006"), int(due.Sub(dlp).Hours()/24),
		p.SectionsCompletedCnt, map[bool]string{true: "Complétée ✅", false: "En attente ⏳"}[p.AlgeriaAnnexCompleted],
		html.EscapeString(p.SummaryConclusions),
	)
}

// ListSignalsAndEvents liste les Signaux (<=45j), PSE (<=5j ouvrables), DHPC AR+FR, PASS & Audits PV.
func (h *PVHandler) ListSignalsAndEvents(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, organization_id, record_type, ref_code, product_name, title, description,
		       detection_method, event_date, due_date, ser_required, dhpc_text_fr, dhpc_text_ar,
		       cnpm_validated, pass_protocol_13pts_ok, audit_horizon, finding_severity,
		       status, submitted_at, cnpm_ack_ref, created_at
		FROM pv_signals_pse_dhpc WHERE organization_id = $1 ORDER BY created_at DESC LIMIT 150
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	items := make([]domain.PVSignalOrEvent, 0)
	for rows.Next() {
		var s domain.PVSignalOrEvent
		var evDt time.Time
		var dueDt *time.Time
		if err := rows.Scan(
			&s.ID, &s.OrganizationID, &s.RecordType, &s.RefCode, &s.ProductName, &s.Title, &s.Description,
			&s.DetectionMethod, &evDt, &dueDt, &s.SERRequired, &s.DHPCTextFR, &s.DHPCTextAR,
			&s.CNPMValidated, &s.PASSProtocol13PtsOK, &s.AuditHorizon, &s.FindingSeverity,
			&s.Status, &s.SubmittedAt, &s.CNPMAckRef, &s.CreatedAt,
		); err == nil {
			s.EventDate = evDt.Format("2006-01-02")
			s.DueDate = formatOptDate(dueDt)
			items = append(items, s)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// CreateSignalOrEvent crée un Signal (<=45j), PSE (<=5j ouvrables), DHPC (bilingue AR+FR obligatoire), PASS ou Audit PV.
func (h *PVHandler) CreateSignalOrEvent(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req domain.PVSignalOrEvent
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	recType := strings.ToUpper(strings.TrimSpace(req.RecordType))
	switch recType {
	case "SIGNAL", "PSE_ESI", "DHPC", "PASS_STUDY", "PV_AUDIT":
	default:
		writeJSONError(w, http.StatusBadRequest, "Type invalide (SIGNAL, PSE_ESI, DHPC, PASS_STUDY, PV_AUDIT)")
		return
	}
	if strings.TrimSpace(req.ProductName) == "" || strings.TrimSpace(req.Title) == "" {
		writeJSONError(w, http.StatusBadRequest, "Nom du produit et intitulé obligatoires")
		return
	}
	if recType == "DHPC" && (strings.TrimSpace(req.DHPCTextFR) == "" || strings.TrimSpace(req.DHPCTextAR) == "") {
		writeJSONError(w, http.StatusBadRequest, "Exigence BPPV v2.0 (DHPC) : les versions Française ET Arabe sont toutes deux obligatoires avant diffusion")
		return
	}

	evDate := time.Now().UTC()
	if strings.TrimSpace(req.EventDate) != "" {
		if t, err := time.Parse("2006-01-02", strings.TrimSpace(req.EventDate)); err == nil {
			evDate = t
		}
	}
	dueDt := ComputeSignalOrEventDueDate(recType, evDate)
	id := uuid.New()
	refCode := strings.TrimSpace(req.RefCode)
	if refCode == "" {
		refCode = fmt.Sprintf("%s-%d-%s", recType, time.Now().Year(), strings.ToUpper(id.String()[:6]))
	}

	_, err := h.pool.Exec(r.Context(), `
		INSERT INTO pv_signals_pse_dhpc (
			id, organization_id, record_type, ref_code, product_name, title, description,
			detection_method, event_date, due_date, ser_required, dhpc_text_fr, dhpc_text_ar,
			cnpm_validated, pass_protocol_13pts_ok, audit_horizon, finding_severity, status, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,'ouvert',$18)
	`, id, user.OrganizationID, recType, refCode, strings.TrimSpace(req.ProductName), strings.TrimSpace(req.Title),
		strings.TrimSpace(req.Description), strings.TrimSpace(req.DetectionMethod), evDate, dueDt, req.SERRequired,
		strings.TrimSpace(req.DHPCTextFR), strings.TrimSpace(req.DHPCTextAR), req.CNPMValidated,
		req.PASSProtocol13PtsOK, strings.TrimSpace(req.AuditHorizon), strings.TrimSpace(req.FindingSeverity), user.UserID,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.logPVAudit(r, "PV_"+recType+"_CREATED", "pv_signal_event", id.String(), map[string]any{
		"ref_code": refCode,
		"due_date": formatOptDate(dueDt),
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":       id.String(),
		"ref_code": refCode,
		"due_date": formatOptDate(dueDt),
	})
}

// RenderDHPCHTML génère la Communication Directe aux Professionnels de Santé bilingue AR + FR (ES-PV-05).
func (h *PVHandler) RenderDHPCHTML(w http.ResponseWriter, r *http.Request) {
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
	var refCode, prod, title, txtFR, txtAR, orgName string
	var validated bool
	err = h.pool.QueryRow(r.Context(), `
		SELECT s.ref_code, s.product_name, s.title, s.dhpc_text_fr, s.dhpc_text_ar, s.cnpm_validated, o.legal_name
		FROM pv_signals_pse_dhpc s JOIN organizations o ON o.id = s.organization_id
		WHERE s.id = $1 AND s.organization_id = $2 AND s.record_type = 'DHPC'
	`, id, user.OrganizationID).Scan(&refCode, &prod, &title, &txtFR, &txtAR, &validated, &orgName)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "DHPC introuvable")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!DOCTYPE html>
<html lang="fr"><head><meta charset="UTF-8"><title>ES-PV-05 — DHPC Bilingue AR+FR (%s)</title>
<style>body{font-family:Segoe UI,Tahoma,Arial,sans-serif;color:#0f172a;margin:24px;line-height:1.55;}
.hdr{border-bottom:2px solid #dc2626;padding-bottom:10px;margin-bottom:16px;display:flex;justify-content:space-between;}
.grid{display:grid;grid-template-columns:1fr 1fr;gap:18px;}
.box{border:1px solid #cbd5e1;border-radius:8px;padding:14px;background:#fff;}
.ar{direction:rtl;text-align:right;font-family:'Segoe UI',Tahoma,sans-serif;}
@media print{.no-print{display:none;}}</style></head><body>
<div class="no-print" style="margin-bottom:12px;"><button onclick="window.print()" style="padding:8px 14px;background:#dc2626;color:#fff;border:none;border-radius:6px;cursor:pointer;font-weight:700;">🖨️ Imprimer / Enregistrer en PDF (ES-PV-05 DHPC)</button></div>
<div class="hdr">
  <div><strong>INFORMATION IMPORTANTE DE PHARMACOVIGILANCE (DHPC)</strong><br>En accord avec le CNPM &amp; l'ANPP — %s</div>
  <div style="text-align:right;"><strong>ES-PV-05</strong><br><small>Réf : %s · Validation CNPM : %s</small></div>
</div>
<h2 style="margin:0 0 12px 0;">%s — %s</h2>
<div class="grid">
  <div class="box"><h3>Version Française</h3><p style="white-space:pre-wrap;">%s</p></div>
  <div class="box ar"><h3>النسخة العربية</h3><p style="white-space:pre-wrap;">%s</p></div>
</div>
</body></html>`,
		html.EscapeString(refCode), html.EscapeString(orgName), html.EscapeString(refCode),
		map[bool]string{true: "Validée ✅", false: "En attente ⏳"}[validated],
		html.EscapeString(prod), html.EscapeString(title),
		html.EscapeString(txtFR), html.EscapeString(txtAR),
	)
}
