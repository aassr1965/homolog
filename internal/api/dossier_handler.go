package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"homolog/internal/audit"
	"homolog/internal/domain"
	"homolog/internal/reporting"
	"homolog/internal/repository"
	"homolog/internal/storage"
)

// DossierHandler gère les endpoints REST du moteur de dossiers ANPP et checklists CTD
type DossierHandler struct {
	repo            *repository.DossierRepository
	pharmaRepo      *repository.PharmaRepository
	gedRepo         *repository.GEDRepository
	auditService    *audit.Service
	pool            *pgxpool.Pool
	storageProvider storage.StorageProvider
}

// WithStorage rattache le fournisseur de stockage CAS au DossierHandler pour l'archivage GED automatique.
func (h *DossierHandler) WithStorage(storageProvider storage.StorageProvider) *DossierHandler {
	h.storageProvider = storageProvider
	return h
}

// NewDossierHandler initialise le gestionnaire d'API des dossiers
func NewDossierHandler(
	repo *repository.DossierRepository,
	pharmaRepo *repository.PharmaRepository,
	gedRepo *repository.GEDRepository,
	auditService *audit.Service,
	pool *pgxpool.Pool,
) *DossierHandler {
	return &DossierHandler{
		repo:         repo,
		pharmaRepo:   pharmaRepo,
		gedRepo:      gedRepo,
		auditService: auditService,
		pool:         pool,
	}
}

// ListDossiers retourne tous les dossiers réglementaires de l'organisation (avec cloisonnement pour les consultants)
func (h *DossierHandler) ListDossiers(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	procFilter := r.URL.Query().Get("procedure_code")
	statusFilter := r.URL.Query().Get("status")

	var restrictedUserID *uuid.UUID
	// Principe du "Besoin d'en connaître" (Need-to-Know) : Les contributeurs opérationnels, consultants, partenaires API et inspecteurs ANPP
	// ne voient que les dossiers auxquels ils sont expressément affectés (ou activés en Salle d'Inspection Virtuelle)
	if user.Role == string(domain.RoleConsultantExterne) ||
		user.Role == string(domain.RolePartenaireFournisseurAPI) ||
		user.Role == string(domain.RoleAuditeurInspecteur) ||
		user.Role == string(domain.RoleContributeurQualiteBPF) ||
		user.Role == string(domain.RoleContributeurRDProd) {
		restrictedUserID = &user.UserID
	}

	dossiers, err := h.repo.ListDossiers(r.Context(), user.OrganizationID, restrictedUserID, procFilter, statusFilter)
	if err != nil {
		log.Printf("[ERROR] ListDossiers: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de charger les dossiers")
		return
	}

	if dossiers == nil {
		dossiers = []domain.Dossier{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"dossiers": dossiers,
		"total":    len(dossiers),
	})
}

