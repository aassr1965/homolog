package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/audit"
	"homolog/internal/auth"
	"homolog/internal/domain"
	"homolog/internal/repository"
)

// EQMSHandler gère le module optionnel Sanad eQMS (Jalon 3.7 - Décret exécutif 22-247 BPF).
type EQMSHandler struct {
	pool         *pgxpool.Pool
	auditService *audit.Service
	varRepo      *repository.VariationRepository
}

// NewEQMSHandler crée une instance du handler Sanad eQMS.
func NewEQMSHandler(pool *pgxpool.Pool, auditService *audit.Service, varRepo *repository.VariationRepository) *EQMSHandler {
	return &EQMSHandler{
		pool:         pool,
		auditService: auditService,
		varRepo:      varRepo,
	}
}

func (h *EQMSHandler) logAudit(ctx context.Context, user *auth.SessionUser, action, entityType, entityID string, details map[string]any) {
	if h.auditService == nil || user == nil {
		return
	}
	_, _ = h.auditService.Log(ctx, &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         action,
		EntityType:     entityType,
		EntityID:       entityID,
		Details:        details,
	})
}

func eqmsDenyInspector(w http.ResponseWriter, user *auth.SessionUser) bool {
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return true
	}
	if user.Role == string(domain.RoleAuditeurInspecteur) {
		writeJSONError(w, http.StatusForbidden, "Mode Inspecteur ANPP (Lecture Seule) : modification eQMS interdite")
		return true
	}
	return false
}

// verifyEQMSReauth21CFR11 impose la re-saisie du mot de passe (+ TOTP si actif, anti-bruteforce 21 CFR Part 11 §11.200) avant toute clôture scellée.
func (h *EQMSHandler) verifyEQMSReauth21CFR11(w http.ResponseWriter, r *http.Request, user *auth.SessionUser, entityType, entityID string) (string, bool) {
	var req struct {
		Password    string `json:"password"`
		TOTPCode    string `json:"totp_code"`
		Declaration string `json:"declaration"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if !verifyElectronicSignatureCredentials(w, r, h.pool, h.auditService, user, req.Password, req.TOTPCode, entityType, entityID) {
		return "", false
	}
	decl := strings.TrimSpace(req.Declaration)
	if decl == "" {
		decl = "Je certifie la conformité BPF (Décret 22-247) et l'exactitude des données clôturées conformément au 21 CFR Part 11."
	}
	return decl, true
}

// GetOverview retourne les KPIs consolidés du cockpit Sanad eQMS.
func (h *EQMSHandler) GetOverview(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	ctx := r.Context()
	orgID := user.OrganizationID

	var ov domain.EQMSOverview
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM eqms_deviations WHERE organization_id = $1 AND status <> 'cloturee'`, orgID).Scan(&ov.OpenDeviations)
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM eqms_deviations WHERE organization_id = $1 AND status <> 'cloturee' AND severity = 'critique'`, orgID).Scan(&ov.CriticalDeviations)
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM eqms_capas WHERE organization_id = $1 AND status <> 'cloturee'`, orgID).Scan(&ov.OpenCAPAs)
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM eqms_capas WHERE organization_id = $1 AND status <> 'cloturee' AND voe_verified = FALSE`, orgID).Scan(&ov.CAPAsPendingVOE)
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM eqms_change_controls WHERE organization_id = $1 AND status NOT IN ('cloture', 'rejete')`, orgID).Scan(&ov.OpenChangeControls)
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM eqms_change_controls WHERE organization_id = $1 AND linked_variation_id IS NOT NULL`, orgID).Scan(&ov.CCLinkedToVariations)
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM eqms_audits WHERE organization_id = $1 AND status IN ('planifie', 'en_cours')`, orgID).Scan(&ov.PlannedOrActiveAudits)
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM eqms_audit_findings WHERE organization_id = $1 AND status <> 'cloture'`, orgID).Scan(&ov.OpenAuditFindings)
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM eqms_complaints WHERE organization_id = $1 AND status <> 'cloturee'`, orgID).Scan(&ov.OpenComplaints)
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*) FROM eqms_training_records WHERE organization_id = $1 AND status = 'a_lire'`, orgID).Scan(&ov.PendingTrainings)

	var totalTr, doneTr int
	_ = h.pool.QueryRow(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE status = 'lu_atteste') FROM eqms_training_records WHERE organization_id = $1`, orgID).Scan(&totalTr, &doneTr)
	if totalTr > 0 {
		ov.TrainingComplianceRate = float64(doneTr*100) / float64(totalTr)
	} else {
		ov.TrainingComplianceRate = 100.0
	}

	writeJSON(w, http.StatusOK, ov)
}

// =============================================================================
// 1. DÉVIATIONS & NON-CONFORMITÉS BPF
// =============================================================================

func (h *EQMSHandler) ListDeviations(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT d.id, d.organization_id, d.deviation_code, d.title, d.category, d.severity, d.status,
		       d.medicine_id, COALESCE(m.brand_name_fr, ''), d.medical_device_id, COALESCE(dm.commercial_name_fr, ''), d.manufacturing_site_id,
		       d.batch_number, d.description, d.containment_action, d.quarantine_applied,
		       d.root_cause_method, d.root_cause_data, d.impact_assessment,
		       d.ged_document_id, COALESCE(gd.document_code, ''), COALESCE(gd.title_fr, ''),
		       d.reported_by, d.assigned_to, d.closed_by, d.closed_at, d.seal_hash, d.created_at, d.updated_at
		FROM eqms_deviations d
		LEFT JOIN medicines m ON m.id = d.medicine_id
		LEFT JOIN medical_devices dm ON dm.id = d.medical_device_id
		LEFT JOIN ged_documents gd ON gd.id = d.ged_document_id
		WHERE d.organization_id = $1
		ORDER BY d.created_at DESC
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture déviations eQMS: "+err.Error())
		return
	}
	defer rows.Close()

	list := make([]domain.EQMSDeviation, 0)
	for rows.Next() {
		var item domain.EQMSDeviation
		if err := rows.Scan(
			&item.ID, &item.OrganizationID, &item.DeviationCode, &item.Title, &item.Category, &item.Severity, &item.Status,
			&item.MedicineID, &item.MedicineName, &item.MedicalDeviceID, &item.MedicalDeviceName, &item.ManufacturingSiteID,
			&item.BatchNumber, &item.Description, &item.ContainmentAction, &item.QuarantineApplied,
			&item.RootCauseMethod, &item.RootCauseData, &item.ImpactAssessment,
			&item.GEDDocumentID, &item.GEDDocumentCode, &item.GEDDocumentTitle,
			&item.ReportedBy, &item.AssignedTo, &item.ClosedBy, &item.ClosedAt, &item.SealHash, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			continue
		}
		list = append(list, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"deviations": list})
}

func (h *EQMSHandler) CreateDeviation(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	var req struct {
		DeviationCode       string          `json:"deviation_code"`
		Title               string          `json:"title"`
		Category            string          `json:"category"`
		Severity            string          `json:"severity"`
		MedicineID          string          `json:"medicine_id"`
		MedicalDeviceID     string          `json:"medical_device_id"`
		ManufacturingSiteID string          `json:"manufacturing_site_id"`
		BatchNumber         string          `json:"batch_number"`
		Description         string          `json:"description"`
		ContainmentAction   string          `json:"containment_action"`
		QuarantineApplied   bool            `json:"quarantine_applied"`
		RootCauseMethod     string          `json:"root_cause_method"`
		RootCauseData       json.RawMessage `json:"root_cause_data"`
		ImpactAssessment    string          `json:"impact_assessment"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		writeJSONError(w, http.StatusBadRequest, "L'intitulé de la déviation est obligatoire")
		return
	}
	if req.Category == "" {
		req.Category = "production"
	}
	if req.Severity == "" {
		req.Severity = "majeure"
	}
	if req.RootCauseMethod == "" {
		req.RootCauseMethod = "5_whys"
	}
	if len(req.RootCauseData) == 0 {
		req.RootCauseData = json.RawMessage(`{}`)
	}
	code := strings.TrimSpace(req.DeviationCode)
	if code == "" {
		code = fmt.Sprintf("DEV-%d-%s", time.Now().Year(), strings.ToUpper(uuid.New().String()[:6]))
	}

	var medID, dmID, siteID *uuid.UUID
	if id, err := uuid.Parse(req.MedicineID); err == nil {
		medID = &id
	}
	if id, err := uuid.Parse(req.MedicalDeviceID); err == nil {
		dmID = &id
	}
	if id, err := uuid.Parse(req.ManufacturingSiteID); err == nil {
		siteID = &id
	}

	var dev domain.EQMSDeviation
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO eqms_deviations (
			organization_id, deviation_code, title, category, severity, status,
			medicine_id, medical_device_id, manufacturing_site_id, batch_number,
			description, containment_action, quarantine_applied,
			root_cause_method, root_cause_data, impact_assessment, reported_by
		) VALUES ($1, $2, $3, $4, $5, 'ouverte', $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		RETURNING id, organization_id, deviation_code, title, category, severity, status,
		          batch_number, description, containment_action, quarantine_applied,
		          root_cause_method, root_cause_data, impact_assessment, reported_by, created_at, updated_at
	`, user.OrganizationID, code, req.Title, req.Category, req.Severity,
		medID, dmID, siteID, req.BatchNumber, req.Description, req.ContainmentAction,
		req.QuarantineApplied, req.RootCauseMethod, req.RootCauseData, req.ImpactAssessment, user.UserID,
	).Scan(
		&dev.ID, &dev.OrganizationID, &dev.DeviationCode, &dev.Title, &dev.Category, &dev.Severity, &dev.Status,
		&dev.BatchNumber, &dev.Description, &dev.ContainmentAction, &dev.QuarantineApplied,
		&dev.RootCauseMethod, &dev.RootCauseData, &dev.ImpactAssessment, &dev.ReportedBy, &dev.CreatedAt, &dev.UpdatedAt,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur création déviation: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_DEVIATION_CREATED", "eqms_deviations", dev.ID.String(), map[string]any{
		"deviation_code": dev.DeviationCode,
		"severity":       dev.Severity,
		"batch_number":   dev.BatchNumber,
	})
	writeJSON(w, http.StatusCreated, dev)
}

