package domain

import (
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ExternalAccessScope définit le périmètre d'intervention d'un tiers externe affecté à un dossier
type ExternalAccessScope string

const (
	ExternalScopeConsultantCRO ExternalAccessScope = "consultant_cro"
	ExternalScopeAPIHolderASMF ExternalAccessScope = "api_holder_asmf"
)

// ExternalAccessAssignment représente l'affectation nominative et temporaire d'un consultant ou fournisseur API à un dossier
type ExternalAccessAssignment struct {
	ID             uuid.UUID           `json:"id"`
	DossierID      uuid.UUID           `json:"dossier_id"`
	DossierCode    string              `json:"dossier_code,omitempty"`
	UserID         uuid.UUID           `json:"user_id"`
	UserEmail      string              `json:"user_email"`
	UserFirstName  string              `json:"user_first_name"`
	UserLastName   string              `json:"user_last_name"`
	UserRole       string              `json:"user_role"`
	AccessScope    ExternalAccessScope `json:"access_scope"`
	AllowedModules []string            `json:"allowed_modules"`
	AssignedAt     time.Time           `json:"assigned_at"`
	ExpiresAt      *time.Time          `json:"expires_at,omitempty"`
	RevokedAt      *time.Time          `json:"revoked_at,omitempty"`
	RevokedBy      *uuid.UUID          `json:"revoked_by,omitempty"`
	CreatedBy      *uuid.UUID          `json:"created_by,omitempty"`
	Notes          string              `json:"notes"`
	IsActiveNow    bool                `json:"is_active_now"`
	CreatedAt      time.Time           `json:"created_at"`
}

// ExternalUserOption représente un compte externe (consultant ou fournisseur API) sélectionnable dans l'organisation
type ExternalUserOption struct {
	ID                uuid.UUID  `json:"id"`
	Email             string     `json:"email"`
	FirstName         string     `json:"first_name"`
	LastName          string     `json:"last_name"`
	Role              string     `json:"role"`
	IsActive          bool       `json:"is_active"`
	ContractExpiresAt *time.Time `json:"contract_expires_at,omitempty"`
}

// ASMFDepositStatus définit le statut d'un dépôt Boîte Noire Partie Fermée ASMF / DMF 3.2.S
type ASMFDepositStatus string

const (
	ASMFStatusDeposeScelle ASMFDepositStatus = "depose_scelle"
	ASMFStatusVerifieANPP  ASMFDepositStatus = "verifie_anpp"
	ASMFStatusRemplace     ASMFDepositStatus = "remplace"
)

// ASMFRestrictedDeposit représente un dépôt chiffré Partie Fermée (Restricted Part 3.2.S) en mode Boîte Noire
type ASMFRestrictedDeposit struct {
	ID               uuid.UUID         `json:"id"`
	OrganizationID   uuid.UUID         `json:"organization_id"`
	DossierID        uuid.UUID         `json:"dossier_id"`
	DossierCode      string            `json:"dossier_code,omitempty"`
	ChecklistItemID  *uuid.UUID        `json:"checklist_item_id,omitempty"`
	DepositedBy      uuid.UUID         `json:"deposited_by"`
	DepositorName    string            `json:"depositor_name,omitempty"`
	DepositorEmail   string            `json:"depositor_email,omitempty"`
	SupplierName     string            `json:"supplier_name"`
	SubstanceName    string            `json:"substance_name"`
	ASMFReference    string            `json:"asmf_reference"`
	SectionCode      string            `json:"section_code"`
	VersionLabel     string            `json:"version_label"`
	OriginalFilename string            `json:"original_filename"`
	MimeType         string            `json:"mime_type"`
	FileSizeBytes    int64             `json:"file_size_bytes"`
	FileSHA256       string            `json:"file_sha256"`
	StoragePath      string            `json:"-"` // Jamais exposé au client
	EncryptionStatus string            `json:"encryption_status"`
	SealHash         string            `json:"seal_hash"`
	Status           ASMFDepositStatus `json:"status"`
	Notes            string            `json:"notes"`
	CanDownloadRaw   bool              `json:"can_download_raw"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

// QTAPartnerType définit la typologie du partenaire signataire d'un Accord Technique Qualité (QTA)
type QTAPartnerType string

const (
	QTAPartnerAPISupplier QTAPartnerType = "api_supplier"
	QTAPartnerCMO         QTAPartnerType = "cmo"
	QTAPartnerCRO         QTAPartnerType = "cro"
	QTAPartnerLabQC       QTAPartnerType = "lab_qc"
)

// QTAAlertLevel indique le niveau d'alerte d'échéance d'un QTA (J-90, J-30, Expiré)
type QTAAlertLevel string

const (
	QTAAlertOK          QTAAlertLevel = "ok"
	QTAAlertWarning90D  QTAAlertLevel = "warning_90d"
	QTAAlertCritical30D QTAAlertLevel = "critical_30d"
	QTAAlertExpired     QTAAlertLevel = "expired"
)

// QualityTechnicalAgreement représente un Accord Technique Qualité (QTA) avec un fournisseur ou sous-traitant
type QualityTechnicalAgreement struct {
	ID               uuid.UUID      `json:"id"`
	OrganizationID   uuid.UUID      `json:"organization_id"`
	QTAReference     string         `json:"qta_reference"`
	PartnerName      string         `json:"partner_name"`
	PartnerType      QTAPartnerType `json:"partner_type"`
	PartnerCountry   string         `json:"partner_country"`
	SubstanceOrScope string         `json:"substance_or_scope"`
	LinkedDossierID  *uuid.UUID     `json:"linked_dossier_id,omitempty"`
	LinkedDossierRef string         `json:"linked_dossier_ref,omitempty"`
	LinkedUserID     *uuid.UUID     `json:"linked_user_id,omitempty"`
	SignedAt         *string        `json:"signed_at,omitempty"`
	ExpiresAt        string         `json:"expires_at"`
	Status           string         `json:"status"`
	GEDDocumentID    *uuid.UUID     `json:"ged_document_id,omitempty"`
	OwnerName        string         `json:"owner_name"`
	Notes            string         `json:"notes"`
	DaysRemaining    int            `json:"days_remaining"`
	AlertLevel       QTAAlertLevel  `json:"alert_level"`
	CreatedBy        *uuid.UUID     `json:"created_by,omitempty"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
}

// QTADashboardSummary résume les indicateurs KPI des Accords Techniques Qualité (QTA)
type QTADashboardSummary struct {
	Total      int `json:"total"`
	Active     int `json:"active"`
	AlertJ90   int `json:"alert_j90"`
	AlertJ30   int `json:"alert_j30"`
	Expired    int `json:"expired"`
	Suspended  int `json:"suspended"`
	Terminated int `json:"terminated"`
}

// ComputeQTAAlert calcule le nombre de jours restants et le niveau d'alerte réglementaire d'un QTA
func ComputeQTAAlert(expiresAt time.Time, status string, now time.Time) (int, QTAAlertLevel) {
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	expDay := time.Date(expiresAt.UTC().Year(), expiresAt.UTC().Month(), expiresAt.UTC().Day(), 0, 0, 0, 0, time.UTC)
	days := int(math.Floor(expDay.Sub(today).Hours() / 24))

	if status == "resilie" || status == "suspendu" {
		if days < 0 {
			return days, QTAAlertExpired
		}
		return days, QTAAlertOK
	}
	if days < 0 {
		return days, QTAAlertExpired
	}
	if days <= 30 {
		return days, QTAAlertCritical30D
	}
	if days <= 90 {
		return days, QTAAlertWarning90D
	}
	return days, QTAAlertOK
}

// IsValidASMFSectionCode vérifie que le code de section appartient bien à la Partie Substance Active 3.2.S
func IsValidASMFSectionCode(code string) bool {
	c := strings.TrimSpace(strings.ToUpper(code))
	return c == "3.2.S" || strings.HasPrefix(c, "3.2.S.")
}

// IsValidQTAPartnerType valide le type de partenaire QTA
func IsValidQTAPartnerType(pt string) bool {
	switch QTAPartnerType(pt) {
	case QTAPartnerAPISupplier, QTAPartnerCMO, QTAPartnerCRO, QTAPartnerLabQC:
		return true
	default:
		return false
	}
}