// GetDossier retourne un dossier avec l'ensemble de ses exigences de checklist et documents GED associés
func (h *DossierHandler) GetDossier(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	dossierIDStr := chi.URLParam(r, "id")
	dossierID, err := uuid.Parse(dossierIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dossier invalide")
		return
	}

	// 1. Cloisonnement strict "Besoin d'en connaître" (Need-to-Know) pour les contributeurs, consultants, partenaires API et inspecteurs ANPP
	isOperational := user.Role == string(domain.RoleConsultantExterne) ||
		user.Role == string(domain.RolePartenaireFournisseurAPI) ||
		user.Role == string(domain.RoleAuditeurInspecteur) ||
		user.Role == string(domain.RoleContributeurQualiteBPF) ||
		user.Role == string(domain.RoleContributeurRDProd)

	var assignment *domain.DossierAssignment
	if isOperational && h.repo != nil {
		asgn, err := h.repo.GetDossierAssignment(r.Context(), dossierID, user.UserID)
		if err != nil || asgn == nil {
			writeJSONError(w, http.StatusForbidden, "Accès réglementaire refusé : Vous n'êtes pas affecté à ce dossier (Principe du Secret & Besoin d'en connaître)")
			return
		}
		assignment = asgn
	}

	dossier, err := h.repo.GetDossierByID(r.Context(), user.OrganizationID, dossierID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Dossier réglementaire introuvable")
			return
		}
		log.Printf("[ERROR] GetDossierByID %s: %v", dossierID, err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de charger le dossier")
		return
	}

	// 2. Secret Commercial (1.A.4, 1.H.4, 1.H.5) : Réservé exclusivement à la Direction (PDT, RA)
	// ou aux collaborateurs disposant de l'habilitation can_view_financials
	isDirectorOrRA := user.Role == string(domain.RoleDirecteurTechnique) || user.Role == string(domain.RoleResponsableAffairesReg)
	canViewFinancials := isDirectorOrRA || (assignment != nil && assignment.CanViewFinancials)

	// 3. Secret Industriel (3.2.S, 3.2.P) : Réservé aux équipes internes du laboratoire
	// Les prestataires externes (CRO) sont masqués sauf habilitation expresse can_view_industrial_secret
	canViewIndustrial := user.Role != string(domain.RoleConsultantExterne) || (assignment != nil && assignment.CanViewIndustrialSecret)

	// 3bis. Cloisonnement Extranet Fournisseur API (Jalon 2.5) : ne voit strictement que les items 3.2.S (Substance Active)
	if dossier != nil && user.Role == string(domain.RolePartenaireFournisseurAPI) {
		filtered := make([]domain.ChecklistItem, 0)
		for _, item := range dossier.Items {
			if strings.HasPrefix(strings.ToUpper(item.ItemCode), "3.2.S") || strings.EqualFold(item.SubModule, "3.2.S") {
				filtered = append(filtered, item)
			}
		}
		dossier.Items = filtered
		dossier.ChecklistData = filtered
	} else if dossier != nil {
		for i := range dossier.Items {
			secClass := dossier.Items[i].SecurityClassification
			code := dossier.Items[i].ItemCode
			subMod := dossier.Items[i].SubModule

			// Masquage Secret Commercial
			if (secClass == domain.ClassificationSecretCommercial || code == "1.A.4" || code == "1.H.4" || code == "1.H.5") && !canViewFinancials {
				dossier.Items[i].TitleFR = "[SECRET COMMERCIAL] Données financières confidentielles réservées à la direction"
				dossier.Items[i].DescriptionFR = "Pièce protégée par le secret des affaires du laboratoire (Section 7.2.2)."
				dossier.Items[i].GEDDocumentID = nil
				dossier.Items[i].GEDDocument = nil
			}

			// Masquage Secret Industriel pour les prestataires externes
			if (secClass == domain.ClassificationSecretIndustriel || strings.HasPrefix(code, "3.2.S") || strings.HasPrefix(code, "3.2.P") || subMod == "3.2.S" || subMod == "3.2.P") && !canViewIndustrial {
				dossier.Items[i].TitleFR = "[SECRET INDUSTRIEL] Synthèse et procédé de fabrication réservés aux équipes internes"
				dossier.Items[i].DescriptionFR = "Propriété intellectuelle et secret industriel breveté du fabricant (Section 7.2.2)."
				dossier.Items[i].GEDDocumentID = nil
				dossier.Items[i].GEDDocument = nil
			}
		}
	}

	writeJSON(w, http.StatusOK, dossier)
}

// CreateDossierRequest payload pour la création d'un dossier
type CreateDossierRequest struct {
	DossierCode           string               `json:"dossier_code"`
	ProcedureCode         domain.ProcedureCode `json:"procedure_code"`
	ProductType           domain.ProductType   `json:"product_type"` // "medicament" ou "dispositif_medical"
	MedicineID            *uuid.UUID           `json:"medicine_id,omitempty"`
	MedicalDeviceID       *uuid.UUID           `json:"medical_device_id,omitempty"`
	InternalReference     string               `json:"internal_reference"`
	TargetDepositDate     *string              `json:"target_deposit_date,omitempty"` // YYYY-MM-DD
	SubmissionNotes       *string              `json:"submission_notes,omitempty"`
	OriginType            string               `json:"origin_type,omitempty"`             // "fabrication_locale" ou "importe" (Note 41-2026)
	IsPharmaEstablishment *bool                `json:"is_pharma_establishment,omitempty"` // true par défaut (Note 41-2026)
}