func (h *EQMSHandler) UpdateDeviationInvestigation(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant déviation invalide")
		return
	}
	var req struct {
		Status            string          `json:"status"`
		ContainmentAction string          `json:"containment_action"`
		QuarantineApplied *bool           `json:"quarantine_applied"`
		RootCauseMethod   string          `json:"root_cause_method"`
		RootCauseData     json.RawMessage `json:"root_cause_data"`
		ImpactAssessment  string          `json:"impact_assessment"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if req.Status == "" || req.Status == "cloturee" {
		req.Status = "investigation"
	}
	if len(req.RootCauseData) == 0 {
		req.RootCauseData = json.RawMessage(`{}`)
	}

	tag, err := h.pool.Exec(r.Context(), `
		UPDATE eqms_deviations
		SET status = $1,
		    containment_action = CASE WHEN $2 <> '' THEN $2 ELSE containment_action END,
		    quarantine_applied = COALESCE($3, quarantine_applied),
		    root_cause_method = CASE WHEN $4 <> '' THEN $4 ELSE root_cause_method END,
		    root_cause_data = $5,
		    impact_assessment = CASE WHEN $6 <> '' THEN $6 ELSE impact_assessment END,
		    updated_at = NOW()
		WHERE id = $7 AND organization_id = $8 AND status <> 'cloturee'
	`, req.Status, req.ContainmentAction, req.QuarantineApplied, req.RootCauseMethod, req.RootCauseData, req.ImpactAssessment, id, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur mise à jour investigation: "+err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeJSONError(w, http.StatusNotFound, "Déviation introuvable ou déjà clôturée")
		return
	}
	h.logAudit(r.Context(), user, "EQMS_DEVIATION_INVESTIGATED", "eqms_deviations", id.String(), map[string]any{
		"status":            req.Status,
		"root_cause_method": req.RootCauseMethod,
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": req.Status, "updated": true})
}

func (h *EQMSHandler) CloseDeviation(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant déviation invalide")
		return
	}
	var devCode, status, impact string
	var reportedBy *uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		SELECT deviation_code, status, impact_assessment, reported_by
		FROM eqms_deviations WHERE id = $1 AND organization_id = $2
	`, id, user.OrganizationID).Scan(&devCode, &status, &impact, &reportedBy)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Déviation introuvable")
		return
	}
	if status == "cloturee" {
		writeJSONError(w, http.StatusConflict, "Déviation déjà clôturée et scellée")
		return
	}
	// Garde-fou SoD BPF : le déclarant ne peut pas s'auto-clôturer une déviation
	if reportedBy != nil && *reportedBy == user.UserID {
		writeJSONError(w, http.StatusForbidden, "Ségrégation des tâches (SoD BPF) : le déclarant de la déviation ne peut pas en prononcer la clôture finale")
		return
	}
	decl, ok := h.verifyEQMSReauth21CFR11(w, r, user, "eqms_deviations", id.String())
	if !ok {
		return
	}
	now := time.Now().UTC()
	seal := domain.ComputeEQMSSealHash("DEVIATION_CLOSE", devCode, impact+"|"+decl, user.UserID.String(), now)
	_, err = h.pool.Exec(r.Context(), `
		UPDATE eqms_deviations
		SET status = 'cloturee', closed_by = $1, closed_at = $2, seal_hash = $3, updated_at = NOW()
		WHERE id = $4 AND organization_id = $5
	`, user.UserID, now, seal, id, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur clôture déviation: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_DEVIATION_CLOSED", "eqms_deviations", id.String(), map[string]any{
		"deviation_code": devCode,
		"seal_hash":      seal,
		"declaration":    decl,
		"standard":       "21 CFR Part 11",
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "cloturee", "seal_hash": seal})
}

func (h *EQMSHandler) AttachGEDToDeviation(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant déviation invalide")
		return
	}
	var req struct {
		GEDDocumentID string `json:"ged_document_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	gedID, err := uuid.Parse(strings.TrimSpace(req.GEDDocumentID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant document GED invalide")
		return
	}
	var docCode string
	if err := h.pool.QueryRow(r.Context(), `SELECT document_code FROM ged_documents WHERE id = $1 AND organization_id = $2`, gedID, user.OrganizationID).Scan(&docCode); err != nil {
		writeJSONError(w, http.StatusNotFound, "Document GED introuvable dans cette organisation")
		return
	}
	tag, err := h.pool.Exec(r.Context(), `UPDATE eqms_deviations SET ged_document_id = $1, updated_at = NOW() WHERE id = $2 AND organization_id = $3`, gedID, id, user.OrganizationID)
	if err != nil || tag.RowsAffected() == 0 {
		writeJSONError(w, http.StatusNotFound, "Déviation introuvable")
		return
	}
	h.logAudit(r.Context(), user, "EQMS_DEVIATION_GED_ATTACHED", "eqms_deviations", id.String(), map[string]any{
		"ged_document_id":   gedID.String(),
		"ged_document_code": docCode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"attached": true, "ged_document_id": gedID, "ged_document_code": docCode})
}

func (h *EQMSHandler) OpenCAPAFromDeviation(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant déviation invalide")
		return
	}
	var devCode, devTitle, devDesc, devImpact string
	err = h.pool.QueryRow(r.Context(), `
		SELECT deviation_code, title, description, impact_assessment
		FROM eqms_deviations WHERE id = $1 AND organization_id = $2
	`, id, user.OrganizationID).Scan(&devCode, &devTitle, &devDesc, &devImpact)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Déviation introuvable")
		return
	}
	capaCode := fmt.Sprintf("CAPA-%s-%s", devCode, strings.ToUpper(uuid.New().String()[:4]))
	var capaID uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO eqms_capas (organization_id, capa_code, title, capa_type, source_type, source_id, status, description, root_cause_summary, voe_period_days, created_by)
		VALUES ($1, $2, $3, 'corrective', 'deviation', $4, 'ouverte', $5, $6, 90, $7)
		RETURNING id
	`, user.OrganizationID, capaCode, "CAPA — "+devTitle, id, devDesc, devImpact, user.UserID).Scan(&capaID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur création CAPA depuis déviation: "+err.Error())
		return
	}
	_, _ = h.pool.Exec(r.Context(), `UPDATE eqms_deviations SET status = 'plan_action', updated_at = NOW() WHERE id = $1 AND organization_id = $2 AND status <> 'cloturee'`, id, user.OrganizationID)
	h.logAudit(r.Context(), user, "EQMS_DEVIATION_OPENED_CAPA", "eqms_deviations", id.String(), map[string]any{
		"capa_id":   capaID.String(),
		"capa_code": capaCode,
	})
	writeJSON(w, http.StatusCreated, map[string]any{"capa_id": capaID, "capa_code": capaCode})
}

func (h *EQMSHandler) OpenChangeControlFromDeviation(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant déviation invalide")
		return
	}
	var devCode, devTitle, devDesc, devSeverity string
	var medID, dmID *uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		SELECT deviation_code, title, description, severity, medicine_id, medical_device_id
		FROM eqms_deviations WHERE id = $1 AND organization_id = $2
	`, id, user.OrganizationID).Scan(&devCode, &devTitle, &devDesc, &devSeverity, &medID, &dmID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Déviation introuvable")
		return
	}
	ccCode := fmt.Sprintf("CC-%s-%s", devCode, strings.ToUpper(uuid.New().String()[:4]))
	priority := "majeur"
	risk := "modere"
	switch devSeverity {
	case "critique":
		priority = "critique"
		risk = "eleve"
	case "mineure":
		priority = "mineur"
		risk = "faible"
	}
	var ccID uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO eqms_change_controls (
			organization_id, cc_code, title, change_domain, priority, status,
			description, justification, ich_q9_risk_score, target_medicine_id, target_dm_id, created_by
		) VALUES ($1, $2, $3, 'procede', $4, 'evaluation_risque', $5, $6, $7, $8, $9, $10)
		RETURNING id
	`, user.OrganizationID, ccCode, "Change Control — "+devTitle, priority, devDesc, "Initié suite à la déviation BPF "+devCode, risk, medID, dmID, user.UserID).Scan(&ccID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur création Change Control depuis déviation: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_DEVIATION_OPENED_CC", "eqms_deviations", id.String(), map[string]any{
		"cc_id":   ccID.String(),
		"cc_code": ccCode,
	})
	writeJSON(w, http.StatusCreated, map[string]any{"cc_id": ccID, "cc_code": ccCode})
}

// =============================================================================
// 2. CAPA & VÉRIFICATION D'EFFICACITÉ (VOE BLOQUANTE)
// =============================================================================

