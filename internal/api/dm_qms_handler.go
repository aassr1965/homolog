package api

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"time"

	"homolog/internal/audit"
	"homolog/internal/domain"
	"homolog/internal/repository"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// DMQMSHandler gère les endpoints REST du SMQ Dispositifs Médicaux ISO 13485:2016
type DMQMSHandler struct {
	repo         *repository.DMQMSRepository
	auditService *audit.Service
}

func NewDMQMSHandler(repo *repository.DMQMSRepository, auditService *audit.Service) *DMQMSHandler {
	return &DMQMSHandler{
		repo:         repo,
		auditService: auditService,
	}
}

func (h *DMQMSHandler) GetOverview(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	ov, err := h.repo.GetQMSOverview(r.Context(), user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

// --- 1. Medical Device File (MDF / DMR / DHF) ---

func (h *DMQMSHandler) ListMDFs(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	list, err := h.repo.ListMDFs(r.Context(), user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []domain.DMMedicalDeviceFile{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *DMQMSHandler) CreateMDF(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		MedicalDeviceID            uuid.UUID  `json:"medical_device_id"`
		MDFCode                    string     `json:"mdf_code"`
		Version                    string     `json:"version"`
		IntendedUse                string     `json:"intended_use"`
		TechnicalSpecsSummary      string     `json:"technical_specs_summary"`
		ManufacturingSterilization string     `json:"manufacturing_sterilization_specs"`
		StorageDistributionSpecs   string     `json:"storage_distribution_specs"`
		QCReleaseCriteria          string     `json:"qc_release_criteria"`
		DHFReference               string     `json:"dhf_reference"`
		ISO14971RiskFileRef        string     `json:"iso_14971_risk_file_ref"`
		GEDDocumentID              *uuid.UUID `json:"ged_document_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Charge JSON invalide")
		return
	}
	if req.MedicalDeviceID == uuid.Nil || req.MDFCode == "" {
		writeJSONError(w, http.StatusBadRequest, "medical_device_id et mdf_code sont obligatoires")
		return
	}

	mdf := &domain.DMMedicalDeviceFile{
		OrganizationID:             user.OrganizationID,
		MedicalDeviceID:            req.MedicalDeviceID,
		MDFCode:                    req.MDFCode,
		Version:                    req.Version,
		IntendedUse:                req.IntendedUse,
		TechnicalSpecsSummary:      req.TechnicalSpecsSummary,
		ManufacturingSterilization: req.ManufacturingSterilization,
		StorageDistributionSpecs:   req.StorageDistributionSpecs,
		QCReleaseCriteria:          req.QCReleaseCriteria,
		DHFReference:               req.DHFReference,
		ISO14971RiskFileRef:        req.ISO14971RiskFileRef,
		GEDDocumentID:              req.GEDDocumentID,
		CreatedBy:                  &user.UserID,
	}
	if err := h.repo.CreateMDF(r.Context(), mdf); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionDMMDFCreate,
			EntityType:     "dm_medical_device_file",
			EntityID:       mdf.ID.String(),
			Details:        map[string]any{"mdf_code": mdf.MDFCode, "version": mdf.Version, "dhf_ref": mdf.DHFReference},
			IPAddress:      r.RemoteAddr,
			UserAgent:      r.UserAgent(),
		})
	}
	writeJSON(w, http.StatusCreated, mdf)
}

func (h *DMQMSHandler) SealMDF(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if user.Role != string(domain.RoleDirecteurTechnique) && user.Role != string(domain.RolePharmacienAssistant) && user.Role != string(domain.RoleSuperAdminEditeur) {
		writeJSONError(w, http.StatusForbidden, "Seul le Pharmacien Directeur Technique (ou Assistant habilité) peut sceller le Dossier du Dispositif Médical (MDF)")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant MDF invalide")
		return
	}

	var sigReq struct {
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&sigReq)
	}
	if !verifyElectronicSignatureCredentials(w, r, nil, h.auditService, user, sigReq.Password, sigReq.TOTPCode, "dm_medical_device_file", id.String()) {
		return
	}

	sealHash := domain.ComputeQMSSealHash("MDF", id.String(), "", user.UserID.String(), time.Now().UTC())
	if err := h.repo.SealMDF(r.Context(), user.OrganizationID, id, user.UserID, sealHash); err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionDMMDFSeal,
			EntityType:     "dm_medical_device_file",
			EntityID:       id.String(),
			Details:        map[string]any{"seal_hash": sealHash},
			IPAddress:      r.RemoteAddr,
			UserAgent:      r.UserAgent(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "en_vigueur", "seal_hash": sealHash})
}

// --- 2. Matériovigilance (Clause 8.2.3 & Décret 20-324) ---

func (h *DMQMSHandler) ListMVIncidents(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	list, err := h.repo.ListMVIncidents(r.Context(), user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []domain.DMMateriovigilanceIncident{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *DMQMSHandler) CreateMVIncident(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		MedicalDeviceID  uuid.UUID `json:"medical_device_id"`
		IncidentCode     string    `json:"incident_code"`
		LotNumber        string    `json:"lot_number"`
		UDICode          string    `json:"udi_code"`
		ReporterName     string    `json:"reporter_name"`
		ReporterFacility string    `json:"reporter_facility"`
		IncidentDate     string    `json:"incident_date"`
		Severity         string    `json:"severity"`
		Description      string    `json:"description"`
		PatientOutcome   string    `json:"patient_outcome"`
		FSCARequired     bool      `json:"fsca_required"`
		FSCAReference    string    `json:"fsca_reference"`
		FSNSummary       string    `json:"fsn_summary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Charge JSON invalide")
		return
	}
	if req.MedicalDeviceID == uuid.Nil || req.Description == "" {
		writeJSONError(w, http.StatusBadRequest, "medical_device_id et description sont obligatoires")
		return
	}
	if req.IncidentCode == "" {
		req.IncidentCode = fmt.Sprintf("MV-%d-%s", time.Now().Year(), uuid.New().String()[:4])
	}
	incDate := time.Now().UTC()
	if req.IncidentDate != "" {
		if parsed, err := time.Parse("2006-01-02", req.IncidentDate); err == nil {
			incDate = parsed
		}
	}

	inc := &domain.DMMateriovigilanceIncident{
		OrganizationID:   user.OrganizationID,
		MedicalDeviceID:  req.MedicalDeviceID,
		IncidentCode:     req.IncidentCode,
		LotNumber:        req.LotNumber,
		UDICode:          req.UDICode,
		ReporterName:     req.ReporterName,
		ReporterFacility: req.ReporterFacility,
		IncidentDate:     incDate,
		DetectedDate:     time.Now().UTC(),
		Severity:         req.Severity,
		Description:      req.Description,
		PatientOutcome:   req.PatientOutcome,
		FSCARequired:     req.FSCARequired,
		FSCAReference:    req.FSCAReference,
		FSNSummary:       req.FSNSummary,
		CreatedBy:        &user.UserID,
	}
	if err := h.repo.CreateMVIncident(r.Context(), inc); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionDMMVIncidentCreate,
			EntityType:     "dm_materiovigilance_incident",
			EntityID:       inc.ID.String(),
			Details:        map[string]any{"incident_code": inc.IncidentCode, "severity": inc.Severity, "deadline": inc.LegalDeadlineAt},
			IPAddress:      r.RemoteAddr,
			UserAgent:      r.UserAgent(),
		})
	}
	writeJSON(w, http.StatusCreated, inc)
}

