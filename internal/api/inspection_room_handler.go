package api

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/domain"
	"homolog/internal/repository"
)

// InspectionRoomHandler expose les endpoints du Jalon 2.14 :
// Salle d'Inspection Virtuelle (sessions temporaires 48h, vue cloisonnée lecture seule, Pack d'Inspection 1 clic SHA-256)
type InspectionRoomHandler struct {
	repo         *repository.InspectionRoomRepository
	auditService *audit.Service
}

// NewInspectionRoomHandler instancie le handler Salle d'Inspection Virtuelle
func NewInspectionRoomHandler(repo *repository.InspectionRoomRepository, auditService *audit.Service) *InspectionRoomHandler {
	return &InspectionRoomHandler{
		repo:         repo,
		auditService: auditService,
	}
}

func isInspectionRoomManager(role string) bool {
	switch domain.UserRole(role) {
	case domain.RoleDirecteurTechnique,
		domain.RolePharmacienAssistant,
		domain.RoleAdminLaboratoire,
		domain.RoleResponsableAffairesReg:
		return true
	default:
		return false
	}
}

// ListInspectors retourne les comptes auditeur_inspecteur de l'organisation
func (h *InspectionRoomHandler) ListInspectors(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isInspectionRoomManager(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Privilège insuffisant pour consulter les comptes inspecteurs")
		return
	}
	inspectors, err := h.repo.ListInspectorUsers(r.Context(), user.OrganizationID)
	if err != nil {
		log.Printf("[ERROR] ListInspectors: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de charger les comptes inspecteurs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"inspectors": inspectors,
		"total":      len(inspectors),
	})
}

// ListSessions liste les sessions de Salle d'Inspection Virtuelle
func (h *InspectionRoomHandler) ListSessions(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	var onlyInspector *uuid.UUID
	if user.Role == string(domain.RoleAuditeurInspecteur) {
		onlyInspector = &user.UserID
	} else if !isInspectionRoomManager(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Accès refusé à la Salle d'Inspection Virtuelle")
		return
	}

	sessions, err := h.repo.ListSessions(r.Context(), user.OrganizationID, onlyInspector)
	if err != nil {
		log.Printf("[ERROR] ListSessions: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de charger les sessions d'inspection")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sessions": sessions,
		"total":    len(sessions),
	})
}

type createInspectionRoomRequest struct {
	SessionCode               string   `json:"session_code"`
	Title                     string   `json:"title"`
	AuthorityName             string   `json:"authority_name"`
	InspectorUserID           string   `json:"inspector_user_id"`
	InspectorName             string   `json:"inspector_name"`
	AllowedDossierIDs         []string `json:"allowed_dossier_ids"`
	AllowedLotReleaseIDs      []string `json:"allowed_lot_release_ids"`
	IncludeCorporateAgrements *bool    `json:"include_corporate_agrements"`
	IncludeSOPs               *bool    `json:"include_sops"`
	IncludeASMFRestricted     *bool    `json:"include_asmf_restricted"`
	IncludeEQMS               *bool    `json:"include_eqms"`
	DurationHours             int      `json:"duration_hours"`
	Notes                     string   `json:"notes"`
}

