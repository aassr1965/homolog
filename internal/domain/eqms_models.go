package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ComputeEQMSSealHash génère une empreinte cryptographique SHA-256 (21 CFR Part 11 / ALCOA+)
// pour sceller les clôtures de Déviation, CAPA, Change Control ou attestations SOP.
func ComputeEQMSSealHash(entityType, code, payload, actorID string, ts time.Time) string {
	raw := fmt.Sprintf("SANAD-EQMS-21CFR11|%s|%s|%s|%s|%s",
		entityType, code, payload, actorID, ts.UTC().Format(time.RFC3339Nano))
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// EQMSOverview résume les KPIs temps réel du cockpit Sanad eQMS.
type EQMSOverview struct {
	OpenDeviations         int     `json:"open_deviations"`
	CriticalDeviations     int     `json:"critical_deviations"`
	OpenCAPAs              int     `json:"open_capas"`
	CAPAsPendingVOE        int     `json:"capas_pending_voe"`
	OpenChangeControls     int     `json:"open_change_controls"`
	CCLinkedToVariations   int     `json:"cc_linked_to_variations"`
	PlannedOrActiveAudits  int     `json:"planned_or_active_audits"`
	OpenAuditFindings      int     `json:"open_audit_findings"`
	OpenComplaints         int     `json:"open_complaints"`
	PendingTrainings       int     `json:"pending_trainings"`
	TrainingComplianceRate float64 `json:"training_compliance_rate"`
}

// EQMSDeviation représente une déviation ou non-conformité BPF (Décret 22-247).
type EQMSDeviation struct {
	ID                  uuid.UUID       `json:"id"`
	OrganizationID      uuid.UUID       `json:"organization_id"`
	DeviationCode       string          `json:"deviation_code"`
	Title               string          `json:"title"`
	Category            string          `json:"category"`
	Severity            string          `json:"severity"`
	Status              string          `json:"status"`
	MedicineID          *uuid.UUID      `json:"medicine_id,omitempty"`
	MedicineName        string          `json:"medicine_name,omitempty"`
	MedicalDeviceID     *uuid.UUID      `json:"medical_device_id,omitempty"`
	MedicalDeviceName   string          `json:"medical_device_name,omitempty"`
	ManufacturingSiteID *uuid.UUID      `json:"manufacturing_site_id,omitempty"`
	BatchNumber         string          `json:"batch_number"`
	Description         string          `json:"description"`
	ContainmentAction   string          `json:"containment_action"`
	QuarantineApplied   bool            `json:"quarantine_applied"`
	RootCauseMethod     string          `json:"root_cause_method"`
	RootCauseData       json.RawMessage `json:"root_cause_data"`
	ImpactAssessment    string          `json:"impact_assessment"`
	GEDDocumentID       *uuid.UUID      `json:"ged_document_id,omitempty"`
	GEDDocumentCode     string          `json:"ged_document_code,omitempty"`
	GEDDocumentTitle    string          `json:"ged_document_title,omitempty"`
	ReportedBy          *uuid.UUID      `json:"reported_by,omitempty"`
	AssignedTo          *uuid.UUID      `json:"assigned_to,omitempty"`
	ClosedBy            *uuid.UUID      `json:"closed_by,omitempty"`
	ClosedAt            *time.Time      `json:"closed_at,omitempty"`
	SealHash            string          `json:"seal_hash"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
}

// EQMSCAPA représente une action corrective/préventive avec étape bloquante VOE.
type EQMSCAPA struct {
	ID               uuid.UUID        `json:"id"`
	OrganizationID   uuid.UUID        `json:"organization_id"`
	CAPACode         string           `json:"capa_code"`
	Title            string           `json:"title"`
	CAPAType         string           `json:"capa_type"`
	SourceType       string           `json:"source_type"`
	SourceID         *uuid.UUID       `json:"source_id,omitempty"`
	Status           string           `json:"status"`
	Description      string           `json:"description"`
	RootCauseSummary string           `json:"root_cause_summary"`
	TargetDueDate    *time.Time       `json:"target_due_date,omitempty"`
	VOEPlan          string           `json:"voe_plan"`
	VOEPeriodDays    int              `json:"voe_period_days"`
	VOEVerified      bool             `json:"voe_verified"`
	VOEResult        string           `json:"voe_result"`
	VOEEvidence      string           `json:"voe_evidence"`
	VOEVerifiedBy    *uuid.UUID       `json:"voe_verified_by,omitempty"`
	VOEVerifiedAt    *time.Time       `json:"voe_verified_at,omitempty"`
	OwnerID          *uuid.UUID       `json:"owner_id,omitempty"`
	CreatedBy        *uuid.UUID       `json:"created_by,omitempty"`
	ClosedBy         *uuid.UUID       `json:"closed_by,omitempty"`
	ClosedAt         *time.Time       `json:"closed_at,omitempty"`
	SealHash         string           `json:"seal_hash"`
	Actions          []EQMSCAPAAction `json:"actions,omitempty"`
	CreatedAt        time.Time        `json:"created_at"`
	UpdatedAt        time.Time        `json:"updated_at"`
}

// EQMSCAPAAction représente une sous-action d'un plan CAPA assignée à un département.
type EQMSCAPAAction struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	CAPAID         uuid.UUID  `json:"capa_id"`
	ActionTitle    string     `json:"action_title"`
	Department     string     `json:"department"`
	AssigneeName   string     `json:"assignee_name"`
	DueDate        *time.Time `json:"due_date,omitempty"`
	Status         string     `json:"status"`
	EvidenceNote   string     `json:"evidence_note"`
	CompletedBy    *uuid.UUID `json:"completed_by,omitempty"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// EQMSChangeControl représente une maîtrise des changements BPF connectée à Sanad Variations.
type EQMSChangeControl struct {
	ID                      uuid.UUID       `json:"id"`
	OrganizationID          uuid.UUID       `json:"organization_id"`
	CCCode                  string          `json:"cc_code"`
	Title                   string          `json:"title"`
	ChangeDomain            string          `json:"change_domain"`
	Priority                string          `json:"priority"`
	Status                  string          `json:"status"`
	Description             string          `json:"description"`
	CurrentState            string          `json:"current_state"`
	ProposedState           string          `json:"proposed_state"`
	Justification           string          `json:"justification"`
	ICHQ9RiskScore          string          `json:"ich_q9_risk_score"`
	ICHQ9Assessment         string          `json:"ich_q9_assessment"`
	Reviews                 json.RawMessage `json:"reviews"`
	RegulatoryImpact        bool            `json:"regulatory_impact"`
	RegulatoryPathway       string          `json:"regulatory_pathway"`
	TargetMedicineID        *uuid.UUID      `json:"target_medicine_id,omitempty"`
	TargetMedicineName      string          `json:"target_medicine_name,omitempty"`
	TargetDMID              *uuid.UUID      `json:"target_dm_id,omitempty"`
	TargetDMName            string          `json:"target_dm_name,omitempty"`
	VariationRubriqueCode   string          `json:"variation_rubrique_code"`
	VariationClassification string          `json:"variation_classification"`
	LinkedVariationID       *uuid.UUID      `json:"linked_variation_id,omitempty"`
	BlockClosureUntilANPP   bool            `json:"block_closure_until_anpp"`
	ANPPApproved            bool            `json:"anpp_approved"`
	ANPPApprovalRef         string          `json:"anpp_approval_ref"`
	CreatedBy               *uuid.UUID      `json:"created_by,omitempty"`
	ApprovedBy              *uuid.UUID      `json:"approved_by,omitempty"`
	ApprovedAt              *time.Time      `json:"approved_at,omitempty"`
	ClosedBy                *uuid.UUID      `json:"closed_by,omitempty"`
	ClosedAt                *time.Time      `json:"closed_at,omitempty"`
	SealHash                string          `json:"seal_hash"`
	CreatedAt               time.Time       `json:"created_at"`
	UpdatedAt               time.Time       `json:"updated_at"`
}

// EQMSAudit représente un audit interne BPF/BPDG ou un audit fournisseur/sous-traitant.
type EQMSAudit struct {
	ID                  uuid.UUID          `json:"id"`
	OrganizationID      uuid.UUID          `json:"organization_id"`
	AuditCode           string             `json:"audit_code"`
	Title               string             `json:"title"`
	AuditType           string             `json:"audit_type"`
	ManufacturingSiteID *uuid.UUID         `json:"manufacturing_site_id,omitempty"`
	SiteName            string             `json:"site_name,omitempty"`
	ScopeDescription    string             `json:"scope_description"`
	PlannedDate         *time.Time         `json:"planned_date,omitempty"`
	ConductedDate       *time.Time         `json:"conducted_date,omitempty"`
	LeadAuditor         string             `json:"lead_auditor"`
	Status              string             `json:"status"`
	OverallConclusion   string             `json:"overall_conclusion"`
	GEDReportDocID      *uuid.UUID         `json:"ged_report_doc_id,omitempty"`
	GEDReportDocCode    string             `json:"ged_report_doc_code,omitempty"`
	GEDReportDocTitle   string             `json:"ged_report_doc_title,omitempty"`
	Findings            []EQMSAuditFinding `json:"findings,omitempty"`
	CreatedBy           *uuid.UUID         `json:"created_by,omitempty"`
	CreatedAt           time.Time          `json:"created_at"`
	UpdatedAt           time.Time          `json:"updated_at"`
}

// EQMSAuditFinding représente un constat d'audit pouvant déclencher une CAPA.
type EQMSAuditFinding struct {
	ID              uuid.UUID  `json:"id"`
	OrganizationID  uuid.UUID  `json:"organization_id"`
	AuditID         uuid.UUID  `json:"audit_id"`
	FindingCode     string     `json:"finding_code"`
	Severity        string     `json:"severity"`
	ReferenceClause string     `json:"reference_clause"`
	Description     string     `json:"description"`
	Status          string     `json:"status"`
	LinkedCAPAID    *uuid.UUID `json:"linked_capa_id,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

// EQMSComplaint représente une réclamation qualité BPF.
type EQMSComplaint struct {
	ID                   uuid.UUID  `json:"id"`
	OrganizationID       uuid.UUID  `json:"organization_id"`
	ComplaintCode        string     `json:"complaint_code"`
	SourceChannel        string     `json:"source_channel"`
	ReporterName         string     `json:"reporter_name"`
	MedicineID           *uuid.UUID `json:"medicine_id,omitempty"`
	MedicineName         string     `json:"medicine_name,omitempty"`
	MedicalDeviceID      *uuid.UUID `json:"medical_device_id,omitempty"`
	MedicalDeviceName    string     `json:"medical_device_name,omitempty"`
	BatchNumber          string     `json:"batch_number"`
	Severity             string     `json:"severity"`
	Description          string     `json:"description"`
	Status               string     `json:"status"`
	EscalationType       string     `json:"escalation_type"`
	EscalationRefID      *uuid.UUID `json:"escalation_ref_id,omitempty"`
	InvestigationSummary string     `json:"investigation_summary"`
	CreatedBy            *uuid.UUID `json:"created_by,omitempty"`
	ClosedBy             *uuid.UUID `json:"closed_by,omitempty"`
	ClosedAt             *time.Time `json:"closed_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// EQMSTrainingRecord représente une tâche de lecture/habilitation sur une SOP en vigueur.
type EQMSTrainingRecord struct {
	ID              uuid.UUID  `json:"id"`
	OrganizationID  uuid.UUID  `json:"organization_id"`
	GEDDocumentID   *uuid.UUID `json:"ged_document_id,omitempty"`
	DocumentCode    string     `json:"document_code"`
	DocumentTitle   string     `json:"document_title"`
	DocumentVersion string     `json:"document_version"`
	UserID          uuid.UUID  `json:"user_id"`
	UserName        string     `json:"user_name"`
	Department      string     `json:"department"`
	Status          string     `json:"status"`
	DueDate         *time.Time `json:"due_date,omitempty"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
	QuizScore       int        `json:"quiz_score"`
	AttestationHash string     `json:"attestation_hash"`
	CreatedAt       time.Time  `json:"created_at"`
}
