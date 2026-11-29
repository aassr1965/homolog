package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Constantes de sévérité et délais légaux Matériovigilance (ISO 13485 Clause 8.2.3 & Décret 20-324)
const (
	MVSeverityMenaceGrave48h = "menace_grave_48h"
	MVSeverityDecesDet10j    = "deces_deterioration_10j"
	MVSeverityAutre30j       = "autre_incident_30j"
)

// Constantes de statut et résultat VOE pour CAPA DM (ISO 13485 Clauses 8.3 & 8.5)
const (
	CAPAStatusOuvert         = "ouvert"
	CAPAStatusAnalyseCauses  = "analyse_causes"
	CAPAStatusActionsEnCours = "actions_en_cours"
	CAPAStatusAttenteVOE     = "attente_voe"
	CAPAStatusClotureValidee = "cloture_validee"

	VOEResultEnAttente   = "en_attente"
	VOEResultEfficace    = "efficace"
	VOEResultNonEfficace = "non_efficace_reouverture"
)

// DMMedicalDeviceFile représente le Dossier du Dispositif Médical (MDF / DMR / DHF - Clauses 4.2.3 & 7.3.8)
type DMMedicalDeviceFile struct {
	ID                         uuid.UUID  `json:"id"`
	OrganizationID             uuid.UUID  `json:"organization_id"`
	MedicalDeviceID            uuid.UUID  `json:"medical_device_id"`
	DeviceName                 string     `json:"device_name,omitempty"`
	DeviceClass                string     `json:"device_class,omitempty"`
	MDFCode                    string     `json:"mdf_code"`
	Version                    string     `json:"version"`
	Status                     string     `json:"status"`
	IntendedUse                string     `json:"intended_use"`
	TechnicalSpecsSummary      string     `json:"technical_specs_summary"`
	ManufacturingSterilization string     `json:"manufacturing_sterilization_specs"`
	StorageDistributionSpecs   string     `json:"storage_distribution_specs"`
	QCReleaseCriteria          string     `json:"qc_release_criteria"`
	DHFReference               string     `json:"dhf_reference"`
	ISO14971RiskFileRef        string     `json:"iso_14971_risk_file_ref"`
	GEDDocumentID              *uuid.UUID `json:"ged_document_id,omitempty"`
	PDTSignedBy                *uuid.UUID `json:"pdt_signed_by,omitempty"`
	PDTSignedAt                *time.Time `json:"pdt_signed_at,omitempty"`
	SealHash                   string     `json:"seal_hash"`
	CreatedBy                  *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt                  time.Time  `json:"created_at"`
	UpdatedAt                  time.Time  `json:"updated_at"`
}

