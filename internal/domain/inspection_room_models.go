package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// InspectionRoomSession représente une session temporaire de Salle d'Inspection Virtuelle ANPP (Jalon 2.14)
type InspectionRoomSession struct {
	ID                        uuid.UUID   `json:"id"`
	OrganizationID            uuid.UUID   `json:"organization_id"`
	SessionCode               string      `json:"session_code"`
	Title                     string      `json:"title"`
	AuthorityName             string      `json:"authority_name"`
	InspectorUserID           uuid.UUID   `json:"inspector_user_id"`
	InspectorName             string      `json:"inspector_name"`
	InspectorEmail            string      `json:"inspector_email,omitempty"`
	AllowedDossierIDs         []uuid.UUID `json:"allowed_dossier_ids"`
	AllowedLotReleaseIDs      []uuid.UUID `json:"allowed_lot_release_ids"`
	IncludeCorporateAgrements bool        `json:"include_corporate_agrements"`
	IncludeSOPs               bool        `json:"include_sops"`
	IncludeASMFRestricted     bool        `json:"include_asmf_restricted"`
	IncludeEQMS               bool        `json:"include_eqms"`
	MaskFinancials            bool        `json:"mask_financials"`
	DurationHours             int         `json:"duration_hours"`
	StartsAt                  time.Time   `json:"starts_at"`
	ExpiresAt                 time.Time   `json:"expires_at"`
	Status                    string      `json:"status"` // active | revoked | expired
	CreatedBy                 *uuid.UUID  `json:"created_by,omitempty"`
	RevokedBy                 *uuid.UUID  `json:"revoked_by,omitempty"`
	RevokedAt                 *time.Time  `json:"revoked_at,omitempty"`
	Notes                     string      `json:"notes"`
	LastPackSHA256            string      `json:"last_pack_sha256,omitempty"`
	LastPackExportedAt        *time.Time  `json:"last_pack_exported_at,omitempty"`
	IsActiveNow               bool        `json:"is_active_now"`
	RemainingMinutes          int         `json:"remaining_minutes"`
	CreatedAt                 time.Time   `json:"created_at"`
	UpdatedAt                 time.Time   `json:"updated_at"`
}

// InspectionInspectorOption représente un compte auditeur_inspecteur sélectionnable dans l'organisation
type InspectionInspectorOption struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	IsActive  bool      `json:"is_active"`
}

// InspectionRoomChecklistItem représente une pièce CTD/DM exposée en lecture seule à l'inspecteur (avec masquage commercial)
type InspectionRoomChecklistItem struct {
	ID                    uuid.UUID  `json:"id"`
	ModuleNumber          int        `json:"module_number"`
	ItemCode              string     `json:"item_code"`
	TitleFR               string     `json:"title_fr"`
	Status                string     `json:"status"`
	WorkflowStatus        string     `json:"workflow_status"`
	ApproverSignedAt      *time.Time `json:"approver_signed_at,omitempty"`
	ApproverSignatureSeal string     `json:"approver_signature_seal,omitempty"`
	GEDDocumentCode       string     `json:"ged_document_code,omitempty"`
	GEDVersion            string     `json:"ged_version,omitempty"`
	IsFinancialMasked     bool       `json:"is_financial_masked"`
}

// InspectionRoomDossierView représente un dossier CTD/DM circonscrit dans la Salle d'Inspection
type InspectionRoomDossierView struct {
	ID                  uuid.UUID                     `json:"id"`
	DossierCode         string                        `json:"dossier_code"`
	ProductType         string                        `json:"product_type"`
	ProcedureCode       string                        `json:"procedure_code"`
	ProductName         string                        `json:"product_name"`
	Status              string                        `json:"status"`
	ANPPOfficialRef     string                        `json:"anpp_official_reference,omitempty"`
	CompletenessPercent int                           `json:"completeness_percent"`
	PDTSignedAt         *time.Time                    `json:"pdt_signed_at,omitempty"`
	PDTSignatureSeal    string                        `json:"pdt_signature_seal,omitempty"`
	Items               []InspectionRoomChecklistItem `json:"items"`
}

