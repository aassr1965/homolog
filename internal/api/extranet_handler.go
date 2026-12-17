package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"homolog/internal/audit"
	"homolog/internal/domain"
	"homolog/internal/repository"
	"homolog/internal/storage"
)

const maxASMFUploadBytes int64 = 55 << 20 // 55 Mo max pour une Partie Fermée ASMF 3.2.S (PDF / archive ZIP)

// ExtranetHandler expose les endpoints Jalon 2.5 :
// 1. Cloisonnement & affectations externes (Consultants CRO / Fournisseurs API)
// 2. Coffre-Fort Boîte Noire ASMF / DMF 3.2.S (Restricted Part)
// 3. Tableau de bord des Accords Techniques Qualité (QTA - alertes J-90 / J-30)
type ExtranetHandler struct {
	repo            *repository.ExtranetRepository
	storageProvider storage.StorageProvider
	auditService    *audit.Service
}

// NewExtranetHandler instancie le handler Extranet / ASMF / QTA
func NewExtranetHandler(repo *repository.ExtranetRepository, storageProvider storage.StorageProvider, auditService *audit.Service) *ExtranetHandler {
	return &ExtranetHandler{
		repo:            repo,
		storageProvider: storageProvider,
		auditService:    auditService,
	}
}

// isExtranetAdminRole vérifie les rôles autorisés à piloter les accès externes et QTA (PDT, RA, Admin Labo, Assistant DT)
func isExtranetAdminRole(role string) bool {
	switch domain.UserRole(role) {
	case domain.RoleDirecteurTechnique,
		domain.RoleResponsableAffairesReg,
		domain.RoleAdminLaboratoire,
		domain.RolePharmacienAssistant:
		return true
	default:
		return false
	}
}

// ListExternalUsers retourne la liste des comptes externes (consultant_externe, partenaire_fournisseur_api) de l'organisation
func (h *ExtranetHandler) ListExternalUsers(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isExtranetAdminRole(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Privilège insuffisant pour consulter les comptes externes")
		return
	}
	users, err := h.repo.ListExternalUsers(r.Context(), user.OrganizationID)
	if err != nil {
		log.Printf("[ERROR] ListExternalUsers: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de charger les comptes externes")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users": users,
		"total": len(users),
	})
}

// ListDossierExternalAccess liste les affectations externes d'un dossier CTD/DM
func (h *ExtranetHandler) ListDossierExternalAccess(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isExtranetAdminRole(user.Role) && user.Role != string(domain.RoleAuditeurInspecteur) {
		writeJSONError(w, http.StatusForbidden, "Privilège insuffisant pour consulter les accès externes du dossier")
		return
	}
	dossierID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dossier invalide")
		return
	}

	items, err := h.repo.ListExternalAccessByDossier(r.Context(), user.OrganizationID, dossierID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Dossier introuvable")
			return
		}
		log.Printf("[ERROR] ListDossierExternalAccess: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de charger les accès externes")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"assignments": items,
		"total":       len(items),
	})
}

// GrantExternalAccessRequest payload d'affectation d'un consultant ou fournisseur API sur un dossier
type GrantExternalAccessRequest struct {
	UserID         string   `json:"user_id"`
	AccessScope    string   `json:"access_scope"`
	AllowedModules []string `json:"allowed_modules"`
	ExpiresAt      string   `json:"expires_at"` // Obligatoire (YYYY-MM-DD ou RFC3339)
	Notes          string   `json:"notes"`
}

func parseFlexibleExpiry(raw string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("la date d'expiration contractuelle est obligatoire")
	}
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		u := t.UTC()
		return &u, nil
	}
	if t, err := time.Parse("2006-01-02", trimmed); err == nil {
		// Fin de journée UTC pour la date choisie
		u := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, time.UTC)
		return &u, nil
	}
	return nil, fmt.Errorf("format de date d'expiration invalide (attendu YYYY-MM-DD ou RFC3339)")
}