func parseUUIDSlice(raw []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(raw))
	seen := make(map[uuid.UUID]struct{}, len(raw))
	for _, s := range raw {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		id, err := uuid.Parse(trimmed)
		if err != nil {
			return nil, fmt.Errorf("UUID invalide: %s", trimmed)
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out, nil
}

// CreateSession active une session temporaire de Salle d'Inspection Virtuelle (48h par défaut)
func (h *InspectionRoomHandler) CreateSession(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if user.Role != string(domain.RoleDirecteurTechnique) &&
		user.Role != string(domain.RolePharmacienAssistant) &&
		user.Role != string(domain.RoleAdminLaboratoire) {
		writeJSONError(w, http.StatusForbidden, "Seul le Pharmacien Directeur Technique (ou Assistant DT / Admin Labo) peut ouvrir une Salle d'Inspection Virtuelle")
		return
	}

	var req createInspectionRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	inspectorID, err := uuid.Parse(strings.TrimSpace(req.InspectorUserID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de compte inspecteur invalide")
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Inspection Réglementaire ANPP — Contrôle BPF"
	}
	code := strings.TrimSpace(req.SessionCode)
	if code == "" {
		code = fmt.Sprintf("INSP-%s-%s", time.Now().UTC().Format("20060102"), strings.ToUpper(uuid.New().String()[:4]))
	}
	authority := strings.TrimSpace(req.AuthorityName)
	if authority == "" {
		authority = "ANPP / DVTIV"
	}

	dossierIDs, err := parseUUIDSlice(req.AllowedDossierIDs)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Liste allowed_dossier_ids invalide: "+err.Error())
		return
	}
	lotIDs, err := parseUUIDSlice(req.AllowedLotReleaseIDs)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Liste allowed_lot_release_ids invalide: "+err.Error())
		return
	}

	incCorp := true
	if req.IncludeCorporateAgrements != nil {
		incCorp = *req.IncludeCorporateAgrements
	}
	incSOPs := true
	if req.IncludeSOPs != nil {
		incSOPs = *req.IncludeSOPs
	}
	incASMF := true
	if req.IncludeASMFRestricted != nil {
		incASMF = *req.IncludeASMFRestricted
	}
	incEQMS := true
	if req.IncludeEQMS != nil {
		incEQMS = *req.IncludeEQMS
	}

	sess := &domain.InspectionRoomSession{
		OrganizationID:            user.OrganizationID,
		SessionCode:               code,
		Title:                     title,
		AuthorityName:             authority,
		InspectorUserID:           inspectorID,
		InspectorName:             strings.TrimSpace(req.InspectorName),
		AllowedDossierIDs:         dossierIDs,
		AllowedLotReleaseIDs:      lotIDs,
		IncludeCorporateAgrements: incCorp,
		IncludeSOPs:               incSOPs,
		IncludeASMFRestricted:     incASMF,
		IncludeEQMS:               incEQMS,
		MaskFinancials:            true,
		DurationHours:             req.DurationHours,
		CreatedBy:                 &user.UserID,
		Notes:                     strings.TrimSpace(req.Notes),
	}

	created, err := h.repo.CreateSession(r.Context(), sess)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionInspectionRoomOpened,
			EntityType:     "inspection_room_session",
			EntityID:       created.ID.String(),
			Details: map[string]any{
				"session_code":    created.SessionCode,
				"authority_name":  created.AuthorityName,
				"inspector_uid":   created.InspectorUserID.String(),
				"dossiers_count":  len(created.AllowedDossierIDs),
				"lots_count":      len(created.AllowedLotReleaseIDs),
				"duration_hours":  created.DurationHours,
				"expires_at":      created.ExpiresAt.Format(time.RFC3339),
				"mask_financials": true,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusCreated, created)
}