func (h *DMQMSHandler) NotifyMVIncident(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if user.Role != string(domain.RoleDirecteurTechnique) && user.Role != string(domain.RolePharmacienAssistant) && user.Role != string(domain.RoleSuperAdminEditeur) {
		writeJSONError(w, http.StatusForbidden, "Seul le Pharmacien Directeur Technique (ou Assistant habilité) peut signer et transmettre la notification officielle ANPP/CNPM")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant incident invalide")
		return
	}

	var req struct {
		ANPPCNPMRef   string `json:"anpp_cnpm_ref"`
		FSCARequired  bool   `json:"fsca_required"`
		FSCAReference string `json:"fsca_reference"`
		FSNSummary    string `json:"fsn_summary"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Charge JSON invalide")
		return
	}
	if req.ANPPCNPMRef == "" {
		writeJSONError(w, http.StatusBadRequest, "La référence officielle de transmission ANPP/CNPM est obligatoire")
		return
	}

	sealHash := domain.ComputeQMSSealHash("MV_NOTIFY", id.String(), req.ANPPCNPMRef, user.UserID.String(), time.Now().UTC())
	if err := h.repo.NotifyMVIncident(r.Context(), user.OrganizationID, id, req.ANPPCNPMRef, req.FSCARequired, req.FSCAReference, req.FSNSummary, user.UserID, sealHash); err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionDMMVIncidentNotify,
			EntityType:     "dm_materiovigilance_incident",
			EntityID:       id.String(),
			Details:        map[string]any{"anpp_cnpm_ref": req.ANPPCNPMRef, "fsca_required": req.FSCARequired, "seal_hash": sealHash},
			IPAddress:      r.RemoteAddr,
			UserAgent:      r.UserAgent(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "notifie_anpp_cnpm", "seal_hash": sealHash, "anpp_cnpm_ref": req.ANPPCNPMRef})
}

func (h *DMQMSHandler) RenderMVNotificationHTML(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant incident invalide")
		return
	}
	inc, err := h.repo.GetMVIncident(r.Context(), user.OrganizationID, id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Incident de matériovigilance introuvable")
		return
	}

	severityLabel := "Autre incident (SLA 30 jours)"
	switch inc.Severity {
	case domain.MVSeverityMenaceGrave48h:
		severityLabel = "MENACE GRAVE POUR LA SANTÉ PUBLIQUE (SLA 48 HEURES)"
	case domain.MVSeverityDecesDet10j:
		severityLabel = "DÉCÈS OU DÉTÉRIORATION GRAVE (SLA 10 JOURS)"
	}

	sealInfo := "EN ATTENTE DE VISA PDT"
	if inc.SealHash != "" {
		sealInfo = fmt.Sprintf("SCELLÉ 21 CFR PART 11 : %s", html.EscapeString(inc.SealHash))
	}

	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html lang="fr">
<head>
<meta charset="utf-8">
<title>Notification Matériovigilance ANPP/CNPM — %s</title>
<style>
  body { font-family: 'Segoe UI', Arial, sans-serif; color: #1e293b; margin: 28px; font-size: 12px; }
  .header { border: 2px solid #0f172a; padding: 14px; display: flex; justify-content: space-between; align-items: center; margin-bottom: 18px; }
  .title { font-size: 15px; font-weight: 800; color: #0f172a; text-transform: uppercase; }
  .subtitle { font-size: 11px; color: #475569; margin-top: 3px; }
  .badge { background: #dc2626; color: white; padding: 4px 10px; font-weight: 700; border-radius: 4px; font-size: 11px; }
  .section { border: 1px solid #cbd5e1; margin-bottom: 14px; border-radius: 4px; overflow: hidden; }
  .section-head { background: #f1f5f9; padding: 6px 10px; font-weight: 700; border-bottom: 1px solid #cbd5e1; text-transform: uppercase; font-size: 11px; }
  .section-body { padding: 10px; line-height: 1.5; }
  .row { display: flex; margin-bottom: 6px; }
  .lbl { width: 210px; font-weight: 700; color: #334155; }
  .seal { margin-top: 20px; border: 1px dashed #0f172a; padding: 10px; font-family: monospace; font-size: 10px; background: #f8fafc; }
  @media print { .no-print { display: none; } }
</style>
</head>
<body>
<div class="no-print" style="margin-bottom:14px; text-align:right;">
  <button onclick="window.print()" style="padding:6px 14px; background:#0f172a; color:#fff; border:none; border-radius:4px; cursor:pointer;">🖨️ Imprimer / Enregistrer PDF Officiel</button>
</div>
<div class="header">
  <div>
    <div class="title">Fiche Officielle de Notification d'Incident de Matériovigilance</div>
    <div class="subtitle">République Algérienne Démocratique et Populaire • ANPP (Direction DM) &amp; CNPM — Décret 20-324 &amp; ISO 13485:2016 Clause 8.2.3</div>
  </div>
  <div class="badge">%s</div>
</div>
<div class="section">
  <div class="section-head">1. Identification Administrative &amp; Délai Réglementaire</div>
  <div class="section-body">
    <div class="row"><div class="lbl">Code Incident Interne :</div><div>%s</div></div>
    <div class="row"><div class="lbl">Classification / SLA :</div><div><strong>%s</strong></div></div>
    <div class="row"><div class="lbl">Date de l'incident :</div><div>%s</div></div>
    <div class="row"><div class="lbl">Échéance légale de notification :</div><div><strong>%s</strong> (%s)</div></div>
    <div class="row"><div class="lbl">Référence ANPP / CNPM :</div><div>%s</div></div>
  </div>
</div>
<div class="section">
  <div class="section-head">2. Dispositif Médical &amp; Traçabilité</div>
  <div class="section-body">
    <div class="row"><div class="lbl">Dénomination du DM :</div><div>%s</div></div>
    <div class="row"><div class="lbl">Référence Fabricant :</div><div>%s</div></div>
    <div class="row"><div class="lbl">Numéro de Lot :</div><div>%s</div></div>
    <div class="row"><div class="lbl">Code UDI :</div><div>%s</div></div>
    <div class="row"><div class="lbl">Établissement déclarant :</div><div>%s (%s)</div></div>
  </div>
</div>
<div class="section">
  <div class="section-head">3. Description de l'Incident &amp; Conséquences Cliniques</div>
  <div class="section-body">
    <p><strong>Faits constatés :</strong><br>%s</p>
    <p><strong>Conséquences patient / utilisateur :</strong><br>%s</p>
  </div>
</div>
<div class="section">
  <div class="section-head">4. Mesures Correctives de Sécurité sur le Terrain (FSCA / FSN)</div>
  <div class="section-body">
    <div class="row"><div class="lbl">Action FSCA requise :</div><div>%v (Réf: %s)</div></div>
    <p><strong>Synthèse Avis de Sécurité (FSN) :</strong><br>%s</p>
  </div>
</div>
<div class="seal">
  <strong>VALIDATION PHARMACIEN DIRECTEUR TECHNIQUE (21 CFR PART 11 / ALCOA+)</strong><br>
  %s
</div>
</body>
</html>`,
		html.EscapeString(inc.IncidentCode),
		html.EscapeString(inc.IncidentCode),
		html.EscapeString(inc.IncidentCode),
		html.EscapeString(severityLabel),
		inc.IncidentDate.Format("02/01/2006"),
		inc.LegalDeadlineAt.Format("02/01/2006 15:04 UTC"),
		html.EscapeString(inc.SLALabel),
		html.EscapeString(inc.ANPPCNPMRef),
		html.EscapeString(inc.DeviceName),
		html.EscapeString(inc.DeviceRef),
		html.EscapeString(inc.LotNumber),
		html.EscapeString(inc.UDICode),
		html.EscapeString(inc.ReporterFacility),
		html.EscapeString(inc.ReporterName),
		html.EscapeString(inc.Description),
		html.EscapeString(inc.PatientOutcome),
		inc.FSCARequired,
		html.EscapeString(inc.FSCAReference),
		html.EscapeString(inc.FSNSummary),
		sealInfo,
	)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(htmlBody))
}