func (h *EQMSHandler) ListCAPAs(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, organization_id, capa_code, title, capa_type, source_type, source_id, status,
		       description, root_cause_summary, target_due_date, voe_plan, voe_period_days,
		       voe_verified, voe_result, voe_evidence, voe_verified_by, voe_verified_at,
		       owner_id, created_by, closed_by, closed_at, seal_hash, created_at, updated_at
		FROM eqms_capas
		WHERE organization_id = $1
		ORDER BY created_at DESC
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture CAPA: "+err.Error())
		return
	}
	defer rows.Close()

	capas := make([]domain.EQMSCAPA, 0)
	indexByID := make(map[uuid.UUID]int)
	for rows.Next() {
		var c domain.EQMSCAPA
		if err := rows.Scan(
			&c.ID, &c.OrganizationID, &c.CAPACode, &c.Title, &c.CAPAType, &c.SourceType, &c.SourceID, &c.Status,
			&c.Description, &c.RootCauseSummary, &c.TargetDueDate, &c.VOEPlan, &c.VOEPeriodDays,
			&c.VOEVerified, &c.VOEResult, &c.VOEEvidence, &c.VOEVerifiedBy, &c.VOEVerifiedAt,
			&c.OwnerID, &c.CreatedBy, &c.ClosedBy, &c.ClosedAt, &c.SealHash, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			continue
		}
		c.Actions = []domain.EQMSCAPAAction{}
		indexByID[c.ID] = len(capas)
		capas = append(capas, c)
	}

	actRows, err := h.pool.Query(r.Context(), `
		SELECT id, organization_id, capa_id, action_title, department, assignee_name, due_date, status, evidence_note, completed_by, completed_at, created_at
		FROM eqms_capa_actions
		WHERE organization_id = $1
		ORDER BY created_at ASC
	`, user.OrganizationID)
	if err == nil {
		defer actRows.Close()
		for actRows.Next() {
			var a domain.EQMSCAPAAction
			if err := actRows.Scan(&a.ID, &a.OrganizationID, &a.CAPAID, &a.ActionTitle, &a.Department, &a.AssigneeName, &a.DueDate, &a.Status, &a.EvidenceNote, &a.CompletedBy, &a.CompletedAt, &a.CreatedAt); err == nil {
				if idx, ok := indexByID[a.CAPAID]; ok {
					capas[idx].Actions = append(capas[idx].Actions, a)
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"capas": capas})
}

func (h *EQMSHandler) CreateCAPA(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	var req struct {
		CAPACode         string `json:"capa_code"`
		Title            string `json:"title"`
		CAPAType         string `json:"capa_type"`
		SourceType       string `json:"source_type"`
		SourceID         string `json:"source_id"`
		Description      string `json:"description"`
		RootCauseSummary string `json:"root_cause_summary"`
		TargetDueDate    string `json:"target_due_date"`
		VOEPlan          string `json:"voe_plan"`
		VOEPeriodDays    int    `json:"voe_period_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		writeJSONError(w, http.StatusBadRequest, "L'intitulé de la CAPA est obligatoire")
		return
	}
	if req.CAPAType == "" {
		req.CAPAType = "corrective"
	}
	if req.SourceType == "" {
		req.SourceType = "deviation"
	}
	if req.VOEPeriodDays <= 0 {
		req.VOEPeriodDays = 90
	}
	code := strings.TrimSpace(req.CAPACode)
	if code == "" {
		code = fmt.Sprintf("CAPA-%d-%s", time.Now().Year(), strings.ToUpper(uuid.New().String()[:6]))
	}
	var sourceID *uuid.UUID
	if id, err := uuid.Parse(req.SourceID); err == nil {
		sourceID = &id
	}
	var dueDate *time.Time
	if req.TargetDueDate != "" {
		if t, err := time.Parse("2006-01-02", req.TargetDueDate); err == nil {
			dueDate = &t
		}
	}

	var capa domain.EQMSCAPA
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO eqms_capas (
			organization_id, capa_code, title, capa_type, source_type, source_id, status,
			description, root_cause_summary, target_due_date, voe_plan, voe_period_days, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, 'ouverte', $7, $8, $9, $10, $11, $12)
		RETURNING id, organization_id, capa_code, title, capa_type, source_type, source_id, status,
		          description, root_cause_summary, target_due_date, voe_plan, voe_period_days,
		          voe_verified, created_by, created_at, updated_at
	`, user.OrganizationID, code, req.Title, req.CAPAType, req.SourceType, sourceID,
		req.Description, req.RootCauseSummary, dueDate, req.VOEPlan, req.VOEPeriodDays, user.UserID,
	).Scan(
		&capa.ID, &capa.OrganizationID, &capa.CAPACode, &capa.Title, &capa.CAPAType, &capa.SourceType, &capa.SourceID, &capa.Status,
		&capa.Description, &capa.RootCauseSummary, &capa.TargetDueDate, &capa.VOEPlan, &capa.VOEPeriodDays,
		&capa.VOEVerified, &capa.CreatedBy, &capa.CreatedAt, &capa.UpdatedAt,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur création CAPA: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_CAPA_CREATED", "eqms_capas", capa.ID.String(), map[string]any{
		"capa_code":   capa.CAPACode,
		"source_type": capa.SourceType,
	})
	writeJSON(w, http.StatusCreated, capa)
}

func (h *EQMSHandler) AddCAPAAction(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	capaID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant CAPA invalide")
		return
	}
	var req struct {
		ActionTitle  string `json:"action_title"`
		Department   string `json:"department"`
		AssigneeName string `json:"assignee_name"`
		DueDate      string `json:"due_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if strings.TrimSpace(req.ActionTitle) == "" {
		writeJSONError(w, http.StatusBadRequest, "L'intitulé de l'action est obligatoire")
		return
	}
	if req.Department == "" {
		req.Department = "AQ"
	}
	var due *time.Time
	if req.DueDate != "" {
		if t, err := time.Parse("2006-01-02", req.DueDate); err == nil {
			due = &t
		}
	}

	var act domain.EQMSCAPAAction
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO eqms_capa_actions (organization_id, capa_id, action_title, department, assignee_name, due_date, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'a_faire')
		RETURNING id, organization_id, capa_id, action_title, department, assignee_name, due_date, status, evidence_note, created_at
	`, user.OrganizationID, capaID, strings.TrimSpace(req.ActionTitle), req.Department, req.AssigneeName, due).Scan(
		&act.ID, &act.OrganizationID, &act.CAPAID, &act.ActionTitle, &act.Department, &act.AssigneeName, &act.DueDate, &act.Status, &act.EvidenceNote, &act.CreatedAt,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur ajout action CAPA: "+err.Error())
		return
	}
	_, _ = h.pool.Exec(r.Context(), `UPDATE eqms_capas SET status = 'en_cours', updated_at = NOW() WHERE id = $1 AND organization_id = $2 AND status = 'ouverte'`, capaID, user.OrganizationID)
	writeJSON(w, http.StatusCreated, act)
}

func (h *EQMSHandler) UpdateCAPAAction(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	capaID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant CAPA invalide")
		return
	}
	actionID, err := uuid.Parse(chi.URLParam(r, "actionId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant action invalide")
		return
	}
	var req struct {
		Status       string `json:"status"`
		EvidenceNote string `json:"evidence_note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	var compBy *uuid.UUID
	var compAt *time.Time
	if req.Status == "terminee" {
		now := time.Now().UTC()
		compBy = &user.UserID
		compAt = &now
	}
	tag, err := h.pool.Exec(r.Context(), `
		UPDATE eqms_capa_actions
		SET status = $1, evidence_note = $2, completed_by = $3, completed_at = $4
		WHERE id = $5 AND capa_id = $6 AND organization_id = $7
	`, req.Status, req.EvidenceNote, compBy, compAt, actionID, capaID, user.OrganizationID)
	if err != nil || tag.RowsAffected() == 0 {
		writeJSONError(w, http.StatusNotFound, "Action CAPA introuvable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": true, "status": req.Status})
}

func (h *EQMSHandler) VerifyCAPAVOE(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant CAPA invalide")
		return
	}
	var req struct {
		VOEResult   string `json:"voe_result"`
		VOEEvidence string `json:"voe_evidence"`
		Passed      bool   `json:"passed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if strings.TrimSpace(req.VOEResult) == "" {
		writeJSONError(w, http.StatusBadRequest, "Le résultat documenté de la Vérification d'Efficacité (VOE) est obligatoire")
		return
	}
	now := time.Now().UTC()
	nextStatus := "voe_requise"
	if req.Passed {
		nextStatus = "voe_validee"
	}
	tag, err := h.pool.Exec(r.Context(), `
		UPDATE eqms_capas
		SET voe_verified = $1, voe_result = $2, voe_evidence = $3, voe_verified_by = $4, voe_verified_at = $5,
		    status = $6, updated_at = NOW()
		WHERE id = $7 AND organization_id = $8 AND status <> 'cloturee'
	`, req.Passed, req.VOEResult, req.VOEEvidence, user.UserID, now, nextStatus, id, user.OrganizationID)
	if err != nil || tag.RowsAffected() == 0 {
		writeJSONError(w, http.StatusNotFound, "CAPA introuvable ou déjà clôturée")
		return
	}
	h.logAudit(r.Context(), user, "EQMS_CAPA_VOE_VERIFIED", "eqms_capas", id.String(), map[string]any{
		"voe_verified": req.Passed,
		"voe_result":   req.VOEResult,
	})
	writeJSON(w, http.StatusOK, map[string]any{"voe_verified": req.Passed, "status": nextStatus})
}