// CreateDossier crée un nouveau dossier réglementaire et auto-génère sa checklist complète
func (h *DossierHandler) CreateDossier(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	var req CreateDossierRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	// Normalisation
	req.DossierCode = strings.TrimSpace(req.DossierCode)
	req.InternalReference = strings.TrimSpace(req.InternalReference)

	if req.DossierCode == "" {
		writeJSONError(w, http.StatusBadRequest, "Le code dossier (ex: DOS-2026-AMOX-NI) est obligatoire")
		return
	}
	if req.InternalReference == "" {
		req.InternalReference = req.DossierCode
	}

	if req.ProductType == "" {
		if req.ProcedureCode == domain.ProcedureDM {
			req.ProductType = domain.ProductTypeDispositifMedical
		} else {
			req.ProductType = domain.ProductTypeMedicament
		}
	}
	// Normalisation réglementaire : un dossier Dispositif Médical (hors Note 41-2026) relève toujours de HOMOLOG_DM
	if req.ProductType == domain.ProductTypeDispositifMedical && req.ProcedureCode != domain.ProcedureClassification {
		req.ProcedureCode = domain.ProcedureDM
	}

	dossier := &domain.Dossier{
		ID:                uuid.New(),
		OrganizationID:    user.OrganizationID,
		MedicineID:        req.MedicineID,
		MedicalDeviceID:   req.MedicalDeviceID,
		ProductType:       req.ProductType,
		DossierCode:       req.DossierCode,
		ProcedureCode:     req.ProcedureCode,
		InternalReference: req.InternalReference,
		SubmissionNotes:   req.SubmissionNotes,
		ResponsibleID:     &user.UserID,
		Status:            domain.DossierStatusInPreparation,
	}

	if req.TargetDepositDate != nil && strings.TrimSpace(*req.TargetDepositDate) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*req.TargetDepositDate))
		if err == nil {
			dossier.TargetDepositDate = &t
		}
	}

	// Génération de la Checklist réglementaire selon la typologie officielle ANPP
	var items []domain.ChecklistItem

	if req.ProcedureCode == domain.ProcedureClassification {
		originType := strings.TrimSpace(req.OriginType)
		if originType == "" {
			if req.MedicalDeviceID != nil {
				if dm, err := h.pharmaRepo.GetMedicalDeviceByID(r.Context(), user.OrganizationID, *req.MedicalDeviceID); err == nil {
					originType = dm.OriginType
				}
			} else if req.MedicineID != nil {
				if med, err := h.pharmaRepo.GetMedicineByID(r.Context(), user.OrganizationID, *req.MedicineID); err == nil {
					originType = string(med.OriginType)
				}
			}
		}
		isPharmaEst := true
		if req.IsPharmaEstablishment != nil {
			isPharmaEst = *req.IsPharmaEstablishment
		}
		items = domain.GenerateClassificationChecklist(originType, isPharmaEst)
	} else {
		switch req.ProductType {
		case domain.ProductTypeMedicament:
			if req.MedicineID == nil {
				writeJSONError(w, http.StatusBadRequest, "L'identifiant du médicament (medicine_id) est obligatoire")
				return
			}

			// Récupération de la fiche médicament pour les règles spécifiques (princeps, origine, forme)
			med, err := h.pharmaRepo.GetMedicineByID(r.Context(), user.OrganizationID, *req.MedicineID)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "Médicament sélectionné introuvable dans le référentiel")
				return
			}

			isPrinceps := med.OriginType == domain.OriginPrinceps
			items = domain.GenerateCTDChecklist(req.ProcedureCode, med.OriginType, isPrinceps)
		case domain.ProductTypeDispositifMedical:
			if req.MedicalDeviceID == nil {
				writeJSONError(w, http.StatusBadRequest, "L'identifiant du dispositif médical (medical_device_id) est obligatoire")
				return
			}

			dm, err := h.pharmaRepo.GetMedicalDeviceByID(r.Context(), user.OrganizationID, *req.MedicalDeviceID)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "Dispositif médical sélectionné introuvable")
				return
			}

			items = domain.GenerateDMChecklist(dm.DMClass, dm.IsSterile, dm.OriginType)
		default:
			writeJSONError(w, http.StatusBadRequest, "Type de produit non pris en charge")
			return
		}
	}

	created, err := h.repo.CreateDossier(r.Context(), dossier, items)
	if err != nil {
		log.Printf("[ERROR] CreateDossier: %v", err)
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("Création du dossier impossible : %v", err))
		return
	}

	// Audit Trail BPF (21 CFR Part 11)
	_, _ = h.auditService.Log(r.Context(), &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         audit.ActionDossierCreate,
		EntityType:     "dossier",
		EntityID:       created.ID.String(),
		Details: map[string]any{
			"dossier_code":    created.DossierCode,
			"procedure_code":  created.ProcedureCode,
			"items_generated": len(items),
			"product_type":    created.ProductType,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	})

	writeJSON(w, http.StatusCreated, created)
}