// --- 3. Réclamations Spécifiques DM (Clause 8.2.2) ---

func (h *DMQMSHandler) ListComplaints(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	list, err := h.repo.ListComplaints(r.Context(), user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []domain.DMComplaint{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *DMQMSHandler) CreateComplaint(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		MedicalDeviceID uuid.UUID `json:"medical_device_id"`
		ComplaintCode   string    `json:"complaint_code"`
		LotNumber       string    `json:"lot_number"`
		UDICode         string    `json:"udi_code"`
		ComplainantType string    `json:"complainant_type"`
		ComplainantName string    `json:"complainant_name"`
		Description     string    `json:"description"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Charge JSON invalide")
		return
	}
	if req.MedicalDeviceID == uuid.Nil || req.ComplainantName == "" || req.Description == "" {
		writeJSONError(w, http.StatusBadRequest, "medical_device_id, complainant_name et description sont obligatoires")
		return
	}
	if req.ComplaintCode == "" {
		req.ComplaintCode = fmt.Sprintf("REC-DM-%d-%s", time.Now().Year(), uuid.New().String()[:4])
	}

	comp := &domain.DMComplaint{
		OrganizationID:  user.OrganizationID,
		MedicalDeviceID: req.MedicalDeviceID,
		ComplaintCode:   req.ComplaintCode,
		LotNumber:       req.LotNumber,
		UDICode:         req.UDICode,
		ComplainantType: req.ComplainantType,
		ComplainantName: req.ComplainantName,
		ReceivedDate:    time.Now().UTC(),
		Description:     req.Description,
		CreatedBy:       &user.UserID,
	}
	if err := h.repo.CreateComplaint(r.Context(), comp); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionDMComplaintCreate,
			EntityType:     "dm_complaint",
			EntityID:       comp.ID.String(),
			Details:        map[string]any{"complaint_code": comp.ComplaintCode, "lot_number": comp.LotNumber},
			IPAddress:      r.RemoteAddr,
			UserAgent:      r.UserAgent(),
		})
	}
	writeJSON(w, http.StatusCreated, comp)
}

func (h *DMQMSHandler) EscalateComplaintToMV(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant réclamation invalide")
		return
	}
	comp, err := h.repo.GetComplaint(r.Context(), user.OrganizationID, id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Réclamation DM introuvable")
		return
	}

	var req struct {
		Severity       string `json:"severity"`
		PatientOutcome string `json:"patient_outcome"`
		FSCARequired   bool   `json:"fsca_required"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Severity == "" {
		req.Severity = domain.MVSeverityDecesDet10j
	}

	inc := &domain.DMMateriovigilanceIncident{
		OrganizationID:   user.OrganizationID,
		MedicalDeviceID:  comp.MedicalDeviceID,
		IncidentCode:     fmt.Sprintf("MV-%d-%s", time.Now().Year(), uuid.New().String()[:4]),
		LotNumber:        comp.LotNumber,
		UDICode:          comp.UDICode,
		ReporterName:     comp.ComplainantName,
		ReporterFacility: comp.ComplainantName,
		Description:      fmt.Sprintf("[Escaladé depuis réclamation %s] %s", comp.ComplaintCode, comp.Description),
		PatientOutcome:   req.PatientOutcome,
		Severity:         req.Severity,
		FSCARequired:     req.FSCARequired,
	}

	if err := h.repo.EscalateComplaintToMV(r.Context(), user.OrganizationID, id, inc, user.UserID); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionDMComplaintEscalate,
			EntityType:     "dm_complaint",
			EntityID:       id.String(),
			Details:        map[string]any{"linked_incident_id": inc.ID.String(), "incident_code": inc.IncidentCode, "severity": inc.Severity},
			IPAddress:      r.RemoteAddr,
			UserAgent:      r.UserAgent(),
		})
	}
	writeJSON(w, http.StatusOK, inc)
}