func (h *EQMSHandler) CloseCAPA(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant CAPA invalide")
		return
	}
	var capaCode, status, voeResult string
	var voeVerified bool
	var createdBy *uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		SELECT capa_code, status, voe_verified, voe_result, created_by
		FROM eqms_capas WHERE id = $1 AND organization_id = $2
	`, id, user.OrganizationID).Scan(&capaCode, &status, &voeVerified, &voeResult, &createdBy)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "CAPA introuvable")
		return
	}
	if status == "cloturee" {
		writeJSONError(w, http.StatusConflict, "CAPA déjà clôturée")
		return
	}
	if !voeVerified {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": "Clôture bloquée (BPF / 21 CFR Part 11) : la Vérification d'Efficacité (VOE) doit être validée avant clôture définitive.",
			"code":  "VOE_REQUIRED",
		})
		return
	}
	// LOG-03 : vérifier qu'aucune action CAPA n'est encore ouverte avant clôture définitive
	var openActions int
	if err := h.pool.QueryRow(r.Context(), `
		SELECT COUNT(*) FROM eqms_capa_actions
		WHERE capa_id = $1 AND organization_id = $2 AND status <> 'terminee'
	`, id, user.OrganizationID).Scan(&openActions); err == nil && openActions > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":        fmt.Sprintf("Clôture bloquée (BPF / LOG-03) : %d action(s) CAPA ne sont pas encore au statut 'terminee'.", openActions),
			"code":         "CAPA_ACTIONS_OPEN",
			"open_actions": openActions,
		})
		return
	}
	if createdBy != nil && *createdBy == user.UserID {
		writeJSONError(w, http.StatusForbidden, "Ségrégation des tâches (SoD BPF) : l'initiateur de la CAPA ne peut pas en prononcer la clôture finale")
		return
	}
	decl, ok := h.verifyEQMSReauth21CFR11(w, r, user, "eqms_capas", id.String())
	if !ok {
		return
	}
	now := time.Now().UTC()
	seal := domain.ComputeEQMSSealHash("CAPA_CLOSE", capaCode, voeResult+"|"+decl, user.UserID.String(), now)
	_, err = h.pool.Exec(r.Context(), `
		UPDATE eqms_capas
		SET status = 'cloturee', closed_by = $1, closed_at = $2, seal_hash = $3, updated_at = NOW()
		WHERE id = $4 AND organization_id = $5
	`, user.UserID, now, seal, id, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur clôture CAPA: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_CAPA_CLOSED", "eqms_capas", id.String(), map[string]any{
		"capa_code":   capaCode,
		"seal_hash":   seal,
		"declaration": decl,
		"standard":    "21 CFR Part 11",
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "cloturee", "seal_hash": seal})
}

// =============================================================================
// 3. CHANGE CONTROL INTERNE BPF & PASSERELLE 1-CLIC VERS SANAD VARIATIONS
// =============================================================================

func (h *EQMSHandler) ListChangeControls(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT cc.id, cc.organization_id, cc.cc_code, cc.title, cc.change_domain, cc.priority, cc.status,
		       cc.description, cc.current_state, cc.proposed_state, cc.justification,
		       cc.ich_q9_risk_score, cc.ich_q9_assessment, cc.reviews,
		       cc.regulatory_impact, cc.regulatory_pathway, cc.target_medicine_id, COALESCE(m.brand_name_fr, ''),
		       cc.target_dm_id, COALESCE(dm.commercial_name_fr, ''), cc.variation_rubrique_code, cc.variation_classification,
		       cc.linked_variation_id, cc.block_closure_until_anpp, cc.anpp_approved, cc.anpp_approval_ref,
		       cc.created_by, cc.approved_by, cc.approved_at, cc.closed_by, cc.closed_at, cc.seal_hash,
		       cc.created_at, cc.updated_at
		FROM eqms_change_controls cc
		LEFT JOIN medicines m ON m.id = cc.target_medicine_id
		LEFT JOIN medical_devices dm ON dm.id = cc.target_dm_id
		WHERE cc.organization_id = $1
		ORDER BY cc.created_at DESC
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture Change Controls: "+err.Error())
		return
	}
	defer rows.Close()

	list := make([]domain.EQMSChangeControl, 0)
	for rows.Next() {
		var cc domain.EQMSChangeControl
		if err := rows.Scan(
			&cc.ID, &cc.OrganizationID, &cc.CCCode, &cc.Title, &cc.ChangeDomain, &cc.Priority, &cc.Status,
			&cc.Description, &cc.CurrentState, &cc.ProposedState, &cc.Justification,
			&cc.ICHQ9RiskScore, &cc.ICHQ9Assessment, &cc.Reviews,
			&cc.RegulatoryImpact, &cc.RegulatoryPathway, &cc.TargetMedicineID, &cc.TargetMedicineName,
			&cc.TargetDMID, &cc.TargetDMName, &cc.VariationRubriqueCode, &cc.VariationClassification,
			&cc.LinkedVariationID, &cc.BlockClosureUntilANPP, &cc.ANPPApproved, &cc.ANPPApprovalRef,
			&cc.CreatedBy, &cc.ApprovedBy, &cc.ApprovedAt, &cc.ClosedBy, &cc.ClosedAt, &cc.SealHash,
			&cc.CreatedAt, &cc.UpdatedAt,
		); err != nil {
			continue
		}
		list = append(list, cc)
	}
	writeJSON(w, http.StatusOK, map[string]any{"change_controls": list})
}

func (h *EQMSHandler) CreateChangeControl(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	var req struct {
		CCCode                  string `json:"cc_code"`
		Title                   string `json:"title"`
		ChangeDomain            string `json:"change_domain"`
		Priority                string `json:"priority"`
		Description             string `json:"description"`
		CurrentState            string `json:"current_state"`
		ProposedState           string `json:"proposed_state"`
		Justification           string `json:"justification"`
		ICHQ9RiskScore          string `json:"ich_q9_risk_score"`
		ICHQ9Assessment         string `json:"ich_q9_assessment"`
		RegulatoryImpact        bool   `json:"regulatory_impact"`
		RegulatoryPathway       string `json:"regulatory_pathway"`
		TargetMedicineID        string `json:"target_medicine_id"`
		TargetDMID              string `json:"target_dm_id"`
		VariationRubriqueCode   string `json:"variation_rubrique_code"`
		VariationClassification string `json:"variation_classification"`
		BlockClosureUntilANPP   bool   `json:"block_closure_until_anpp"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		writeJSONError(w, http.StatusBadRequest, "L'intitulé du Change Control est obligatoire")
		return
	}
	if req.ChangeDomain == "" {
		req.ChangeDomain = "procede"
	}
	if req.Priority == "" {
		req.Priority = "majeur"
	}
	if req.ICHQ9RiskScore == "" {
		req.ICHQ9RiskScore = "modere"
	}
	if req.RegulatoryPathway == "" {
		if req.RegulatoryImpact {
			req.RegulatoryPathway = "variation_anpp"
		} else {
			req.RegulatoryPathway = "aucun"
		}
	}
	// Par défaut, les variations Mmod/Mmaj conditionnent la clôture à l'approbation ANPP (CDC 13.4)
	if req.RegulatoryImpact && (req.VariationClassification == "Mmod" || req.VariationClassification == "Mmaj") {
		req.BlockClosureUntilANPP = true
	}
	code := strings.TrimSpace(req.CCCode)
	if code == "" {
		code = fmt.Sprintf("CC-%d-%s", time.Now().Year(), strings.ToUpper(uuid.New().String()[:6]))
	}
	var medID, dmID *uuid.UUID
	if id, err := uuid.Parse(req.TargetMedicineID); err == nil {
		medID = &id
	}
	if id, err := uuid.Parse(req.TargetDMID); err == nil {
		dmID = &id
	}

	var cc domain.EQMSChangeControl
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO eqms_change_controls (
			organization_id, cc_code, title, change_domain, priority, status,
			description, current_state, proposed_state, justification,
			ich_q9_risk_score, ich_q9_assessment, reviews,
			regulatory_impact, regulatory_pathway, target_medicine_id, target_dm_id,
			variation_rubrique_code, variation_classification, block_closure_until_anpp, created_by
		) VALUES ($1, $2, $3, $4, $5, 'evaluation_risque', $6, $7, $8, $9, $10, $11, '{}'::jsonb, $12, $13, $14, $15, $16, $17, $18, $19)
		RETURNING id, organization_id, cc_code, title, change_domain, priority, status,
		          current_state, proposed_state, justification, ich_q9_risk_score, ich_q9_assessment,
		          regulatory_impact, regulatory_pathway, variation_rubrique_code, variation_classification,
		          block_closure_until_anpp, created_by, created_at, updated_at
	`, user.OrganizationID, code, req.Title, req.ChangeDomain, req.Priority,
		req.Description, req.CurrentState, req.ProposedState, req.Justification,
		req.ICHQ9RiskScore, req.ICHQ9Assessment, req.RegulatoryImpact, req.RegulatoryPathway,
		medID, dmID, req.VariationRubriqueCode, req.VariationClassification, req.BlockClosureUntilANPP, user.UserID,
	).Scan(
		&cc.ID, &cc.OrganizationID, &cc.CCCode, &cc.Title, &cc.ChangeDomain, &cc.Priority, &cc.Status,
		&cc.CurrentState, &cc.ProposedState, &cc.Justification, &cc.ICHQ9RiskScore, &cc.ICHQ9Assessment,
		&cc.RegulatoryImpact, &cc.RegulatoryPathway, &cc.VariationRubriqueCode, &cc.VariationClassification,
		&cc.BlockClosureUntilANPP, &cc.CreatedBy, &cc.CreatedAt, &cc.UpdatedAt,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur création Change Control: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_CC_CREATED", "eqms_change_controls", cc.ID.String(), map[string]any{
		"cc_code":           cc.CCCode,
		"regulatory_impact": cc.RegulatoryImpact,
		"ich_q9_risk_score": cc.ICHQ9RiskScore,
	})
	writeJSON(w, http.StatusCreated, cc)
}

// ReviewChangeControl enregistre l'avis d'un pôle (AQ, CQ, Production, AR) dans la revue multi-pôles.
func (h *EQMSHandler) ReviewChangeControl(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant Change Control invalide")
		return
	}
	var req struct {
		Department       string `json:"department"` // AQ | CQ | Production | AR
		Decision         string `json:"decision"`   // approuve | reserve | rejete
		Comment          string `json:"comment"`
		RegulatoryImpact *bool  `json:"regulatory_impact"`
		Classification   string `json:"variation_classification"`
		RubriqueCode     string `json:"variation_rubrique_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if req.Department == "" {
		req.Department = "AQ"
	}
	if req.Decision == "" {
		req.Decision = "approuve"
	}

	var reviewsRaw []byte
	var currentStatus string
	err = h.pool.QueryRow(r.Context(), `SELECT reviews, status FROM eqms_change_controls WHERE id = $1 AND organization_id = $2`, id, user.OrganizationID).Scan(&reviewsRaw, &currentStatus)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Change Control introuvable")
		return
	}
	// LOG-03 : interdire toute mutation sur un Change Control déjà clôturé et scellé 21 CFR Part 11
	if currentStatus == "cloture" {
		writeJSONError(w, http.StatusConflict, "Change Control déjà clôturé et scellé : aucune modification de revue autorisée (BPF)")
		return
	}
	reviews := make(map[string]any)
	_ = json.Unmarshal(reviewsRaw, &reviews)
	reviews[req.Department] = map[string]any{
		"decision":    req.Decision,
		"comment":     req.Comment,
		"reviewer_id": user.UserID.String(),
		"reviewer":    user.Email,
		"reviewed_at": time.Now().UTC().Format(time.RFC3339),
	}
	nextReviews, _ := json.Marshal(reviews)

	nextStatus := currentStatus
	if req.Decision == "rejete" {
		nextStatus = "rejete"
	} else if currentStatus == "brouillon" || currentStatus == "evaluation_risque" {
		nextStatus = "revue_multipoles"
	}
	// LOG-03 : promotion approuve_interne uniquement si >= 2 évaluateurs distincts ont tous voté "approuve" (aucune réserve ni rejet)
	if nextStatus == "revue_multipoles" {
		distinctApproved := make(map[string]bool)
		hasReserveOrReject := false
		for _, rawRev := range reviews {
			if m, ok := rawRev.(map[string]any); ok {
				dec, _ := m["decision"].(string)
				rid, _ := m["reviewer_id"].(string)
				if dec != "approuve" {
					hasReserveOrReject = true
				} else if rid != "" {
					distinctApproved[rid] = true
				}
			}
		}
		if !hasReserveOrReject && len(distinctApproved) >= 2 {
			nextStatus = "approuve_interne"
		}
	}

	_, err = h.pool.Exec(r.Context(), `
		UPDATE eqms_change_controls
		SET reviews = $1,
		    status = $2,
		    regulatory_impact = COALESCE($3, regulatory_impact),
		    variation_classification = CASE WHEN $4 <> '' THEN $4 ELSE variation_classification END,
		    variation_rubrique_code = CASE WHEN $5 <> '' THEN $5 ELSE variation_rubrique_code END,
		    block_closure_until_anpp = CASE WHEN $4 IN ('Mmod', 'Mmaj') THEN TRUE ELSE block_closure_until_anpp END,
		    updated_at = NOW()
		WHERE id = $6 AND organization_id = $7
	`, nextReviews, nextStatus, req.RegulatoryImpact, req.Classification, req.RubriqueCode, id, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur enregistrement revue: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_CC_REVIEWED", "eqms_change_controls", id.String(), map[string]any{
		"department": req.Department,
		"decision":   req.Decision,
		"status":     nextStatus,
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": nextStatus, "reviews": reviews})
}