// AttachDocumentRequest payload pour rattacher un document GED
type AttachDocumentRequest struct {
	GEDDocumentID uuid.UUID `json:"ged_document_id"`
	Notes         *string   `json:"notes,omitempty"`
}

// AttachDocument rattache un document validé de la GED à un emplacement CTD de la checklist
func (h *DossierHandler) AttachDocument(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	dossierIDStr := chi.URLParam(r, "id")
	dossierID, err := uuid.Parse(dossierIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant dossier invalide")
		return
	}

	itemIDStr := chi.URLParam(r, "itemId")
	itemID, err := uuid.Parse(itemIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant item checklist invalide")
		return
	}

	var req AttachDocumentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}
	if req.GEDDocumentID == uuid.Nil {
		writeJSONError(w, http.StatusBadRequest, "L'identifiant du document GED est obligatoire")
		return
	}

	item, err := h.repo.AttachGEDDocument(r.Context(), user.OrganizationID, dossierID, itemID, req.GEDDocumentID, req.Notes)
	if err != nil {
		log.Printf("[ERROR] AttachGEDDocument: %v", err)
		if errors.Is(err, repository.ErrDossierLocked) {
			writeJSONError(w, http.StatusForbidden, "Le dossier est verrouillé et ne peut plus être modifié")
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Audit Trail
	_, _ = h.auditService.Log(r.Context(), &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         audit.ActionDossierItemAttach,
		EntityType:     "dossier_item",
		EntityID:       item.ID.String(),
		Details: map[string]any{
			"dossier_id":      dossierID.String(),
			"item_code":       item.ItemCode,
			"ged_document_id": req.GEDDocumentID.String(),
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	})

	writeJSON(w, http.StatusOK, item)
}

// DetachDocument détache un document GED d'un item de checklist
func (h *DossierHandler) DetachDocument(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	dossierIDStr := chi.URLParam(r, "id")
	dossierID, err := uuid.Parse(dossierIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant dossier invalide")
		return
	}

	itemIDStr := chi.URLParam(r, "itemId")
	itemID, err := uuid.Parse(itemIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant item checklist invalide")
		return
	}

	item, err := h.repo.DetachGEDDocument(r.Context(), user.OrganizationID, dossierID, itemID)
	if err != nil {
		if errors.Is(err, repository.ErrDossierLocked) {
			writeJSONError(w, http.StatusForbidden, "Le dossier est verrouillé et ne peut plus être modifié")
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Audit Trail
	_, _ = h.auditService.Log(r.Context(), &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         audit.ActionDossierItemDetach,
		EntityType:     "dossier_item",
		EntityID:       item.ID.String(),
		Details: map[string]any{
			"dossier_id": dossierID.String(),
			"item_code":  item.ItemCode,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	})

	writeJSON(w, http.StatusOK, item)
}

// UpdateItemStatusRequest payload pour mettre à jour le statut d'un item
type UpdateItemStatusRequest struct {
	Status domain.ChecklistItemStatus `json:"status"` // "valide_qualite", "approuve_dt", "rejete"
	Notes  *string                    `json:"notes,omitempty"`
}

// UpdateItemStatus met à jour l'état de validation d'un élément de checklist
func (h *DossierHandler) UpdateItemStatus(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	dossierIDStr := chi.URLParam(r, "id")
	dossierID, err := uuid.Parse(dossierIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant dossier invalide")
		return
	}

	itemIDStr := chi.URLParam(r, "itemId")
	itemID, err := uuid.Parse(itemIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant item checklist invalide")
		return
	}

	var req UpdateItemStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	item, err := h.repo.UpdateChecklistItemStatus(r.Context(), user.OrganizationID, dossierID, itemID, req.Status, req.Notes)
	if err != nil {
		if errors.Is(err, repository.ErrDossierLocked) {
			writeJSONError(w, http.StatusForbidden, "Le dossier est verrouillé et ne peut plus être modifié")
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Audit Trail
	_, _ = h.auditService.Log(r.Context(), &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         audit.ActionDossierItemStatus,
		EntityType:     "dossier_item",
		EntityID:       item.ID.String(),
		Details: map[string]any{
			"dossier_id": dossierID.String(),
			"item_code":  item.ItemCode,
			"new_status": item.Status,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	})

	writeJSON(w, http.StatusOK, item)
}

// SignPDTRequest payload pour le visa électronique du Directeur Technique
type SignPDTRequest struct {
	Password string `json:"password"`
	TOTPCode string `json:"totp_code,omitempty"`
}

// SignPDT applique le visa 21 CFR Part 11 du Pharmacien Directeur Technique et verrouille le dossier
func (h *DossierHandler) SignPDT(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	// Vérification de rôle : Exclusivement réservé au Pharmacien Directeur Technique (PDT - 1.A.7)
	if user.Role != string(domain.RoleDirecteurTechnique) {
		writeJSONError(w, http.StatusForbidden, "Le visa légal et le scellement réglementaire du dossier sont réservés exclusivement au Pharmacien Directeur Technique titulaire de la décision ministérielle (1.A.7)")
		return
	}

	dossierIDStr := chi.URLParam(r, "id")
	dossierID, err := uuid.Parse(dossierIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant dossier invalide")
		return
	}

	var req SignPDTRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	if strings.TrimSpace(req.Password) == "" {
		writeJSONError(w, http.StatusBadRequest, "Le mot de passe de re-authentification 21 CFR Part 11 est obligatoire")
		return
	}

	// Re-authentification 21 CFR Part 11 centralisée (mot de passe + TOTP anti-rejeu + anti-bruteforce)
	if !verifyElectronicSignatureCredentials(w, r, h.pool, h.auditService, user, req.Password, req.TOTPCode, "dossier", dossierID.String()) {
		return
	}

	// Génération de l'empreinte cryptographique inaltérable SHA-256 liée au contenu exact des pièces GED (21 CFR Part 11 §11.70 / GXP-02)
	signedAt := time.Now().UTC()
	var dossierItems []domain.ChecklistItem
	if curDossier, dErr := h.repo.GetDossierByID(r.Context(), user.OrganizationID, dossierID); dErr == nil && curDossier != nil {
		dossierItems = curDossier.Items
	}
	seal := domain.GeneratePDTSignatureSealWithItems(dossierID, user.UserID, user.Role, signedAt, dossierItems)

	signedDossier, err := h.repo.SignDossierPDT(r.Context(), user.OrganizationID, dossierID, user.UserID, user.Role, seal)
	if err != nil {
		log.Printf("[ERROR] SignDossierPDT: %v", err)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Audit Trail ALCOA+
	_, _ = h.auditService.Log(r.Context(), &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         audit.ActionDossierPDTSign,
		EntityType:     "dossier",
		EntityID:       dossierID.String(),
		Details: map[string]any{
			"dossier_code":    signedDossier.DossierCode,
			"signature_seal":  seal,
			"signed_at":       signedAt.Format(time.RFC3339),
			"pdt_signer_role": user.Role,
			"intent":          "Visa légal de conformité préalable au dépôt ANPP (21 CFR Part 11)",
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	})

	writeJSON(w, http.StatusOK, signedDossier)
}

// UpdateDossierStatusRequest payload pour la transition de statut
type UpdateDossierStatusRequest struct {
	Status                domain.DossierStatus `json:"status"` // "depose_anpp", "approuve_anpp", "rejete_anpp"
	SubmissionNotes       *string              `json:"submission_notes,omitempty"`
	DepositReceiptRef     *string              `json:"deposit_receipt_ref,omitempty"`
	DepositReceiptDate    *string              `json:"deposit_receipt_date,omitempty"` // YYYY-MM-DD
	ANPPOfficialReference *string              `json:"anpp_official_reference,omitempty"`
	ANPPDecisionDate      *string              `json:"anpp_decision_date,omitempty"`
	ANPPValidityEndDate   *string              `json:"anpp_validity_end_date,omitempty"`
}

// UpdateDossierStatus gère les étapes ultérieures du cycle de vie ANPP (dépôt physique/numérique, avis, approbation)
func (h *DossierHandler) UpdateDossierStatus(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	dossierIDStr := chi.URLParam(r, "id")
	dossierID, err := uuid.Parse(dossierIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant dossier invalide")
		return
	}

	var req UpdateDossierStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	var receiptDate *time.Time
	if req.DepositReceiptDate != nil && strings.TrimSpace(*req.DepositReceiptDate) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*req.DepositReceiptDate))
		if err == nil {
			receiptDate = &t
		}
	}

	var decisionDate *time.Time
	if req.ANPPDecisionDate != nil && strings.TrimSpace(*req.ANPPDecisionDate) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*req.ANPPDecisionDate))
		if err == nil {
			decisionDate = &t
		}
	}

	var validityDate *time.Time
	if req.ANPPValidityEndDate != nil && strings.TrimSpace(*req.ANPPValidityEndDate) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*req.ANPPValidityEndDate))
		if err == nil {
			validityDate = &t
		}
	}

	updated, err := h.repo.UpdateDossierStatus(
		r.Context(), user.OrganizationID, dossierID,
		req.Status, req.SubmissionNotes,
		req.DepositReceiptRef, receiptDate,
		req.ANPPOfficialReference, decisionDate, validityDate,
	)
	if err != nil {
		log.Printf("[ERROR] UpdateDossierStatus: %v", err)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Audit Trail
	_, _ = h.auditService.Log(r.Context(), &audit.Entry{
		OrganizationID: user.OrganizationID,
		UserID:         &user.UserID,
		UserEmail:      user.Email,
		UserRole:       user.Role,
		Action:         audit.ActionDossierStatus,
		EntityType:     "dossier",
		EntityID:       dossierID.String(),
		Details: map[string]any{
			"new_status":  req.Status,
			"receipt_ref": req.DepositReceiptRef,
		},
		IPAddress: getClientIP(r),
		UserAgent: r.UserAgent(),
	})

	writeJSON(w, http.StatusOK, updated)
}