// DMMateriovigilanceIncident représente un signalement d'incident DM (Clause 8.2.3 & Décret 20-324)
type DMMateriovigilanceIncident struct {
	ID               uuid.UUID  `json:"id"`
	OrganizationID   uuid.UUID  `json:"organization_id"`
	MedicalDeviceID  uuid.UUID  `json:"medical_device_id"`
	DeviceName       string     `json:"device_name,omitempty"`
	DeviceRef        string     `json:"device_ref,omitempty"`
	IncidentCode     string     `json:"incident_code"`
	LotNumber        string     `json:"lot_number"`
	UDICode          string     `json:"udi_code"`
	ReporterName     string     `json:"reporter_name"`
	ReporterFacility string     `json:"reporter_facility"`
	IncidentDate     time.Time  `json:"incident_date"`
	DetectedDate     time.Time  `json:"detected_date"`
	Severity         string     `json:"severity"`
	LegalDeadlineAt  time.Time  `json:"legal_deadline_at"`
	SLAUrgency       string     `json:"sla_urgency"`
	RemainingHours   int64      `json:"remaining_hours"`
	SLALabel         string     `json:"sla_label"`
	Description      string     `json:"description"`
	PatientOutcome   string     `json:"patient_outcome"`
	FSCARequired     bool       `json:"fsca_required"`
	FSCAReference    string     `json:"fsca_reference"`
	FSNSummary       string     `json:"fsn_summary"`
	Status           string     `json:"status"`
	NotifiedAt       *time.Time `json:"notified_at,omitempty"`
	ANPPCNPMRef      string     `json:"anpp_cnpm_ref"`
	PDTSignedBy      *uuid.UUID `json:"pdt_signed_by,omitempty"`
	PDTSignedAt      *time.Time `json:"pdt_signed_at,omitempty"`
	SealHash         string     `json:"seal_hash"`
	CreatedBy        *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// DMComplaint représente une réclamation client spécifique DM (Clause 8.2.2 ISO 13485)
type DMComplaint struct {
	ID                       uuid.UUID  `json:"id"`
	OrganizationID           uuid.UUID  `json:"organization_id"`
	MedicalDeviceID          uuid.UUID  `json:"medical_device_id"`
	DeviceName               string     `json:"device_name,omitempty"`
	ComplaintCode            string     `json:"complaint_code"`
	LotNumber                string     `json:"lot_number"`
	UDICode                  string     `json:"udi_code"`
	ComplainantType          string     `json:"complainant_type"`
	ComplainantName          string     `json:"complainant_name"`
	ReceivedDate             time.Time  `json:"received_date"`
	Description              string     `json:"description"`
	RequiresMateriovigilance bool       `json:"requires_materiovigilance"`
	LinkedIncidentID         *uuid.UUID `json:"linked_incident_id,omitempty"`
	RootCauseAnalysis        string     `json:"root_cause_analysis"`
	InvestigationConclusion  string     `json:"investigation_conclusion"`
	Status                   string     `json:"status"`
	ReviewedBy               *uuid.UUID `json:"reviewed_by,omitempty"`
	ReviewedAt               *time.Time `json:"reviewed_at,omitempty"`
	CreatedBy                *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt                time.Time  `json:"created_at"`
	UpdatedAt                time.Time  `json:"updated_at"`
}

// DMNonConformityCAPA représente une Non-Conformité & CAPA DM avec Vérification d'Efficacité (Clauses 8.3 & 8.5)
type DMNonConformityCAPA struct {
	ID                   uuid.UUID  `json:"id"`
	OrganizationID       uuid.UUID  `json:"organization_id"`
	MedicalDeviceID      uuid.UUID  `json:"medical_device_id"`
	DeviceName           string     `json:"device_name,omitempty"`
	CAPACode             string     `json:"capa_code"`
	SourceType           string     `json:"source_type"`
	SourceReference      string     `json:"source_reference"`
	LotNumber            string     `json:"lot_number"`
	NCDescription        string     `json:"nc_description"`
	QuarantineDecision   string     `json:"quarantine_decision"`
	RootCauseMethod      string     `json:"root_cause_method"`
	RootCauseSummary     string     `json:"root_cause_summary"`
	ActionPlan           string     `json:"action_plan"`
	ResponsibleName      string     `json:"responsible_name"`
	TargetDate           *time.Time `json:"target_date,omitempty"`
	VOERequired          bool       `json:"voe_required"`
	VOEObservationPeriod string     `json:"voe_observation_period"`
	VOEResult            string     `json:"voe_result"`
	VOENotes             string     `json:"voe_notes"`
	VOEVerifiedBy        *uuid.UUID `json:"voe_verified_by,omitempty"`
	VOEVerifiedAt        *time.Time `json:"voe_verified_at,omitempty"`
	Status               string     `json:"status"`
	PDTSignedBy          *uuid.UUID `json:"pdt_signed_by,omitempty"`
	PDTSignedAt          *time.Time `json:"pdt_signed_at,omitempty"`
	SealHash             string     `json:"seal_hash"`
	CreatedBy            *uuid.UUID `json:"created_by,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// DMQMSOverview agrège les indicateurs clés ISO 13485:2016
type DMQMSOverview struct {
	TotalMDFs            int `json:"total_mdfs"`
	ActiveMDFs           int `json:"active_mdfs"`
	OpenIncidents        int `json:"open_incidents"`
	Critical48hIncidents int `json:"critical_48h_incidents"`
	OpenComplaints       int `json:"open_complaints"`
	EscalatedComplaints  int `json:"escalated_complaints"`
	OpenCAPAs            int `json:"open_capas"`
	PendingVOECAPAs      int `json:"pending_voe_capas"`
}

// ComputeMateriovigilanceDeadline calcule la date limite réglementaire selon la sévérité (Clause 8.2.3 & Décret 20-324)
func ComputeMateriovigilanceDeadline(detectedAt time.Time, severity string) time.Time {
	switch severity {
	case MVSeverityMenaceGrave48h:
		return detectedAt.Add(48 * time.Hour)
	case MVSeverityDecesDet10j:
		return detectedAt.Add(10 * 24 * time.Hour)
	default:
		return detectedAt.Add(30 * 24 * time.Hour)
	}
}

// EnrichSLA calcule l'état d'urgence du compte à rebours légal de l'incident
func (m *DMMateriovigilanceIncident) EnrichSLA(now time.Time) {
	if m.NotifiedAt != nil || m.Status == "notifie_anpp_cnpm" || m.Status == "cloture" {
		m.SLAUrgency = "NOTIFIE"
		m.RemainingHours = 0
		m.SLALabel = "Notifié ANPP/CNPM"
		return
	}
	diff := m.LegalDeadlineAt.Sub(now)
	hours := int64(diff.Hours())
	m.RemainingHours = hours
	if diff <= 0 {
		m.SLAUrgency = "DEPASSE"
		m.SLALabel = fmt.Sprintf("DÉLAI DÉPASSÉ (%dh)", -hours)
		return
	}
	if hours <= 48 {
		m.SLAUrgency = "CRITIQUE_48H"
		m.SLALabel = fmt.Sprintf("%dh restantes (URGENT)", hours)
		return
	}
	if hours <= 120 {
		m.SLAUrgency = "URGENT"
		m.SLALabel = fmt.Sprintf("%dj restants", hours/24)
		return
	}
	m.SLAUrgency = "CONFORME"
	m.SLALabel = fmt.Sprintf("%dj restants", hours/24)
}

// ValidateCAPAClosure vérifie les exigences bloquantes de la Clause 8.5.2 d'ISO 13485:2016 avant clôture
func ValidateCAPAClosure(capa *DMNonConformityCAPA) error {
	if capa.ActionPlan == "" {
		return errors.New("impossible de clôturer la CAPA : le plan d'actions correctives/préventives est vide")
	}
	if capa.VOERequired {
		if capa.VOEResult != VOEResultEfficace {
			return errors.New("blocage ISO 13485 (Clause 8.5.2) : la Vérification d'Efficacité (VOE) doit être validée comme 'efficace' avant clôture définitive")
		}
		if capa.VOENotes == "" {
			return errors.New("blocage ISO 13485 (Clause 8.5.2) : les preuves et observations de la Vérification d'Efficacité (VOE) sont obligatoires")
		}
	}
	return nil
}

// ComputeQMSSealHash génère un sceau SHA-256 ALCOA+ pour les enregistrements critiques ISO 13485
func ComputeQMSSealHash(entityType, code, deviceID, signerID string, ts time.Time) string {
	payload := fmt.Sprintf("SANAD-ISO13485|%s|%s|%s|%s|%s", entityType, code, deviceID, signerID, ts.UTC().Format(time.RFC3339Nano))
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}