// GrantDossierExternalAccess affecte un consultant externe ou fournisseur API à un dossier avec date d'expiration obligatoire
func (h *ExtranetHandler) GrantDossierExternalAccess(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isExtranetAdminRole(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Seuls le PDT, le RA ou l'Admin Laboratoire peuvent accorder un accès externe")
		return
	}
	dossierID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dossier invalide")
		return
	}

	var req GrantExternalAccessRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	targetUserID, err := uuid.Parse(strings.TrimSpace(req.UserID))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant utilisateur externe invalide")
		return
	}

	expiresAt, err := parseFlexibleExpiry(req.ExpiresAt)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	asgn := &domain.ExternalAccessAssignment{
		DossierID:      dossierID,
		UserID:         targetUserID,
		AccessScope:    domain.ExternalAccessScope(strings.TrimSpace(req.AccessScope)),
		AllowedModules: req.AllowedModules,
		ExpiresAt:      expiresAt,
		Notes:          strings.TrimSpace(req.Notes),
		CreatedBy:      &user.UserID,
	}

	created, err := h.repo.GrantExternalAccess(r.Context(), user.OrganizationID, asgn)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Dossier introuvable")
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionExternalAccessGranted,
			EntityType:     "dossier_consultant",
			EntityID:       created.ID.String(),
			Details: map[string]any{
				"dossier_id":      dossierID.String(),
				"external_uid":    targetUserID.String(),
				"access_scope":    created.AccessScope,
				"allowed_modules": created.AllowedModules,
				"expires_at":      expiresAt.Format(time.RFC3339),
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusCreated, created)
}