// ListMembers retourne les collaborateurs et consultants affectés au dossier
func (h *DossierHandler) ListMembers(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	dossierIDStr := chi.URLParam(r, "id")
	dossierID, err := uuid.Parse(dossierIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dossier invalide")
		return
	}

	members, err := h.repo.ListDossierMembers(r.Context(), user.OrganizationID, dossierID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Dossier introuvable")
			return
		}
		log.Printf("[ERROR] ListMembers %s: %v", dossierID, err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de charger l'équipe du dossier")
		return
	}

	if members == nil {
		members = []domain.DossierAssignment{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"members": members,
		"count":   len(members),
	})
}

// AssignMemberRequest payload pour affecter un collaborateur au dossier
type AssignMemberRequest struct {
	UserID                  uuid.UUID `json:"user_id"`
	RoleInDossier           string    `json:"role_in_dossier"`
	CanViewFinancials       bool      `json:"can_view_financials"`
	CanViewIndustrialSecret bool      `json:"can_view_industrial_secret"`
	ExpiresAt               *string   `json:"expires_at,omitempty"` // format ISO YYYY-MM-DD
	Notes                   *string   `json:"notes,omitempty"`
}

// AssignMember affecte un collaborateur au dossier avec ses prérogatives de secret
func (h *DossierHandler) AssignMember(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	// Seuls le Pharmacien Directeur Technique, le Responsable Affaires Réglementaires ou l'Admin Labo peuvent gérer les habilitations
	if user.Role != string(domain.RoleDirecteurTechnique) &&
		user.Role != string(domain.RoleResponsableAffairesReg) &&
		user.Role != string(domain.RoleAdminLaboratoire) {
		writeJSONError(w, http.StatusForbidden, "Seuls le Pharmacien Directeur Technique et le Responsable Réglementaire peuvent affecter des collaborateurs (Section 7.2.2)")
		return
	}

	dossierIDStr := chi.URLParam(r, "id")
	dossierID, err := uuid.Parse(dossierIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dossier invalide")
		return
	}

	var req AssignMemberRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	if req.UserID == uuid.Nil {
		writeJSONError(w, http.StatusBadRequest, "L'identifiant de l'utilisateur est obligatoire")
		return
	}

	roleInDossier := strings.TrimSpace(req.RoleInDossier)
	if roleInDossier == "" {
		roleInDossier = "contributeur"
	}

	var expTime *time.Time
	if req.ExpiresAt != nil && *req.ExpiresAt != "" {
		t, err := time.Parse("2006-01-02", *req.ExpiresAt)
		if err == nil {
			expTime = &t
		}
	}

	assignment := &domain.DossierAssignment{
		DossierID:               dossierID,
		UserID:                  req.UserID,
		RoleInDossier:           roleInDossier,
		CanViewFinancials:       req.CanViewFinancials,
		CanViewIndustrialSecret: req.CanViewIndustrialSecret,
		ExpiresAt:               expTime,
		Notes:                   req.Notes,
	}

	if err := h.repo.AssignDossierMember(r.Context(), user.OrganizationID, assignment); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Dossier introuvable")
			return
		}
		log.Printf("[ERROR] AssignDossierMember: %v", err)
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Audit trail
	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "DOSSIER_MEMBER_ASSIGNED",
			EntityType:     "dossier",
			EntityID:       dossierID.String(),
			Details: map[string]any{
				"target_user_id":             req.UserID,
				"role_in_dossier":            roleInDossier,
				"can_view_financials":        req.CanViewFinancials,
				"can_view_industrial_secret": req.CanViewIndustrialSecret,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "Collaborateur affecté au dossier avec succès (Habilitation Secret enregistrée)",
	})
}