// SpawnVariationFromChangeControl génère en 1 clic un dossier Sanad Variations (LD-DEPP07/V01) depuis un Change Control.
func (h *EQMSHandler) SpawnVariationFromChangeControl(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	if h.varRepo == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Passerelle Sanad Variations non initialisée")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant Change Control invalide")
		return
	}

	var cc domain.EQMSChangeControl
	err = h.pool.QueryRow(r.Context(), `
		SELECT id, cc_code, title, description, current_state, proposed_state, justification,
		       regulatory_impact, target_medicine_id, variation_classification, linked_variation_id
		FROM eqms_change_controls WHERE id = $1 AND organization_id = $2
	`, id, user.OrganizationID).Scan(
		&cc.ID, &cc.CCCode, &cc.Title, &cc.Description, &cc.CurrentState, &cc.ProposedState, &cc.Justification,
		&cc.RegulatoryImpact, &cc.TargetMedicineID, &cc.VariationClassification, &cc.LinkedVariationID,
	)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Change Control introuvable")
		return
	}
	if cc.LinkedVariationID != nil {
		writeJSONError(w, http.StatusConflict, "Une variation ANPP est déjà liée à ce Change Control")
		return
	}
	if !cc.RegulatoryImpact {
		writeJSONError(w, http.StatusUnprocessableEntity, "Ce Change Control n'a pas d'impact réglementaire qualifié")
		return
	}
	if cc.TargetMedicineID == nil {
		writeJSONError(w, http.StatusUnprocessableEntity, "Un médicament cible (target_medicine_id) est requis pour générer la variation ANPP")
		return
	}

	classif := domain.ClassMmin
	switch cc.VariationClassification {
	case "Mmod":
		classif = domain.ClassMmod
	case "Mmaj":
		classif = domain.ClassMmaj
	}
	currentSit := cc.CurrentState
	if strings.TrimSpace(currentSit) == "" {
		currentSit = "Situation actuelle enregistrée avant Change Control " + cc.CCCode
	}
	proposedSit := cc.ProposedState
	if strings.TrimSpace(proposedSit) == "" {
		proposedSit = cc.Title
	}
	justif := cc.Justification
	if strings.TrimSpace(justif) == "" {
		justif = "Généré automatiquement depuis Change Control BPF " + cc.CCCode
	}

	varReq := domain.VariationRequest{
		OrganizationID:           user.OrganizationID,
		MedicineID:               *cc.TargetMedicineID,
		TrackingNumber:           fmt.Sprintf("VAR-%s", cc.CCCode),
		Title:                    fmt.Sprintf("[%s] %s", cc.CCCode, cc.Title),
		Description:              cc.Description,
		OverallClassification:    classif,
		NominalClassification:    classif,
		CurrentApprovedSituation: currentSit,
		ProposedSituation:        proposedSit,
		TechnicalJustification:   justif,
		NonModificationAttested:  true,
		Status:                   "brouillon",
		CreatedBy:                &user.UserID,
	}
	if err := h.varRepo.CreateVariationRequest(r.Context(), &varReq); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Échec génération Variation ANPP: "+err.Error())
		return
	}

	blockUntilANPP := classif == domain.ClassMmod || classif == domain.ClassMmaj
	_, err = h.pool.Exec(r.Context(), `
		UPDATE eqms_change_controls
		SET linked_variation_id = $1, status = 'variation_en_cours', block_closure_until_anpp = $2, updated_at = NOW()
		WHERE id = $3 AND organization_id = $4
	`, varReq.ID, blockUntilANPP, cc.ID, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur liaison Change Control -> Variation: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_CC_SPAWNED_VARIATION", "eqms_change_controls", cc.ID.String(), map[string]any{
		"cc_code":             cc.CCCode,
		"linked_variation_id": varReq.ID.String(),
		"tracking_number":     varReq.TrackingNumber,
		"classification":      string(classif),
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"success":             true,
		"linked_variation_id": varReq.ID,
		"variation":           varReq,
		"message":             "Dossier de variation ANPP (LD-DEPP07/V01) généré et lié au Change Control",
	})
}

func (h *EQMSHandler) RecordANPPApproval(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant Change Control invalide")
		return
	}
	var req struct {
		ANPPApproved    bool   `json:"anpp_approved"`
		ANPPApprovalRef string `json:"anpp_approval_ref"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	tag, err := h.pool.Exec(r.Context(), `
		UPDATE eqms_change_controls
		SET anpp_approved = $1, anpp_approval_ref = $2, updated_at = NOW()
		WHERE id = $3 AND organization_id = $4
	`, req.ANPPApproved, req.ANPPApprovalRef, id, user.OrganizationID)
	if err != nil || tag.RowsAffected() == 0 {
		writeJSONError(w, http.StatusNotFound, "Change Control introuvable")
		return
	}
	h.logAudit(r.Context(), user, "EQMS_CC_ANPP_APPROVAL_RECORDED", "eqms_change_controls", id.String(), map[string]any{
		"anpp_approved":     req.ANPPApproved,
		"anpp_approval_ref": req.ANPPApprovalRef,
	})
	writeJSON(w, http.StatusOK, map[string]any{"anpp_approved": req.ANPPApproved, "anpp_approval_ref": req.ANPPApprovalRef})
}

func (h *EQMSHandler) CloseChangeControl(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant Change Control invalide")
		return
	}
	var ccCode, status, classif string
	var blockANPP, anppApproved bool
	var createdBy *uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		SELECT cc_code, status, variation_classification, block_closure_until_anpp, anpp_approved, created_by
		FROM eqms_change_controls WHERE id = $1 AND organization_id = $2
	`, id, user.OrganizationID).Scan(&ccCode, &status, &classif, &blockANPP, &anppApproved, &createdBy)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Change Control introuvable")
		return
	}
	if status == "cloture" {
		writeJSONError(w, http.StatusConflict, "Change Control déjà clôturé")
		return
	}
	if blockANPP && !anppApproved {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": "Clôture bloquée (CDC 13.4) : ce Change Control est lié à une variation ANPP (Mmod/Mmaj) nécessitant l'enregistrement préalable de l'approbation ANPP.",
			"code":  "ANPP_APPROVAL_REQUIRED",
		})
		return
	}
	if createdBy != nil && *createdBy == user.UserID {
		writeJSONError(w, http.StatusForbidden, "Ségrégation des tâches (SoD BPF) : l'initiateur du Change Control ne peut pas en prononcer la clôture")
		return
	}
	decl, ok := h.verifyEQMSReauth21CFR11(w, r, user, "eqms_change_controls", id.String())
	if !ok {
		return
	}
	now := time.Now().UTC()
	seal := domain.ComputeEQMSSealHash("CC_CLOSE", ccCode, classif+"|"+decl, user.UserID.String(), now)
	_, err = h.pool.Exec(r.Context(), `
		UPDATE eqms_change_controls
		SET status = 'cloture', closed_by = $1, closed_at = $2, seal_hash = $3, updated_at = NOW()
		WHERE id = $4 AND organization_id = $5
	`, user.UserID, now, seal, id, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur clôture Change Control: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_CC_CLOSED", "eqms_change_controls", id.String(), map[string]any{
		"cc_code":     ccCode,
		"seal_hash":   seal,
		"declaration": decl,
		"standard":    "21 CFR Part 11",
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "cloture", "seal_hash": seal})
}

// =============================================================================
// 4. AUDITS INTERNES & FOURNISSEURS (BPF / BPDG / ISO 13485)
// =============================================================================