// UpdateDossierExternalAccess prolonge ou modifie une affectation externe
func (h *ExtranetHandler) UpdateDossierExternalAccess(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isExtranetAdminRole(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Privilège insuffisant")
		return
	}
	dossierID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dossier invalide")
		return
	}
	assignmentID, err := uuid.Parse(chi.URLParam(r, "assignmentId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant d'affectation invalide")
		return
	}

	var req struct {
		ExpiresAt      string   `json:"expires_at"`
		AllowedModules []string `json:"allowed_modules"`
		Notes          string   `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	expiresAt, err := parseFlexibleExpiry(req.ExpiresAt)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.repo.UpdateExternalAccess(r.Context(), user.OrganizationID, dossierID, assignmentID, expiresAt, req.AllowedModules, strings.TrimSpace(req.Notes)); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Affectation externe active introuvable")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors de la mise à jour")
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionExternalAccessUpdated,
			EntityType:     "dossier_consultant",
			EntityID:       assignmentID.String(),
			Details: map[string]any{
				"dossier_id": dossierID.String(),
				"expires_at": expiresAt.Format(time.RFC3339),
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"status": "updated"})
}

// RevokeDossierExternalAccess révoque immédiatement l'accès d'un consultant ou partenaire API sur un dossier
func (h *ExtranetHandler) RevokeDossierExternalAccess(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isExtranetAdminRole(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Privilège insuffisant")
		return
	}
	dossierID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dossier invalide")
		return
	}
	assignmentID, err := uuid.Parse(chi.URLParam(r, "assignmentId"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant d'affectation invalide")
		return
	}

	if err := h.repo.RevokeExternalAccess(r.Context(), user.OrganizationID, dossierID, assignmentID, user.UserID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Affectation externe active introuvable")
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
			Action:         audit.ActionExternalAccessRevoked,
			EntityType:     "dossier_consultant",
			EntityID:       assignmentID.String(),
			Details: map[string]any{
				"dossier_id": dossierID.String(),
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"status": "revoked"})
}

// ListASMFDeposits liste les dépôts Partie Fermée ASMF 3.2.S (métadonnées + empreinte SHA-256 uniquement pour le labo)
func (h *ExtranetHandler) ListASMFDeposits(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	var dossierID *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("dossier_id")); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "dossier_id invalide")
			return
		}
		dossierID = &parsed
	}

	var onlyDepositor *uuid.UUID
	if user.Role == string(domain.RolePartenaireFournisseurAPI) {
		onlyDepositor = &user.UserID
	} else if user.Role == string(domain.RoleConsultantExterne) {
		writeJSONError(w, http.StatusForbidden, "Les consultants externes n'ont pas accès aux dépôts Partie Fermée ASMF 3.2.S")
		return
	}

	deposits, err := h.repo.ListASMFDeposits(r.Context(), user.OrganizationID, dossierID, onlyDepositor)
	if err != nil {
		log.Printf("[ERROR] ListASMFDeposits: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de charger les dépôts ASMF")
		return
	}

	// Règle Boîte Noire : seul le fournisseur déposant ou l'inspecteur ANPP peut télécharger le fichier brut
	for i := range deposits {
		deposits[i].CanDownloadRaw = (user.Role == string(domain.RoleAuditeurInspecteur)) ||
			(user.Role == string(domain.RolePartenaireFournisseurAPI) && deposits[i].DepositedBy == user.UserID)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"deposits": deposits,
		"total":    len(deposits),
	})
}

// UploadASMFDeposit permet au Partenaire Fournisseur API de déposer la Partie Fermée (Restricted Part 3.2.S) en mode Boîte Noire
func (h *ExtranetHandler) UploadASMFDeposit(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if user.Role != string(domain.RolePartenaireFournisseurAPI) {
		writeJSONError(w, http.StatusForbidden, "Seul un compte Partenaire Fournisseur API (ASMF Holder) peut déposer une Partie Fermée 3.2.S")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxASMFUploadBytes)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "Fichier trop volumineux ou formulaire multipart invalide (max 55 Mo)")
		return
	}

	dossierIDStr := strings.TrimSpace(r.FormValue("dossier_id"))
	dossierID, err := uuid.Parse(dossierIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dossier invalide")
		return
	}

	// Vérification stricte de l'affectation active non expirée et non révoquée
	hasAccess, err := h.repo.HasActiveExternalAccess(r.Context(), user.OrganizationID, dossierID, user.UserID)
	if err != nil || !hasAccess {
		writeJSONError(w, http.StatusForbidden, "Accès refusé : vous ne disposez pas d'une affectation active sur ce dossier")
		return
	}

	supplierName := strings.TrimSpace(r.FormValue("supplier_name"))
	substanceName := strings.TrimSpace(r.FormValue("substance_name"))
	asmfRef := strings.TrimSpace(r.FormValue("asmf_reference"))
	sectionCode := strings.TrimSpace(r.FormValue("section_code"))
	versionLabel := strings.TrimSpace(r.FormValue("version_label"))
	notes := strings.TrimSpace(r.FormValue("notes"))

	if supplierName == "" {
		supplierName = strings.TrimSpace(user.FirstName + " " + user.LastName)
	}
	if substanceName == "" || asmfRef == "" {
		writeJSONError(w, http.StatusBadRequest, "Le nom de la substance active (DCI) et la référence ASMF/DMF sont obligatoires")
		return
	}
	if sectionCode == "" {
		sectionCode = "3.2.S"
	}
	if !domain.IsValidASMFSectionCode(sectionCode) {
		writeJSONError(w, http.StatusBadRequest, "Le dépôt Boîte Noire est strictement réservé aux sections 3.2.S (Substance Active)")
		return
	}
	if versionLabel == "" {
		versionLabel = "v1.0"
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Le fichier Partie Fermée (PDF ou archive ZIP) est obligatoire")
		return
	}
	defer file.Close()

	// Lecture de l'en-tête pour vérification MIME réelle (PDF ou ZIP uniquement)
	sniffBuf := make([]byte, 512)
	n, readErr := file.Read(sniffBuf)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		writeJSONError(w, http.StatusBadRequest, "Impossible de lire le fichier téléversé")
		return
	}
	detectedMIME := http.DetectContentType(sniffBuf[:n])
	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowedMIME := detectedMIME == "application/pdf" ||
		detectedMIME == "application/zip" ||
		detectedMIME == "application/x-zip-compressed" ||
		(detectedMIME == "application/octet-stream" && (ext == ".pdf" || ext == ".zip"))
	if !allowedMIME {
		writeJSONError(w, http.StatusBadRequest, "Format non autorisé pour un dépôt ASMF : seuls les fichiers PDF et archives ZIP sont acceptés")
		return
	}

	fullReader := io.MultiReader(bytes.NewReader(sniffBuf[:n]), file)
	if h.storageProvider == nil {
		writeJSONError(w, http.StatusInternalServerError, "Service de stockage sécurisé indisponible")
		return
	}

	fileSHA256, sizeBytes, storagePath, err := h.storageProvider.SaveForTenant(r.Context(), user.OrganizationID.String(), fullReader)
	if err != nil {
		log.Printf("[ERROR] UploadASMFDeposit SaveForTenant: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors du chiffrement et du stockage du dépôt ASMF")
		return
	}

	dep := &domain.ASMFRestrictedDeposit{
		OrganizationID:   user.OrganizationID,
		DossierID:        dossierID,
		DepositedBy:      user.UserID,
		SupplierName:     supplierName,
		SubstanceName:    substanceName,
		ASMFReference:    asmfRef,
		SectionCode:      strings.ToUpper(sectionCode),
		VersionLabel:     versionLabel,
		OriginalFilename: filepath.Base(header.Filename),
		MimeType:         detectedMIME,
		FileSizeBytes:    sizeBytes,
		FileSHA256:       fileSHA256,
		StoragePath:      storagePath,
		EncryptionStatus: "AES-256-GCM",
		Status:           domain.ASMFStatusDeposeScelle,
		Notes:            notes,
		CanDownloadRaw:   true,
	}

	created, err := h.repo.CreateASMFDeposit(r.Context(), dep)
	if err != nil {
		log.Printf("[ERROR] CreateASMFDeposit: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors de l'enregistrement du dépôt ASMF")
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionASMFRestrictedDeposited,
			EntityType:     "asmf_restricted_deposit",
			EntityID:       created.ID.String(),
			Details: map[string]any{
				"dossier_id":     dossierID.String(),
				"asmf_reference": created.ASMFReference,
				"section_code":   created.SectionCode,
				"substance_name": created.SubstanceName,
				"file_sha256":    created.FileSHA256,
				"seal_hash":      created.SealHash,
				"size_bytes":     created.FileSizeBytes,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusCreated, created)
}

// DownloadASMFDeposit applique la règle Boîte Noire bidirectionnelle :
// - HTTP 403 systématique pour TOUS les collaborateurs internes du laboratoire (PDT, RA, QA, Maker, Admin)
// - Téléchargement autorisé UNIQUEMENT au fournisseur API déposant OU à un inspecteur ANPP (auditeur_inspecteur)
func (h *ExtranetHandler) DownloadASMFDeposit(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	depositID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dépôt ASMF invalide")
		return
	}

	dep, err := h.repo.GetASMFDepositByID(r.Context(), user.OrganizationID, depositID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Dépôt ASMF introuvable")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Erreur de lecture du dépôt ASMF")
		return
	}

	isDepositor := user.Role == string(domain.RolePartenaireFournisseurAPI) && dep.DepositedBy == user.UserID
	isInspector := user.Role == string(domain.RoleAuditeurInspecteur)

	if !isDepositor && !isInspector {
		if h.auditService != nil {
			_, _ = h.auditService.Log(r.Context(), &audit.Entry{
				OrganizationID: user.OrganizationID,
				UserID:         &user.UserID,
				UserEmail:      user.Email,
				UserRole:       user.Role,
				Action:         audit.ActionASMFBlackBoxBlocked,
				EntityType:     "asmf_restricted_deposit",
				EntityID:       dep.ID.String(),
				Details: map[string]any{
					"asmf_reference": dep.ASMFReference,
					"reason":         "confidentialité Boîte Noire ASMF 3.2.S (téléchargement réservé au fournisseur API ou à l'évaluateur ANPP)",
				},
				IPAddress: getClientIP(r),
				UserAgent: r.UserAgent(),
				Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
			})
		}
		writeJSONError(w, http.StatusForbidden, "Confidentialité Boîte Noire ASMF (Restricted Part 3.2.S) : le laboratoire demandeur ne peut pas télécharger la Partie Fermée du fabricant de substance active. Consultez le certificat d'intégrité SHA-256.")
		return
	}

	if h.storageProvider == nil {
		writeJSONError(w, http.StatusInternalServerError, "Service de stockage indisponible")
		return
	}
	rc, err := h.storageProvider.Open(r.Context(), dep.StoragePath)
	if err != nil {
		log.Printf("[ERROR] DownloadASMFDeposit Open: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible d'ouvrir le fichier chiffré")
		return
	}
	defer rc.Close()

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionASMFRestrictedDownloaded,
			EntityType:     "asmf_restricted_deposit",
			EntityID:       dep.ID.String(),
			Details: map[string]any{
				"asmf_reference": dep.ASMFReference,
				"file_sha256":    dep.FileSHA256,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	safeName := strings.ReplaceAll(filepath.Base(dep.OriginalFilename), `"`, "")
	w.Header().Set("Content-Type", dep.MimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	w.Header().Set("X-Content-SHA256", dep.FileSHA256)
	w.Header().Set("X-Sanad-Seal", dep.SealHash)
	_, _ = io.Copy(w, rc)
}

// GetASMFReceipt génère l'attestation de complétude & intégrité SHA-256 (sans jamais exposer le binaire Partie Fermée)
func (h *ExtranetHandler) GetASMFReceipt(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if user.Role == string(domain.RoleConsultantExterne) {
		writeJSONError(w, http.StatusForbidden, "Accès refusé aux consultants externes")
		return
	}
	depositID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dépôt ASMF invalide")
		return
	}

	dep, err := h.repo.GetASMFDepositByID(r.Context(), user.OrganizationID, depositID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Dépôt ASMF introuvable")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Erreur de lecture du dépôt ASMF")
		return
	}
	if user.Role == string(domain.RolePartenaireFournisseurAPI) && dep.DepositedBy != user.UserID {
		writeJSONError(w, http.StatusForbidden, "Accès refusé à un dépôt ASMF d'un autre partenaire")
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionASMFReceiptViewed,
			EntityType:     "asmf_restricted_deposit",
			EntityID:       dep.ID.String(),
			Details: map[string]any{
				"asmf_reference": dep.ASMFReference,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	if r.URL.Query().Get("format") == "json" {
		writeJSON(w, http.StatusOK, map[string]any{
			"certificate_type":  "ATTESTATION_DEPOT_ASMF_3_2_S_BOITE_NOIRE",
			"deposit_id":        dep.ID,
			"dossier_code":      dep.DossierCode,
			"asmf_reference":    dep.ASMFReference,
			"substance_name":    dep.SubstanceName,
			"supplier_name":     dep.SupplierName,
			"section_code":      dep.SectionCode,
			"version_label":     dep.VersionLabel,
			"file_size_bytes":   dep.FileSizeBytes,
			"file_sha256":       dep.FileSHA256,
			"encryption_status": dep.EncryptionStatus,
			"seal_hash":         dep.SealHash,
			"deposited_at_utc":  dep.CreatedAt.UTC().Format(time.RFC3339),
			"organization_name": user.OrganizationName,
		})
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Sanad-Seal", dep.SealHash)
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="fr"><head><meta charset="UTF-8"><title>Certificat de Dépôt ASMF %s</title>
<style>
body{font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif;background:#f8fafc;color:#0f172a;margin:0;padding:24px;}
.card{max-width:780px;margin:0 auto;background:#fff;border:1px solid #cbd5e1;border-radius:12px;padding:28px;box-shadow:0 8px 24px rgba(15,23,42,.08);}
.hdr{display:flex;justify-content:space-between;align-items:flex-start;border-bottom:2px solid #0f766e;padding-bottom:14px;margin-bottom:20px;gap:12px;flex-wrap:wrap;}
.badge{background:#ecfdf5;color:#065f46;border:1px solid #10b981;border-radius:999px;padding:4px 12px;font-size:12px;font-weight:700;}
table{width:100%%;border-collapse:collapse;margin:14px 0;}
th,td{text-align:left;padding:9px 10px;border-bottom:1px solid #e2e8f0;font-size:13px;word-break:break-word;}
th{width:34%%;color:#475569;font-weight:600;background:#f8fafc;}
.mono{font-family:ui-monospace,SFMono-Regular,Consolas,monospace;font-size:12px;background:#f1f5f9;padding:4px 6px;border-radius:4px;}
.box{background:#eff6ff;border-left:4px solid #1d4ed8;padding:12px 14px;font-size:12.5px;color:#1e3a8a;margin-top:18px;border-radius:4px;}
@media print{body{background:#fff;padding:0;}.card{box-shadow:none;border:none;}}
</style></head><body><div class="card">
<div class="hdr"><div><h1 style="margin:0;font-size:19px;color:#0f766e;">ATTESTATION DE DÉPÔT SCELLÉ — PARTIE FERMÉE ASMF (3.2.S)</h1>
<div style="font-size:12.5px;color:#64748b;margin-top:4px;">Plateforme GxP SANAD PHARMA · %s · Mode Boîte Noire ANPP / 21 CFR Part 11</div></div>
<span class="badge">SCELLÉ SHA-256 · %s</span></div>
<table>
<tr><th>Dossier CTD concerné</th><td><strong>%s</strong></td></tr>
<tr><th>Référence ASMF / DMF</th><td><strong>%s</strong> (Version %s)</td></tr>
<tr><th>Section CTD</th><td>%s (Restricted Part — Partie Fermée)</td></tr>
<tr><th>Substance Active (DCI)</th><td>%s</td></tr>
<tr><th>Fabricant / Titulaire ASMF</th><td>%s</td></tr>
<tr><th>Horodatage UTC du dépôt</th><td>%s</td></tr>
<tr><th>Taille du fichier chiffré</th><td>%d octets (Chiffrement au repos : %s)</td></tr>
<tr><th>Empreinte SHA-256 du fichier</th><td><span class="mono">%s</span></td></tr>
<tr><th>Sceau cryptographique SANAD</th><td><span class="mono">%s</span></td></tr>
</table>
<div class="box"><strong>Garantie de confidentialité Boîte Noire (Propriété Intellectuelle API) :</strong> Le fichier binaire chiffré de la Partie Fermée 3.2.S est strictement inaccessible en téléchargement au laboratoire demandeur. Seuls le fournisseur API déposant et l'évaluateur/inspecteur ANPP habilité peuvent y accéder. Cette attestation prouve la complétude et l'intégrité cryptographique de la pièce pour le dossier d'enregistrement.</div>
</div></body></html>`,
		html.EscapeString(dep.ASMFReference),
		html.EscapeString(user.OrganizationName),
		html.EscapeString(dep.EncryptionStatus),
		html.EscapeString(dep.DossierCode),
		html.EscapeString(dep.ASMFReference),
		html.EscapeString(dep.VersionLabel),
		html.EscapeString(dep.SectionCode),
		html.EscapeString(dep.SubstanceName),
		html.EscapeString(dep.SupplierName),
		html.EscapeString(dep.CreatedAt.UTC().Format(time.RFC3339)),
		dep.FileSizeBytes,
		html.EscapeString(dep.EncryptionStatus),
		html.EscapeString(dep.FileSHA256),
		html.EscapeString(dep.SealHash),
	)
}

// ListQTAs retourne le tableau de bord des Accords Techniques Qualité (QTA) et ses alertes J-90 / J-30 / Expiré
func (h *ExtranetHandler) ListQTAs(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if user.Role == string(domain.RoleConsultantExterne) || user.Role == string(domain.RolePartenaireFournisseurAPI) || user.Role == string(domain.RoleAuditeurInspecteur) {
		writeJSONError(w, http.StatusForbidden, "Les tiers externes et inspecteurs ANPP n'ont pas accès au registre global des QTA")
		return
	}

	statusFilter := r.URL.Query().Get("status_filter")
	items, summary, err := h.repo.ListQTAs(r.Context(), user.OrganizationID, statusFilter)
	if err != nil {
		log.Printf("[ERROR] ListQTAs: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de charger les Accords Techniques Qualité (QTA)")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"summary": summary,
		"qtas":    items,
		"total":   len(items),
	})
}

type qtaUpsertRequest struct {
	QTAReference     string `json:"qta_reference"`
	PartnerName      string `json:"partner_name"`
	PartnerType      string `json:"partner_type"`
	PartnerCountry   string `json:"partner_country"`
	SubstanceOrScope string `json:"substance_or_scope"`
	LinkedDossierID  string `json:"linked_dossier_id,omitempty"`
	LinkedUserID     string `json:"linked_user_id,omitempty"`
	SignedAt         string `json:"signed_at,omitempty"`
	ExpiresAt        string `json:"expires_at"`
	Status           string `json:"status,omitempty"`
	OwnerName        string `json:"owner_name,omitempty"`
	Notes            string `json:"notes,omitempty"`
}

func parseQTAPayload(req qtaUpsertRequest, requireRef bool) (*domain.QualityTechnicalAgreement, *time.Time, time.Time, error) {
	ref := strings.TrimSpace(req.QTAReference)
	partner := strings.TrimSpace(req.PartnerName)
	pt := strings.TrimSpace(req.PartnerType)
	if pt == "" {
		pt = string(domain.QTAPartnerAPISupplier)
	}
	if requireRef && ref == "" {
		return nil, nil, time.Time{}, fmt.Errorf("la référence QTA est obligatoire (ex: QTA-2026-API-01)")
	}
	if partner == "" {
		return nil, nil, time.Time{}, fmt.Errorf("le nom du partenaire/fournisseur est obligatoire")
	}
	if !domain.IsValidQTAPartnerType(pt) {
		return nil, nil, time.Time{}, fmt.Errorf("type de partenaire QTA invalide (api_supplier, cmo, cro, lab_qc)")
	}
	expTime, err := time.Parse("2006-01-02", strings.TrimSpace(req.ExpiresAt))
	if err != nil {
		return nil, nil, time.Time{}, fmt.Errorf("date d'expiration QTA invalide (format attendu YYYY-MM-DD)")
	}
	var signedTime *time.Time
	if s := strings.TrimSpace(req.SignedAt); s != "" {
		st, err := time.Parse("2006-01-02", s)
		if err != nil {
			return nil, nil, time.Time{}, fmt.Errorf("date de signature QTA invalide (format attendu YYYY-MM-DD)")
		}
		signedTime = &st
	}

	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = "actif"
	}
	if status != "actif" && status != "suspendu" && status != "resilie" {
		return nil, nil, time.Time{}, fmt.Errorf("statut QTA invalide (actif, suspendu, resilie)")
	}

	var linkedDossierID *uuid.UUID
	if s := strings.TrimSpace(req.LinkedDossierID); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, nil, time.Time{}, fmt.Errorf("linked_dossier_id invalide")
		}
		linkedDossierID = &id
	}
	var linkedUserID *uuid.UUID
	if s := strings.TrimSpace(req.LinkedUserID); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, nil, time.Time{}, fmt.Errorf("linked_user_id invalide")
		}
		linkedUserID = &id
	}

	q := &domain.QualityTechnicalAgreement{
		QTAReference:     ref,
		PartnerName:      partner,
		PartnerType:      domain.QTAPartnerType(pt),
		PartnerCountry:   strings.TrimSpace(req.PartnerCountry),
		SubstanceOrScope: strings.TrimSpace(req.SubstanceOrScope),
		LinkedDossierID:  linkedDossierID,
		LinkedUserID:     linkedUserID,
		Status:           status,
		OwnerName:        strings.TrimSpace(req.OwnerName),
		Notes:            strings.TrimSpace(req.Notes),
	}
	return q, signedTime, expTime, nil
}

// CreateQTA crée un nouvel Accord Technique Qualité (QTA)
func (h *ExtranetHandler) CreateQTA(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isExtranetAdminRole(user.Role) && user.Role != string(domain.RoleContributeurQualiteBPF) {
		writeJSONError(w, http.StatusForbidden, "Privilège insuffisant pour créer un QTA")
		return
	}

	var req qtaUpsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	q, signedAt, expiresAt, err := parseQTAPayload(req, true)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	q.OrganizationID = user.OrganizationID
	q.CreatedBy = &user.UserID
	if q.OwnerName == "" {
		q.OwnerName = strings.TrimSpace(user.FirstName + " " + user.LastName)
	}

	created, err := h.repo.CreateQTA(r.Context(), q, signedAt, expiresAt)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			writeJSONError(w, http.StatusConflict, "Une référence QTA identique existe déjà dans cette organisation")
			return
		}
		log.Printf("[ERROR] CreateQTA: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors de la création du QTA")
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionQTACreated,
			EntityType:     "quality_technical_agreement",
			EntityID:       created.ID.String(),
			Details: map[string]any{
				"qta_reference": created.QTAReference,
				"partner_name":  created.PartnerName,
				"expires_at":    created.ExpiresAt,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusCreated, created)
}

// UpdateQTA met à jour un Accord Technique Qualité (QTA)
func (h *ExtranetHandler) UpdateQTA(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isExtranetAdminRole(user.Role) && user.Role != string(domain.RoleContributeurQualiteBPF) {
		writeJSONError(w, http.StatusForbidden, "Privilège insuffisant pour modifier un QTA")
		return
	}
	qtaID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant QTA invalide")
		return
	}

	var req qtaUpsertRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	q, signedAt, expiresAt, err := parseQTAPayload(req, false)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if err := h.repo.UpdateQTA(r.Context(), user.OrganizationID, qtaID, q, signedAt, expiresAt); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Accord QTA introuvable")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors de la mise à jour du QTA")
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionQTAUpdated,
			EntityType:     "quality_technical_agreement",
			EntityID:       qtaID.String(),
			Details: map[string]any{
				"partner_name": q.PartnerName,
				"status":       q.Status,
				"expires_at":   expiresAt.Format("2006-01-02"),
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
			Location:  strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"status": "updated"})
}

// DeleteQTA supprime un Accord Technique Qualité (QTA)
func (h *ExtranetHandler) DeleteQTA(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}
	if !isExtranetAdminRole(user.Role) {
		writeJSONError(w, http.StatusForbidden, "Seuls le PDT, le RA ou l'Admin Laboratoire peuvent supprimer un QTA")
		return
	}
	qtaID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant QTA invalide")
		return
	}

	if err := h.repo.DeleteQTA(r.Context(), user.OrganizationID, qtaID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Accord QTA introuvable")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Erreur lors de la suppression du QTA")
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         audit.ActionQTADeleted,
			EntityType:     "quality_technical_agreement",
			EntityID:       qtaID.String(),
			Details:        map[string]any{},
			IPAddress:      getClientIP(r),
			UserAgent:      r.UserAgent(),
			Location:       strings.TrimSpace(r.Header.Get("X-Client-Location")),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}