// RemoveMember révoque l'affectation d'un collaborateur
func (h *DossierHandler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	if user.Role != string(domain.RoleDirecteurTechnique) &&
		user.Role != string(domain.RoleResponsableAffairesReg) &&
		user.Role != string(domain.RoleAdminLaboratoire) {
		writeJSONError(w, http.StatusForbidden, "Permissions insuffisantes")
		return
	}

	dossierIDStr := chi.URLParam(r, "id")
	dossierID, err := uuid.Parse(dossierIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dossier invalide")
		return
	}

	targetUserIDStr := chi.URLParam(r, "userId")
	targetUserID, err := uuid.Parse(targetUserIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant utilisateur invalide")
		return
	}

	if err := h.repo.RemoveDossierMember(r.Context(), user.OrganizationID, dossierID, targetUserID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Dossier introuvable")
			return
		}
		log.Printf("[ERROR] RemoveDossierMember: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "Impossible de révoquer l'affectation")
		return
	}

	// Audit trail
	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "DOSSIER_MEMBER_REMOVED",
			EntityType:     "dossier",
			EntityID:       dossierID.String(),
			Details: map[string]any{
				"revoked_user_id": targetUserID,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"message": "Affectation révoquée avec succès",
	})
}

// DownloadOfficialDEPPForm génère et télécharge le formulaire officiel .docx ANPP (DEPP02-A/B/C/D/E/F-V02) pré-rempli.
func (h *DossierHandler) DownloadOfficialDEPPForm(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	dossierID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dossier invalide")
		return
	}

	dossier, err := h.repo.GetDossierByID(r.Context(), user.OrganizationID, dossierID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "Dossier introuvable")
		return
	}

	var org domain.Organization
	_ = h.pool.QueryRow(r.Context(), `
		SELECT id, slug, legal_name, COALESCE(miph_license_number, ''), COALESCE(technical_director_name, ''),
		       COALESCE(address, ''), COALESCE(phone, ''), COALESCE(email, '')
		FROM organizations WHERE id = $1
	`, user.OrganizationID).Scan(&org.ID, &org.Slug, &org.LegalName, &org.MIPHLicenseNumber, &org.TechnicalDirectorName, &org.Address, &org.Phone, &org.Email)

	formType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	if formType == "" {
		switch strings.ToUpper(string(dossier.ProcedureCode)) {
		case "RI", "RF":
			formType = "renouvellement"
		case "MI", "MF":
			formType = "modification"
		default:
			formType = "enregistrement"
		}
	}

	var docBytes []byte
	if formType == "structure-prix" {
		var spDraft domain.StructurePrixDraft
		if loadANPPDraft(r.Context(), h.pool, user.OrganizationID, "structure_prix", dossier.ID, &spDraft) {
			docBytes, err = reporting.GenerateDEPPStructurePrixWithDraftDOCX(&org, &spDraft)
		} else {
			docBytes, err = reporting.GenerateDEPPFormDOCX(formType, dossier, &org)
		}
	} else {
		docBytes, err = reporting.GenerateDEPPFormDOCX(formType, dossier, &org)
	}
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Erreur génération formulaire officiel DEPP: "+err.Error())
		return
	}

	prefix := "ANPP-DEPP02-" + strings.ToUpper(formType)
	if formType == "pre-soumission" || formType == "structure-prix" || formType == "recepisse-pp" {
		prefix = "ANPP-DEPP-" + strings.ToUpper(formType)
	}
	filename := fmt.Sprintf("%s-%s.docx", prefix, dossier.DossierCode)

	if formType != "structure-prix" {
		if gedDocID, gedDocCode := archiveGeneratedDocInGED(r, user, h.gedRepo, h.storageProvider, h.auditService, gedArchiveSpec{
			CodePrefix:      "DEPP",
			TitleFR:         fmt.Sprintf("Formulaire Officiel ANPP (%s) — %s", strings.ToUpper(formType), dossier.DossierCode),
			TaxonomyPath:    "01_Affaires_Reglementaires/01_06_Correspondances_ANPP",
			DocumentType:    "FORMULAIRE_ANPP",
			Department:      "affaires_reglementaires",
			Tags:            []string{"ANPP", "DEPP", formType, dossier.DossierCode},
			RevisionSummary: "Formulaire officiel DEPP généré — En attente de signature PDT / dépôt ANPP",
			MimeType:        "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
			Filename:        filename,
			SourceTag:       "depp_form_auto_archive",
		}, docBytes); gedDocID != "" {
			w.Header().Set("X-GED-Document-Id", gedDocID)
			w.Header().Set("X-GED-Document-Code", gedDocCode)
		}
	}

	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	_, _ = w.Write(docBytes)
}