func (h *DMQMSHandler) ConcludeComplaint(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant réclamation invalide")
		return
	}
	var req struct {
		RootCauseAnalysis       string `json:"root_cause_analysis"`
		InvestigationConclusion string `json:"investigation_conclusion"`
		Status                  string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Charge JSON invalide")
		return
	}
	if req.Status == "" {
		req.Status = "cloturee"
	}
	if err := h.repo.UpdateComplaintConclusion(r.Context(), user.OrganizationID, id, req.RootCauseAnalysis, req.InvestigationConclusion, req.Status, user.UserID); err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": req.Status})
}

// --- 4. Non-Conformités & CAPA DM avec VOE (Clauses 8.3 & 8.5) ---

func (h *DMQMSHandler) ListNCCAPAs(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	list, err := h.repo.ListNCCAPAs(r.Context(), user.OrganizationID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []domain.DMNonConformityCAPA{}
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *DMQMSHandler) CreateNCCAPA(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var req struct {
		MedicalDeviceID      uuid.UUID `json:"medical_device_id"`
		CAPACode             string    `json:"capa_code"`
		SourceType           string    `json:"source_type"`
		SourceReference      string    `json:"source_reference"`
		LotNumber            string    `json:"lot_number"`
		NCDescription        string    `json:"nc_description"`
		QuarantineDecision   string    `json:"quarantine_decision"`
		RootCauseMethod      string    `json:"root_cause_method"`
		RootCauseSummary     string    `json:"root_cause_summary"`
		ActionPlan           string    `json:"action_plan"`
		ResponsibleName      string    `json:"responsible_name"`
		TargetDate           string    `json:"target_date"`
		VOEObservationPeriod string    `json:"voe_observation_period"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Charge JSON invalide")
		return
	}
	if req.MedicalDeviceID == uuid.Nil || req.NCDescription == "" {
		writeJSONError(w, http.StatusBadRequest, "medical_device_id et nc_description sont obligatoires")
		return
	}
	if req.CAPACode == "" {
		req.CAPACode = fmt.Sprintf("CAPA-DM-%d-%s", time.Now().Year(), uuid.New().String()[:4])
	}
	var target *time.Time
	if req.TargetDate != "" {
		if t, err := time.Parse("2006-01-02", req.TargetDate); err == nil {
			target = &t
		}
	}

	capa := &domain.DMNonConformityCAPA{
		OrganizationID:       user.OrganizationID,
		MedicalDeviceID:      req.MedicalDeviceID,
		CAPACode:             req.CAPACode,
		SourceType:           req.SourceType,
		SourceReference:      req.SourceReference,
		LotNumber:            req.LotNumber,
		NCDescription:        req.NCDescription,
		QuarantineDecision:   req.QuarantineDecision,
		RootCauseMethod:      req.RootCauseMethod,
		RootCauseSummary:     req.RootCauseSummary,
		ActionPlan:           req.ActionPlan,
		ResponsibleName:      req.ResponsibleName,
		TargetDate:           target,
		VOERequired:          true,
		VOEObservationPeriod: req.VOEObservationPeriod,
		CreatedBy:            &user.UserID,
	}
	if err := h.repo.CreateNCCAPA(r.Context(), capa); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionDMCAPACreate,
			EntityType:     "dm_nc_capa",
			EntityID:       capa.ID.String(),
			Details:        map[string]any{"capa_code": capa.CAPACode, "quarantine_decision": capa.QuarantineDecision},
			IPAddress:      r.RemoteAddr,
			UserAgent:      r.UserAgent(),
		})
	}
	writeJSON(w, http.StatusCreated, capa)
}

func (h *DMQMSHandler) VerifyCAPAVOE(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant CAPA invalide")
		return
	}
	var req struct {
		VOEResult string `json:"voe_result"`
		VOENotes  string `json:"voe_notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Charge JSON invalide")
		return
	}
	if req.VOEResult != domain.VOEResultEfficace && req.VOEResult != domain.VOEResultNonEfficace {
		writeJSONError(w, http.StatusBadRequest, "voe_result doit être 'efficace' ou 'non_efficace_reouverture'")
		return
	}
	if req.VOENotes == "" {
		writeJSONError(w, http.StatusBadRequest, "Les preuves et observations de vérification d'efficacité (VOE) sont obligatoires")
		return
	}

	if err := h.repo.VerifyCAPAVOE(r.Context(), user.OrganizationID, id, req.VOEResult, req.VOENotes, user.UserID); err != nil {
		writeJSONError(w, http.StatusNotFound, err.Error())
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionDMCAPAVerifyVOE,
			EntityType:     "dm_nc_capa",
			EntityID:       id.String(),
			Details:        map[string]any{"voe_result": req.VOEResult},
			IPAddress:      r.RemoteAddr,
			UserAgent:      r.UserAgent(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]string{"voe_result": req.VOEResult})
}