func (h *EQMSHandler) ListAudits(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT a.id, a.organization_id, a.audit_code, a.title, a.audit_type, a.manufacturing_site_id,
		       COALESCE(s.site_name_fr, ''), a.scope_description, a.planned_date, a.conducted_date,
		       a.lead_auditor, a.status, a.overall_conclusion,
		       a.ged_report_doc_id, COALESCE(gd.document_code, ''), COALESCE(gd.title_fr, ''),
		       a.created_by, a.created_at, a.updated_at
		FROM eqms_audits a
		LEFT JOIN manufacturing_sites s ON s.id = a.manufacturing_site_id
		LEFT JOIN ged_documents gd ON gd.id = a.ged_report_doc_id
		WHERE a.organization_id = $1
		ORDER BY a.created_at DESC
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture audits: "+err.Error())
		return
	}
	defer rows.Close()

	audits := make([]domain.EQMSAudit, 0)
	idxMap := make(map[uuid.UUID]int)
	for rows.Next() {
		var a domain.EQMSAudit
		if err := rows.Scan(
			&a.ID, &a.OrganizationID, &a.AuditCode, &a.Title, &a.AuditType, &a.ManufacturingSiteID,
			&a.SiteName, &a.ScopeDescription, &a.PlannedDate, &a.ConductedDate,
			&a.LeadAuditor, &a.Status, &a.OverallConclusion,
			&a.GEDReportDocID, &a.GEDReportDocCode, &a.GEDReportDocTitle,
			&a.CreatedBy, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			continue
		}
		a.Findings = []domain.EQMSAuditFinding{}
		idxMap[a.ID] = len(audits)
		audits = append(audits, a)
	}

	fRows, err := h.pool.Query(r.Context(), `
		SELECT id, organization_id, audit_id, finding_code, severity, reference_clause, description, status, linked_capa_id, created_at
		FROM eqms_audit_findings
		WHERE organization_id = $1
		ORDER BY created_at ASC
	`, user.OrganizationID)
	if err == nil {
		defer fRows.Close()
		for fRows.Next() {
			var f domain.EQMSAuditFinding
			if err := fRows.Scan(&f.ID, &f.OrganizationID, &f.AuditID, &f.FindingCode, &f.Severity, &f.ReferenceClause, &f.Description, &f.Status, &f.LinkedCAPAID, &f.CreatedAt); err == nil {
				if idx, ok := idxMap[f.AuditID]; ok {
					audits[idx].Findings = append(audits[idx].Findings, f)
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"audits": audits})
}

func (h *EQMSHandler) CreateAudit(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	var req struct {
		AuditCode           string `json:"audit_code"`
		Title               string `json:"title"`
		AuditType           string `json:"audit_type"`
		ManufacturingSiteID string `json:"manufacturing_site_id"`
		ScopeDescription    string `json:"scope_description"`
		PlannedDate         string `json:"planned_date"`
		LeadAuditor         string `json:"lead_auditor"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		writeJSONError(w, http.StatusBadRequest, "L'intitulé de l'audit est obligatoire")
		return
	}
	if req.AuditType == "" {
		req.AuditType = "interne_bpf"
	}
	code := strings.TrimSpace(req.AuditCode)
	if code == "" {
		code = fmt.Sprintf("AUD-%d-%s", time.Now().Year(), strings.ToUpper(uuid.New().String()[:6]))
	}
	var siteID *uuid.UUID
	if id, err := uuid.Parse(req.ManufacturingSiteID); err == nil {
		siteID = &id
	}
	var planned *time.Time
	if req.PlannedDate != "" {
		if t, err := time.Parse("2006-01-02", req.PlannedDate); err == nil {
			planned = &t
		}
	}

	var a domain.EQMSAudit
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO eqms_audits (organization_id, audit_code, title, audit_type, manufacturing_site_id, scope_description, planned_date, lead_auditor, status, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'planifie', $9)
		RETURNING id, organization_id, audit_code, title, audit_type, scope_description, planned_date, lead_auditor, status, overall_conclusion, created_by, created_at, updated_at
	`, user.OrganizationID, code, strings.TrimSpace(req.Title), req.AuditType, siteID, req.ScopeDescription, planned, req.LeadAuditor, user.UserID).Scan(
		&a.ID, &a.OrganizationID, &a.AuditCode, &a.Title, &a.AuditType, &a.ScopeDescription, &a.PlannedDate, &a.LeadAuditor, &a.Status, &a.OverallConclusion, &a.CreatedBy, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur création audit: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_AUDIT_CREATED", "eqms_audits", a.ID.String(), map[string]any{"audit_code": a.AuditCode, "audit_type": a.AuditType})
	writeJSON(w, http.StatusCreated, a)
}

func (h *EQMSHandler) AddAuditFinding(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	auditID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant audit invalide")
		return
	}
	var req struct {
		FindingCode     string `json:"finding_code"`
		Severity        string `json:"severity"`
		ReferenceClause string `json:"reference_clause"`
		Description     string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if strings.TrimSpace(req.Description) == "" {
		writeJSONError(w, http.StatusBadRequest, "La description du constat est obligatoire")
		return
	}
	if req.Severity == "" {
		req.Severity = "majeure"
	}
	code := strings.TrimSpace(req.FindingCode)
	if code == "" {
		code = fmt.Sprintf("OBS-%d-%s", time.Now().Year(), strings.ToUpper(uuid.New().String()[:6]))
	}

	var f domain.EQMSAuditFinding
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO eqms_audit_findings (organization_id, audit_id, finding_code, severity, reference_clause, description, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'ouvert')
		RETURNING id, organization_id, audit_id, finding_code, severity, reference_clause, description, status, created_at
	`, user.OrganizationID, auditID, code, req.Severity, req.ReferenceClause, req.Description).Scan(
		&f.ID, &f.OrganizationID, &f.AuditID, &f.FindingCode, &f.Severity, &f.ReferenceClause, &f.Description, &f.Status, &f.CreatedAt,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur ajout constat d'audit: "+err.Error())
		return
	}
	_, _ = h.pool.Exec(r.Context(), `UPDATE eqms_audits SET status = 'en_cours', updated_at = NOW() WHERE id = $1 AND organization_id = $2 AND status = 'planifie'`, auditID, user.OrganizationID)
	writeJSON(w, http.StatusCreated, f)
}

func (h *EQMSHandler) OpenCAPAFromFinding(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	findingID, err := uuid.Parse(chi.URLParam(r, "findingId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant constat invalide")
		return
	}
	var fCode, fDesc, fClause string
	var linkedCAPA *uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		SELECT finding_code, description, reference_clause, linked_capa_id
		FROM eqms_audit_findings WHERE id = $1 AND organization_id = $2
	`, findingID, user.OrganizationID).Scan(&fCode, &fDesc, &fClause, &linkedCAPA)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Constat d'audit introuvable")
		return
	}
	if linkedCAPA != nil {
		writeJSONError(w, http.StatusConflict, "Une CAPA est déjà ouverte pour ce constat")
		return
	}

	capaCode := fmt.Sprintf("CAPA-%s", fCode)
	var capaID uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		INSERT INTO eqms_capas (organization_id, capa_code, title, capa_type, source_type, source_id, status, description, created_by)
		VALUES ($1, $2, $3, 'corrective', 'audit_finding', $4, 'ouverte', $5, $6)
		RETURNING id
	`, user.OrganizationID, capaCode, fmt.Sprintf("CAPA Audit %s (%s)", fCode, fClause), findingID, fDesc, user.UserID).Scan(&capaID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur création CAPA depuis audit: "+err.Error())
		return
	}
	_, _ = h.pool.Exec(r.Context(), `UPDATE eqms_audit_findings SET status = 'capa_ouverte', linked_capa_id = $1 WHERE id = $2 AND organization_id = $3`, capaID, findingID, user.OrganizationID)
	h.logAudit(r.Context(), user, "EQMS_AUDIT_FINDING_OPENED_CAPA", "eqms_audit_findings", findingID.String(), map[string]any{
		"capa_id":   capaID.String(),
		"capa_code": capaCode,
	})
	writeJSON(w, http.StatusCreated, map[string]any{"capa_id": capaID, "capa_code": capaCode})
}

func (h *EQMSHandler) CloseAudit(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	auditID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant audit invalide")
		return
	}
	var req struct {
		OverallConclusion string `json:"overall_conclusion"` // conforme | conforme_avec_reserves | non_conforme
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	switch req.OverallConclusion {
	case "conforme", "conforme_avec_reserves", "non_conforme":
	default:
		req.OverallConclusion = "conforme"
	}

	var auditCode, curStatus string
	err = h.pool.QueryRow(r.Context(), `
		SELECT audit_code, status FROM eqms_audits WHERE id = $1 AND organization_id = $2
	`, auditID, user.OrganizationID).Scan(&auditCode, &curStatus)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Audit introuvable")
		return
	}
	if curStatus == "cloture" {
		writeJSONError(w, http.StatusConflict, "Cet audit est déjà clôturé")
		return
	}
	_, err = h.pool.Exec(r.Context(), `
		UPDATE eqms_audits
		SET status = 'cloture',
		    overall_conclusion = $1,
		    conducted_date = COALESCE(conducted_date, CURRENT_DATE),
		    updated_at = NOW()
		WHERE id = $2 AND organization_id = $3
	`, req.OverallConclusion, auditID, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur clôture audit: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_AUDIT_CLOSED", "eqms_audits", auditID.String(), map[string]any{
		"audit_code":         auditCode,
		"overall_conclusion": req.OverallConclusion,
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "cloture", "overall_conclusion": req.OverallConclusion})
}

func (h *EQMSHandler) AttachGEDReportToAudit(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	auditID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant audit invalide")
		return
	}
	var req struct {
		GEDDocumentID string `json:"ged_document_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	gedID, err := uuid.Parse(strings.TrimSpace(req.GEDDocumentID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant document GED invalide")
		return
	}
	var docCode string
	if err := h.pool.QueryRow(r.Context(), `SELECT document_code FROM ged_documents WHERE id = $1 AND organization_id = $2`, gedID, user.OrganizationID).Scan(&docCode); err != nil {
		writeJSONError(w, http.StatusNotFound, "Document GED introuvable dans cette organisation")
		return
	}
	tag, err := h.pool.Exec(r.Context(), `UPDATE eqms_audits SET ged_report_doc_id = $1, updated_at = NOW() WHERE id = $2 AND organization_id = $3`, gedID, auditID, user.OrganizationID)
	if err != nil || tag.RowsAffected() == 0 {
		writeJSONError(w, http.StatusNotFound, "Audit introuvable")
		return
	}
	h.logAudit(r.Context(), user, "EQMS_AUDIT_GED_ATTACHED", "eqms_audits", auditID.String(), map[string]any{
		"ged_document_id":   gedID.String(),
		"ged_document_code": docCode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"attached": true, "ged_document_id": gedID, "ged_document_code": docCode})
}