// UpdateDossierReliance active ou met à jour le parcours Confiance Réglementaire (Reliance) sur un dossier CTD.
func (h *DossierHandler) UpdateDossierReliance(w http.ResponseWriter, r *http.Request) {
	user := GetSessionUser(r.Context())
	if user == nil {
		writeJSONError(w, http.StatusUnauthorized, "Authentification requise")
		return
	}

	dossierID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "Identifiant de dossier invalide")
		return
	}

	var req struct {
		IsReliance        bool   `json:"is_reliance"`
		RelianceAuthority string `json:"reliance_authority"`
		RelianceType      string `json:"reliance_type"`
		RelianceReference string `json:"reliance_reference"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Corps JSON invalide")
		return
	}

	if err := h.repo.UpdateDossierReliance(
		r.Context(), user.OrganizationID, dossierID,
		req.IsReliance,
		strings.TrimSpace(req.RelianceAuthority),
		strings.TrimSpace(req.RelianceType),
		strings.TrimSpace(req.RelianceReference),
	); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "Dossier introuvable")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Erreur mise à jour parcours Reliance")
		return
	}

	if h.auditService != nil {
		_, _ = h.auditService.Log(r.Context(), &audit.Entry{
			OrganizationID: user.OrganizationID,
			UserID:         &user.UserID,
			UserEmail:      user.Email,
			UserRole:       user.Role,
			Action:         "DOSSIER_RELIANCE_UPDATED",
			EntityType:     "dossier",
			EntityID:       dossierID.String(),
			Details: map[string]any{
				"is_reliance":        req.IsReliance,
				"reliance_authority": req.RelianceAuthority,
				"reliance_type":      req.RelianceType,
				"reliance_reference": req.RelianceReference,
			},
			IPAddress: getClientIP(r),
			UserAgent: r.UserAgent(),
		})
	}

	updated, err := h.repo.GetDossierByID(r.Context(), user.OrganizationID, dossierID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