func (h *DMQMSHandler) CloseNCCAPA(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if user.Role != string(domain.RoleDirecteurTechnique) && user.Role != string(domain.RolePharmacienAssistant) && user.Role != string(domain.RoleSuperAdminEditeur) {
		writeJSONError(w, http.StatusForbidden, "Seul le Pharmacien Directeur Technique (ou Assistant habilité) peut sceller la clôture d'une CAPA DM")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant CAPA invalide")
		return
	}
	var sigReq struct {
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&sigReq)
	}
	if !verifyElectronicSignatureCredentials(w, r, nil, h.auditService, user, sigReq.Password, sigReq.TOTPCode, "dm_qms_capa", id.String()) {
		return
	}
	capa, err := h.repo.GetNCCAPA(r.Context(), user.OrganizationID, id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "CAPA DM introuvable")
		return
	}

	if err := domain.ValidateCAPAClosure(capa); err != nil {
		writeJSONError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	sealHash := domain.ComputeQMSSealHash("CAPA_CLOSE", capa.CAPACode, capa.MedicalDeviceID.String(), user.UserID.String(), time.Now().UTC())
	if err := h.repo.CloseNCCAPA(r.Context(), user.OrganizationID, id, user.UserID, sealHash); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionDMCAPAClose,
			EntityType:     "dm_nc_capa",
			EntityID:       id.String(),
			Details:        map[string]any{"capa_code": capa.CAPACode, "seal_hash": sealHash},
			IPAddress:      r.RemoteAddr,
			UserAgent:      r.UserAgent(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": domain.CAPAStatusClotureValidee, "seal_hash": sealHash})
}