// =============================================================================
// 5. RÉCLAMATIONS QUALITÉ BPF
// =============================================================================

func (h *EQMSHandler) ListComplaints(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT c.id, c.organization_id, c.complaint_code, c.source_channel, c.reporter_name,
		       c.medicine_id, COALESCE(m.brand_name_fr, ''), c.medical_device_id, COALESCE(dm.commercial_name_fr, ''),
		       c.batch_number, c.severity, c.description, c.status,
		       c.escalation_type, c.escalation_ref_id, c.investigation_summary,
		       c.created_by, c.closed_by, c.closed_at, c.created_at, c.updated_at
		FROM eqms_complaints c
		LEFT JOIN medicines m ON m.id = c.medicine_id
		LEFT JOIN medical_devices dm ON dm.id = c.medical_device_id
		WHERE c.organization_id = $1
		ORDER BY c.created_at DESC
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture réclamations: "+err.Error())
		return
	}
	defer rows.Close()

	list := make([]domain.EQMSComplaint, 0)
	for rows.Next() {
		var c domain.EQMSComplaint
		if err := rows.Scan(
			&c.ID, &c.OrganizationID, &c.ComplaintCode, &c.SourceChannel, &c.ReporterName,
			&c.MedicineID, &c.MedicineName, &c.MedicalDeviceID, &c.MedicalDeviceName,
			&c.BatchNumber, &c.Severity, &c.Description, &c.Status,
			&c.EscalationType, &c.EscalationRefID, &c.InvestigationSummary,
			&c.CreatedBy, &c.ClosedBy, &c.ClosedAt, &c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			continue
		}
		list = append(list, c)
	}
	writeJSON(w, http.StatusOK, map[string]any{"complaints": list})
}

func (h *EQMSHandler) CreateComplaint(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	var req struct {
		ComplaintCode   string `json:"complaint_code"`
		SourceChannel   string `json:"source_channel"`
		ReporterName    string `json:"reporter_name"`
		MedicineID      string `json:"medicine_id"`
		MedicalDeviceID string `json:"medical_device_id"`
		BatchNumber     string `json:"batch_number"`
		Severity        string `json:"severity"`
		Description     string `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if strings.TrimSpace(req.Description) == "" {
		writeJSONError(w, http.StatusBadRequest, "La description de la réclamation est obligatoire")
		return
	}
	if req.SourceChannel == "" {
		req.SourceChannel = "officine"
	}
	if req.Severity == "" {
		req.Severity = "majeure"
	}
	code := strings.TrimSpace(req.ComplaintCode)
	if code == "" {
		code = fmt.Sprintf("REC-%d-%s", time.Now().Year(), strings.ToUpper(uuid.New().String()[:6]))
	}
	var medID, dmID *uuid.UUID
	if id, err := uuid.Parse(req.MedicineID); err == nil {
		medID = &id
	}
	if id, err := uuid.Parse(req.MedicalDeviceID); err == nil {
		dmID = &id
	}

	var c domain.EQMSComplaint
	err := h.pool.QueryRow(r.Context(), `
		INSERT INTO eqms_complaints (organization_id, complaint_code, source_channel, reporter_name, medicine_id, medical_device_id, batch_number, severity, description, status, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'recue', $10)
		RETURNING id, organization_id, complaint_code, source_channel, reporter_name, batch_number, severity, description, status, escalation_type, created_by, created_at, updated_at
	`, user.OrganizationID, code, req.SourceChannel, req.ReporterName, medID, dmID, req.BatchNumber, req.Severity, req.Description, user.UserID).Scan(
		&c.ID, &c.OrganizationID, &c.ComplaintCode, &c.SourceChannel, &c.ReporterName, &c.BatchNumber, &c.Severity, &c.Description, &c.Status, &c.EscalationType, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur création réclamation: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_COMPLAINT_CREATED", "eqms_complaints", c.ID.String(), map[string]any{"complaint_code": c.ComplaintCode, "severity": c.Severity})
	writeJSON(w, http.StatusCreated, c)
}

func (h *EQMSHandler) EscalateComplaint(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant réclamation invalide")
		return
	}
	var req struct {
		EscalationType string `json:"escalation_type"` // deviation | capa | pharmacovigilance | materiovigilance
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	tx, err := h.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur initialisation transaction escalade: "+err.Error())
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var cCode, cDesc, cBatch, cSeverity, cStatus, cChannel, cReporter string
	var medID, dmID *uuid.UUID
	err = tx.QueryRow(r.Context(), `
		SELECT complaint_code, description, batch_number, severity, status, source_channel, reporter_name, medicine_id, medical_device_id
		FROM eqms_complaints WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, id, user.OrganizationID).Scan(&cCode, &cDesc, &cBatch, &cSeverity, &cStatus, &cChannel, &cReporter, &medID, &dmID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Réclamation introuvable")
		return
	}
	if cStatus == "escaladee" || cStatus == "cloturee" {
		writeJSONError(w, http.StatusConflict, "Cette réclamation a déjà été escaladée ou clôturée")
		return
	}

	var refID *uuid.UUID
	switch req.EscalationType {
	case "deviation":
		var devID uuid.UUID
		err = tx.QueryRow(r.Context(), `
			INSERT INTO eqms_deviations (organization_id, deviation_code, title, category, severity, status, medicine_id, medical_device_id, batch_number, description, reported_by)
			VALUES ($1, $2, $3, 'distribution_bpdg', $4, 'ouverte', $5, $6, $7, $8, $9)
			RETURNING id
		`, user.OrganizationID, "DEV-"+cCode, "Déviation issue de réclamation "+cCode, cSeverity, medID, dmID, cBatch, cDesc, user.UserID).Scan(&devID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Échec création déviation liée à la réclamation: "+err.Error())
			return
		}
		refID = &devID
	case "capa":
		var capaID uuid.UUID
		err = tx.QueryRow(r.Context(), `
			INSERT INTO eqms_capas (organization_id, capa_code, title, capa_type, source_type, source_id, status, description, created_by)
			VALUES ($1, $2, $3, 'corrective', 'complaint', $4, 'ouverte', $5, $6)
			RETURNING id
		`, user.OrganizationID, "CAPA-"+cCode, "CAPA issue de réclamation "+cCode, id, cDesc, user.UserID).Scan(&capaID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Échec création CAPA liée à la réclamation: "+err.Error())
			return
		}
		refID = &capaID
	case "pharmacovigilance":
		var brandName, dciName string
		if medID != nil {
			_ = tx.QueryRow(r.Context(), `SELECT COALESCE(brand_name_fr, ''), COALESCE(dci_fr, '') FROM medicines WHERE id = $1`, *medID).Scan(&brandName, &dciName)
		}
		if strings.TrimSpace(brandName) == "" && dmID != nil {
			_ = tx.QueryRow(r.Context(), `SELECT COALESCE(commercial_name_fr, '') FROM medical_devices WHERE id = $1`, *dmID).Scan(&brandName)
		}
		if strings.TrimSpace(brandName) == "" {
			brandName = "Produit (Réclamation " + cCode + ")"
		}
		repQual := "Point_Focal_PV"
		switch cChannel {
		case "officine":
			repQual = "Pharmacien"
		case "hopital_pch":
			repQual = "Medecin"
		case "patient":
			repQual = "Patient"
		}
		isSerious := cSeverity == "critique"
		now := time.Now().UTC()
		slaDue := now.AddDate(0, 0, 90)
		if isSerious {
			slaDue = now.AddDate(0, 0, 15)
		}
		narrative := fmt.Sprintf("Cas ICSR généré automatiquement par escalade de la réclamation qualité eQMS %s (%s). Description : %s", cCode, cChannel, cDesc)
		var icsrID uuid.UUID
		err = tx.QueryRow(r.Context(), `
			INSERT INTO pv_icsr_cases (
				organization_id, worldwide_case_id, case_version, report_type, status, retention_policy,
				reporting_channel, day_zero, sla_due_at,
				patient_code_anon, patient_sex,
				reporter_qualification, reporter_institution,
				suspect_brand_name, suspect_inn_dci, suspect_batch_number, is_quality_defect,
				reaction_term, is_serious, narrative_chronological, created_by
			) VALUES (
				$1, $2, 1, 'initial', 'brouillon', 'PERMANENT',
				'POST_AMM', $3, $4,
				'MSK', 'UNK',
				$5, $6,
				$7, $8, $9, TRUE,
				$10, $11, $12, $13
			) RETURNING id
		`, user.OrganizationID, "DZ-EQMS-"+cCode, now, slaDue,
			repQual, cReporter,
			brandName, dciName, cBatch,
			cDesc, isSerious, narrative, user.UserID).Scan(&icsrID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Échec création cas ICSR Pharmacovigilance: "+err.Error())
			return
		}
		refID = &icsrID
	case "materiovigilance":
		if dmID == nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "Un Dispositif Médical (DM) doit être rattaché à la réclamation pour escalader en Matériovigilance")
			return
		}
		now := time.Now().UTC()
		mvSeverity := "autre_incident_30j"
		mvDeadline := now.AddDate(0, 0, 30)
		switch cSeverity {
		case "critique":
			mvSeverity = "menace_grave_48h"
			mvDeadline = now.Add(48 * time.Hour)
		case "majeure":
			mvSeverity = "deces_deterioration_10j"
			mvDeadline = now.AddDate(0, 0, 10)
		}
		var mvID uuid.UUID
		err = tx.QueryRow(r.Context(), `
			INSERT INTO dm_materiovigilance_incidents (
				organization_id, medical_device_id, incident_code, lot_number,
				reporter_name, reporter_facility, incident_date, severity,
				legal_deadline_at, description, status, created_by
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'ouvert', $11)
			RETURNING id
		`, user.OrganizationID, *dmID, "MV-EQMS-"+cCode, cBatch,
			cReporter, cChannel, now, mvSeverity,
			mvDeadline, cDesc, user.UserID).Scan(&mvID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Échec création incident Matériovigilance DM: "+err.Error())
			return
		}
		refID = &mvID
	default:
		writeJSONError(w, http.StatusBadRequest, "Type d'escalade invalide (deviation, capa, pharmacovigilance, materiovigilance)")
		return
	}

	_, err = tx.Exec(r.Context(), `
		UPDATE eqms_complaints
		SET status = 'escaladee', escalation_type = $1, escalation_ref_id = $2, updated_at = NOW()
		WHERE id = $3 AND organization_id = $4
	`, req.EscalationType, refID, id, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur escalade réclamation: "+err.Error())
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur validation transaction escalade: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_COMPLAINT_ESCALATED", "eqms_complaints", id.String(), map[string]any{
		"complaint_code":    cCode,
		"escalation_type":   req.EscalationType,
		"escalation_ref_id": refID,
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "escaladee", "escalation_type": req.EscalationType, "escalation_ref_id": refID})
}