// ExtendSession prolonge une session d'inspection active (par défaut +24h)
func (h *InspectionRoomHandler) ExtendSession(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isInspectionRoomManager(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Privilège insuffisant")
		return
	}
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de session invalide")
		return
	}
	var req struct {
		AddHours int `json:"add_hours"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.AddHours <= 0 {
		req.AddHours = 24
	}

	updated, err := h.repo.ExtendSession(r.Context(), user.OrganizationID, sessionID, req.AddHours)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Session d'inspection active introuvable")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Impossible de prolonger la session")
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionInspectionRoomExtended,
			EntityType:     "inspection_room_session",
			EntityID:       updated.ID.String(),
			Details: map[string]any{
				"add_hours":  req.AddHours,
				"expires_at": updated.ExpiresAt.Format(time.RFC3339),
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusOK, updated)
}

// RevokeSession ferme immédiatement une Salle d'Inspection Virtuelle
func (h *InspectionRoomHandler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isInspectionRoomManager(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Privilège insuffisant")
		return
	}
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de session invalide")
		return
	}

	if err := h.repo.RevokeSession(r.Context(), user.OrganizationID, sessionID, user.UserID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Session d'inspection active introuvable")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors de la révocation")
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionInspectionRoomRevoked,
			EntityType:     "inspection_room_session",
			EntityID:       sessionID.String(),
			Details:        map[string]any{},
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Location:       strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"status": "revoked"})
}

func (h *InspectionRoomHandler) authorizeSessionAccess(w http.ResponseWriter, r *http.Request) (*domain.InspectionRoomSession, bool) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return nil, false
	}
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de session invalide")
		return nil, false
	}

	sess, err := h.repo.GetSessionByID(r.Context(), user.OrganizationID, sessionID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Session d'inspection introuvable")
			return nil, false
		}
		writeJSONError(w, http.StatusInternalServerError, "Erreur de lecture de la session d'inspection")
		return nil, false
	}

	if user.Role == string(domain.RoleAuditeurInspecteur) {
		if sess.InspectorUserID != user.UserID {
			writeJSONError(w, http.StatusForbidden, "Cette Salle d'Inspection Virtuelle est affectée à un autre inspecteur")
			return nil, false
		}
		if !sess.IsActiveNow {
			writeJSONError(w, http.StatusForbidden, "INSPECTION_SESSION_CLOSED : cette session d'inspection ANPP est expirée ou révoquée")
			return nil, false
		}
		return sess, true
	}

	if !isInspectionRoomManager(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Accès refusé à cette Salle d'Inspection Virtuelle")
		return nil, false
	}
	return sess, true
}

// GetWorkspace retourne la vue cloisonnée en lecture seule de la Salle d'Inspection Virtuelle
func (h *InspectionRoomHandler) GetWorkspace(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	sess, ok := h.authorizeSessionAccess(w, r)
	if !ok {
		return
	}

	ws, err := h.repo.BuildWorkspace(r.Context(), user.OrganizationID, user.OrganizationName, sess)
	if err != nil {
		log.Printf("[ERROR] BuildWorkspace: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de charger le périmètre d'inspection")
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionInspectionRoomAccessed,
			EntityType:     "inspection_room_session",
			EntityID:       sess.ID.String(),
			Details: map[string]any{
				"session_code": sess.SessionCode,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusOK, ws)
}

// ExportInspectionPack génère en 1 clic le Pack d'Inspection officiel (archive ZIP scellée SHA-256)
func (h *InspectionRoomHandler) ExportInspectionPack(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	sess, ok := h.authorizeSessionAccess(w, r)
	if !ok {
		return
	}

	ws, err := h.repo.BuildWorkspace(r.Context(), user.OrganizationID, user.OrganizationName, sess)
	if err != nil {
		log.Printf("[ERROR] ExportInspectionPack BuildWorkspace: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de préparer le Pack d'Inspection")
		return
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	fileHashes := make(map[string]string)
	writeEntry := func(name string, payload []byte) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err := f.Write(payload); err != nil {
			return err
		}
		sum := sha256.Sum256(payload)
		fileHashes[name] = hex.EncodeToString(sum[:])
		return nil
	}

	mustJSON := func(v any) []byte {
		b, _ := json.MarshalIndent(v, "", "  ")
		return b
	}

	eqmsSummaryRow := ""
	if ws.EQMS != nil {
		eqmsSummaryRow = fmt.Sprintf(
			"<tr><td>Sanad eQMS Qualité BPF (Déviations / CAPA / Change Controls / Audits / Réclamations · Loi 25-11)</td><td>%d / %d / %d / %d / %d (Formations SOP : %.0f%%)</td></tr>",
			len(ws.EQMS.Deviations), len(ws.EQMS.CAPAs), len(ws.EQMS.ChangeControls), len(ws.EQMS.Audits), len(ws.EQMS.Complaints), ws.EQMS.TrainingComplianceRate,
		)
	}
	summaryHTML := fmt.Sprintf(`<!DOCTYPE html><html lang="fr"><head><meta charset="UTF-8"><title>Pack d'Inspection ANPP — %s</title>
<style>body{font-family:system-ui,sans-serif;padding:24px;color:#0f172a;}h1{color:#0f766e;}table{width:100%%;border-collapse:collapse;margin:12px 0;}th,td{border:1px solid #cbd5e1;padding:8px;text-align:left;font-size:13px;}th{background:#f1f5f9;}</style></head>
<body><h1>PACK D'INSPECTION RÉGLEMENTAIRE — %s</h1>
<p><strong>Établissement :</strong> %s | <strong>Autorité :</strong> %s | <strong>Inspecteur :</strong> %s</p>
<p><strong>Session :</strong> %s | <strong>Généré (UTC) :</strong> %s | <strong>Secret Commercial (PCSU/FOB) :</strong> Masqué | <strong>Patients Réclamations :</strong> Anonymisés (Loi 25-11)</p>
<table><tr><th>Composant</th><th>Volume inclus</th></tr>
<tr><td>Dossiers CTD / DM circonscrits</td><td>%d</td></tr>
<tr><td>Lots DCE libération / contrôle</td><td>%d</td></tr>
<tr><td>Parties Fermées ASMF 3.2.S</td><td>%d</td></tr>
<tr><td>Agréments MIPH</td><td>%d</td></tr>
<tr><td>SOP Qualité en vigueur</td><td>%d</td></tr>
%s
<tr><td>Entrées Audit Trail SHA-256</td><td>%d</td></tr></table></body></html>`,
		html.EscapeString(sess.SessionCode),
		html.EscapeString(sess.Title),
		html.EscapeString(user.OrganizationName),
		html.EscapeString(sess.AuthorityName),
		html.EscapeString(sess.InspectorName),
		html.EscapeString(sess.SessionCode),
		ws.GeneratedAt.Format(time.RFC3339),
		len(ws.Dossiers), len(ws.Lots), len(ws.ASMFDeposits), len(ws.AgrementsMIPH), len(ws.SOPs), eqmsSummaryRow, len(ws.AuditTrail),
	)

	if err := writeEntry("01_RESUME_INSPECTION.html", []byte(summaryHTML)); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur assemblage ZIP")
		return
	}
	_ = writeEntry("02_DOSSIERS_CTD_DM.json", mustJSON(ws.Dossiers))
	_ = writeEntry("03_LOTS_LIBERATION_DCE.json", mustJSON(ws.Lots))
	_ = writeEntry("04_AGREMENTS_MIPH.json", mustJSON(ws.AgrementsMIPH))
	_ = writeEntry("05_SOPS_EN_VIGUEUR.json", mustJSON(ws.SOPs))
	_ = writeEntry("06_ASMF_3_2_S_METADONNEES.json", mustJSON(ws.ASMFDeposits))
	_ = writeEntry("07_AUDIT_TRAIL_CIRCONSCRIT.json", mustJSON(ws.AuditTrail))
	if ws.EQMS != nil {
		_ = writeEntry("08_SANAD_EQMS_QUALITE.json", mustJSON(ws.EQMS))
	}

	manifest := map[string]any{
		"pack_type":         "SANAD_INSPECTION_READINESS_PACK_V1",
		"session_id":        sess.ID,
		"session_code":      sess.SessionCode,
		"organization_name": user.OrganizationName,
		"authority_name":    sess.AuthorityName,
		"inspector_name":    sess.InspectorName,
		"exported_by":       user.Email,
		"generated_at_utc":  ws.GeneratedAt.Format(time.RFC3339),
		"financials_masked": true,
		"files_sha256":      fileHashes,
	}
	_ = writeEntry("00_MANIFEST_SHA256.json", mustJSON(manifest))

	if err := zw.Close(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Erreur finalisation archive ZIP")
		return
	}

	zipBytes := buf.Bytes()
	packSum := sha256.Sum256(zipBytes)
	packSHA256 := hex.EncodeToString(packSum[:])

	_ = h.repo.RecordPackExport(r.Context(), user.OrganizationID, sess.ID, packSHA256)

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionInspectionPackExported,
			EntityType:     "inspection_room_session",
			EntityID:       sess.ID.String(),
			Details: map[string]any{
				"session_code": sess.SessionCode,
				"pack_sha256":  packSHA256,
				"size_bytes":   len(zipBytes),
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	safeCode := strings.ReplaceAll(sess.SessionCode, `"`, "")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="Pack_Inspection_%s.zip"`, safeCode))
	w.Header().Set("X-Content-SHA256", packSHA256)
	w.Header().Set("X-Sanad-Seal", packSHA256)
	_, _ = w.Write(zipBytes)
}