// InspectionRoomLotView représente un lot DCE circonscrit dans la Salle d'Inspection
type InspectionRoomLotView struct {
	ID                  uuid.UUID  `json:"id"`
	ProductKind         string     `json:"product_kind"`
	CommercialName      string     `json:"commercial_name"`
	LotNumber           string     `json:"lot_number"`
	HomologationOrDERef string     `json:"homologation_or_de_ref"`
	ProductionSite      string     `json:"production_site"`
	QCSite              string     `json:"qc_site"`
	Status              string     `json:"status"`
	SignedAt            *time.Time `json:"signed_at,omitempty"`
}

// InspectionRoomCorporateView représente un agrément MIPH exposé en lecture seule
type InspectionRoomCorporateView struct {
	ID                uuid.UUID `json:"id"`
	ApplicationNumber string    `json:"application_number"`
	Category          string    `json:"category"`
	Nature            string    `json:"nature"`
	Title             string    `json:"title"`
	Status            string    `json:"status"`
	DecisionRef       string    `json:"decision_ref,omitempty"`
	PDTSignatureSeal  string    `json:"pdt_signature_seal,omitempty"`
}

// InspectionRoomSOPView représente une SOP en vigueur exposée dans la Salle d'Inspection
type InspectionRoomSOPView struct {
	ID             uuid.UUID `json:"id"`
	DocumentCode   string    `json:"document_code"`
	TitleFR        string    `json:"title_fr"`
	CurrentVersion string    `json:"current_version"`
	TaxonomyPath   string    `json:"taxonomy_path"`
	Status         string    `json:"status"`
}

// InspectionRoomAuditEntry représente une entrée circonscrite de l'Audit Trail SHA-256
type InspectionRoomAuditEntry struct {
	ID         uuid.UUID `json:"id"`
	Action     string    `json:"action"`
	EntityType string    `json:"entity_type"`
	EntityID   string    `json:"entity_id"`
	UserEmail  string    `json:"user_email"`
	UserRole   string    `json:"user_role"`
	SHA256Hash string    `json:"sha256_hash"`
	CreatedAt  time.Time `json:"created_at"`
}

// InspectionRoomEQMSView regroupe le dossier Qualité Sanad eQMS circonscrit pour l'inspecteur (avec anonymisation Loi 25-11)
type InspectionRoomEQMSView struct {
	Deviations             []EQMSDeviation     `json:"deviations"`
	CAPAs                  []EQMSCAPA          `json:"capas"`
	ChangeControls         []EQMSChangeControl `json:"change_controls"`
	Audits                 []EQMSAudit         `json:"audits"`
	Complaints             []EQMSComplaint     `json:"complaints"`
	TrainingTotal          int                 `json:"training_total"`
	TrainingCompleted      int                 `json:"training_completed"`
	TrainingComplianceRate float64             `json:"training_compliance_rate"`
	PatientDataAnonymized  bool                `json:"patient_data_anonymized"`
}

// InspectionRoomWorkspace regroupe la vue complète, cloisonnée et lecture seule de la Salle d'Inspection Virtuelle
type InspectionRoomWorkspace struct {
	Session       InspectionRoomSession         `json:"session"`
	Organization  string                        `json:"organization_name"`
	GeneratedAt   time.Time                     `json:"generated_at_utc"`
	Dossiers      []InspectionRoomDossierView   `json:"dossiers"`
	Lots          []InspectionRoomLotView       `json:"lots"`
	AgrementsMIPH []InspectionRoomCorporateView `json:"agrements_miph"`
	SOPs          []InspectionRoomSOPView       `json:"sops"`
	ASMFDeposits  []ASMFRestrictedDeposit       `json:"asmf_deposits"`
	EQMS          *InspectionRoomEQMSView       `json:"eqms,omitempty"`
	AuditTrail    []InspectionRoomAuditEntry    `json:"audit_trail"`
}

// IsFinancialSecretItem indique si une rubrique CTD/DM porte des données commerciales/financières à masquer (PCSU, FOB, redevances)
func IsFinancialSecretItem(itemCode, securityClassification string) bool {
	if strings.EqualFold(strings.TrimSpace(securityClassification), string(ClassificationSecretCommercial)) {
		return true
	}
	c := strings.ToUpper(strings.TrimSpace(itemCode))
	return c == "1.A.4" || c == "1.H.4" || c == "1.H.5" || strings.Contains(c, "PRIX") || strings.Contains(c, "PCSU") || strings.Contains(c, "FOB")
}