func (h *EQMSHandler) CloseComplaint(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant réclamation invalide")
		return
	}
	var req struct {
		InvestigationSummary string `json:"investigation_summary"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	var cCode, cStatus string
	err = h.pool.QueryRow(r.Context(), `
		SELECT complaint_code, status FROM eqms_complaints WHERE id = $1 AND organization_id = $2
	`, id, user.OrganizationID).Scan(&cCode, &cStatus)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Réclamation introuvable")
		return
	}
	if cStatus == "cloturee" {
		writeJSONError(w, http.StatusConflict, "Cette réclamation est déjà clôturée")
		return
	}
	now := time.Now().UTC()
	_, err = h.pool.Exec(r.Context(), `
		UPDATE eqms_complaints
		SET status = 'cloturee',
		    investigation_summary = CASE WHEN $1 <> '' THEN $1 ELSE investigation_summary END,
		    closed_by = $2,
		    closed_at = $3,
		    updated_at = NOW()
		WHERE id = $4 AND organization_id = $5
	`, strings.TrimSpace(req.InvestigationSummary), user.UserID, now, id, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur clôture réclamation: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_COMPLAINT_CLOSED", "eqms_complaints", id.String(), map[string]any{
		"complaint_code":        cCode,
		"investigation_summary": strings.TrimSpace(req.InvestigationSummary),
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "cloturee"})
}

// =============================================================================
// 6. HABILITATIONS & FORMATIONS SOP (TRAINING MANAGEMENT)
// =============================================================================

func (h *EQMSHandler) ListTrainings(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	rows, err := h.pool.Query(r.Context(), `
		SELECT id, organization_id, ged_document_id, document_code, document_title, document_version,
		       user_id, user_name, department, status, due_date, completed_at, quiz_score, attestation_hash, created_at
		FROM eqms_training_records
		WHERE organization_id = $1
		ORDER BY created_at DESC
	`, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur lecture formations SOP: "+err.Error())
		return
	}
	defer rows.Close()

	list := make([]domain.EQMSTrainingRecord, 0)
	for rows.Next() {
		var t domain.EQMSTrainingRecord
		if err := rows.Scan(
			&t.ID, &t.OrganizationID, &t.GEDDocumentID, &t.DocumentCode, &t.DocumentTitle, &t.DocumentVersion,
			&t.UserID, &t.UserName, &t.Department, &t.Status, &t.DueDate, &t.CompletedAt, &t.QuizScore, &t.AttestationHash, &t.CreatedAt,
		); err != nil {
			continue
		}
		list = append(list, t)
	}
	writeJSON(w, http.StatusOK, map[string]any{"trainings": list})
}

// AssignSOPTraining génère les tâches de lecture/habilitation pour tous les collaborateurs actifs d'un laboratoire sur une SOP.
func (h *EQMSHandler) AssignSOPTraining(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	var req struct {
		GEDDocumentID   string `json:"ged_document_id"`
		DocumentCode    string `json:"document_code"`
		DocumentTitle   string `json:"document_title"`
		DocumentVersion string `json:"document_version"`
		Department      string `json:"department"`
		DueDays         int    `json:"due_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON invalide")
		return
	}
	if strings.TrimSpace(req.DocumentTitle) == "" && req.GEDDocumentID == "" {
		writeJSONError(w, http.StatusBadRequest, "Veuillez indiquer une SOP GED ou un intitulé de procédure")
		return
	}
	var docID *uuid.UUID
	if id, err := uuid.Parse(req.GEDDocumentID); err == nil {
		docID = &id
		var code, title string
		if err := h.pool.QueryRow(r.Context(), `
			SELECT COALESCE(document_code, ''), COALESCE(title_fr, '')
			FROM ged_documents WHERE id = $1 AND organization_id = $2
		`, id, user.OrganizationID).Scan(&code, &title); err == nil {
			if req.DocumentCode == "" {
				req.DocumentCode = code
			}
			if req.DocumentTitle == "" {
				req.DocumentTitle = title
			}
		}
	}
	if req.DocumentVersion == "" {
		req.DocumentVersion = "v1.0"
	}
	if req.Department == "" {
		req.Department = "Tous pôles BPF"
	}
	if req.DueDays <= 0 {
		req.DueDays = 15
	}

	createdCount := TriggerSOPTrainingsForOrg(r.Context(), h.pool, h.auditService, user.OrganizationID, docID, req.DocumentCode, req.DocumentTitle, req.DocumentVersion, req.Department, req.DueDays)
	h.logAudit(r.Context(), user, "EQMS_SOP_TRAINING_ASSIGNED", "eqms_training_records", req.DocumentCode, map[string]any{
		"document_title": req.DocumentTitle,
		"assigned_count": createdCount,
	})
	writeJSON(w, http.StatusCreated, map[string]any{"assigned_count": createdCount, "document_title": req.DocumentTitle})
}

func (h *EQMSHandler) AttestTraining(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if eqmsDenyInspector(w, user) {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant formation invalide")
		return
	}
	var req struct {
		QuizScore int `json:"quiz_score"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.QuizScore <= 0 {
		req.QuizScore = 100
	}

	var docCode, docTitle string
	var targetUserID uuid.UUID
	err = h.pool.QueryRow(r.Context(), `
		SELECT document_code, document_title, user_id
		FROM eqms_training_records WHERE id = $1 AND organization_id = $2
	`, id, user.OrganizationID).Scan(&docCode, &docTitle, &targetUserID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Tâche de formation introuvable")
		return
	}
	if targetUserID != user.UserID {
		writeJSONError(w, http.StatusForbidden, "21 CFR Part 11 : seul le collaborateur concerné peut attester sa propre lecture de SOP")
		return
	}
	now := time.Now().UTC()
	hash := domain.ComputeEQMSSealHash("SOP_TRAINING_ATTEST", docCode, docTitle, user.UserID.String(), now)
	_, err = h.pool.Exec(r.Context(), `
		UPDATE eqms_training_records
		SET status = 'lu_atteste', completed_at = $1, quiz_score = $2, attestation_hash = $3
		WHERE id = $4 AND organization_id = $5
	`, now, req.QuizScore, hash, id, user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur attestation formation: "+err.Error())
		return
	}
	h.logAudit(r.Context(), user, "EQMS_SOP_TRAINING_ATTESTED", "eqms_training_records", id.String(), map[string]any{
		"document_code":    docCode,
		"attestation_hash": hash,
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "lu_atteste", "attestation_hash": hash})
}

// TriggerSOPTrainingsForOrg génère automatiquement les tâches de lecture SOP dans eqms_training_records
// (appelé soit manuellement via /trainings/assign-sop, soit automatiquement par GEDHandler.SignDocumentDT).
func TriggerSOPTrainingsForOrg(
	ctx context.Context,
	pool *pgxpool.Pool,
	auditSvc *audit.Service,
	orgID uuid.UUID,
	gedDocID *uuid.UUID,
	docCode, docTitle, docVersion, department string,
	dueDays int,
) int {
	if pool == nil || strings.TrimSpace(docTitle) == "" {
		return 0
	}
	if dueDays <= 0 {
		dueDays = 15
	}
	dueDate := time.Now().UTC().AddDate(0, 0, dueDays)

	rows, err := pool.Query(ctx, `
		SELECT id, COALESCE(NULLIF(TRIM(first_name || ' ' || last_name), ''), email), role
		FROM users
		WHERE organization_id = $1 AND is_active = TRUE
		  AND role NOT IN ('auditeur_inspecteur', 'consultant_externe', 'partenaire_fournisseur_api', 'super_admin_editeur')
	`, orgID)
	if err != nil {
		return 0
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var uID uuid.UUID
		var uName, uRole string
		if err := rows.Scan(&uID, &uName, &uRole); err != nil {
			continue
		}
		dept := department
		if dept == "" {
			dept = uRole
		}
		tag, err := pool.Exec(ctx, `
			INSERT INTO eqms_training_records (
				organization_id, ged_document_id, document_code, document_title, document_version,
				user_id, user_name, department, status, due_date
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'a_lire', $9)
			ON CONFLICT (organization_id, ged_document_id, document_version, user_id) DO NOTHING
		`, orgID, gedDocID, docCode, docTitle, docVersion, uID, uName, dept, dueDate)
		if err == nil && tag.RowsAffected() > 0 {
			count++
		}
	}
	if count > 0 && auditSvc != nil {
		_, _ = auditSvc.Log(ctx, &audit.Entry{
			OrganizationID: orgID,
			Action:         "EQMS_SOP_AUTO_TRAINING_TRIGGERED",
			EntityType:     "eqms_training_records",
			EntityID:       docCode,
			Details: map[string]any{
				"document_title":   docTitle,
				"document_version": docVersion,
				"assigned_users":   count,
			},
		})
	}
	return count
}
