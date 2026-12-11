package domain

import (
	"time"

	"github.com/google/uuid"
)

// PVQPPVProfile représente le dossier nominatif du QPPV / RLPV Algérie (BPPV v2.0).
type PVQPPVProfile struct {
	OrganizationID        uuid.UUID `json:"organization_id"`
	FullName              string    `json:"full_name"`
	Qualification         string    `json:"qualification"`
	ResidesInAlgeria      bool      `json:"resides_in_algeria"`
	IsMultinational       bool      `json:"is_multinational"`
	IsFullTime            bool      `json:"is_full_time"`
	ExperienceYears       float64   `json:"experience_years"`
	TransitionalPeriodEnd *string   `json:"transitional_period_end,omitempty"`
	LastTrainingDate      *string   `json:"last_training_date,omitempty"`
	OnCallPhone247        string    `json:"on_call_phone_24_7"`
	Email                 string    `json:"email"`
	BackupQPPVName        string    `json:"backup_qppv_name"`
	BackupQPPVPhone       string    `json:"backup_qppv_phone"`
	CNPMEReportingUsers   []string  `json:"cnpm_ereporting_users"`
	DelegationContracts   string    `json:"delegation_contracts"`
	PerformanceTargetPct  float64   `json:"performance_target_pct"`
	BCPSummary            string    `json:"bcp_summary"`
	LastChangeNotifiedAt  *string   `json:"last_change_notified_at,omitempty"`
	ComplianceAlerts      []string  `json:"compliance_alerts,omitempty"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// PVPSMFRecord représente le Dossier Maître du Système de Pharmacovigilance (7 sections + 9 Annexes A-I).
type PVPSMFRecord struct {
	OrganizationID     uuid.UUID         `json:"organization_id"`
	PSMFCode           string            `json:"psmf_code"`
	VersionLabel       string            `json:"version_label"`
	ScopeMode          string            `json:"scope_mode"` // NATIONAL_ALGERIE | DUAL_GLOBAL_ALGERIE
	GlobalPSMFRef      string            `json:"global_psmf_ref"`
	Status             string            `json:"status"`
	RetentionYearsPost int               `json:"retention_years_post_end"` // +5 ans BPPV v2.0
	ANPPSummaryText    string            `json:"anpp_summary_text"`
	Sections           map[string]string `json:"sections"` // S1..S7
	Annexes            map[string]string `json:"annexes"`  // A..I
	SignedAt           *time.Time        `json:"signed_at,omitempty"`
	UpdatedAt          time.Time         `json:"updated_at"`
	Logbook            []PVPSMFLogEntry  `json:"logbook,omitempty"`
}

// PVPSMFLogEntry représente une entrée du Logbook PSMF (conservation 5 ans).
type PVPSMFLogEntry struct {
	ID            uuid.UUID `json:"id"`
	VersionLabel  string    `json:"version_label"`
	SectionRef    string    `json:"section_ref"`
	ChangeSummary string    `json:"change_summary"`
	Reason        string    `json:"reason"`
	ChangedByName string    `json:"changed_by_name"`
	CreatedAt     time.Time `json:"created_at"`
}

// PVICSRCase représente un cas de pharmacovigilance (ICSR — ICH-E2D / ICH E2B(R3) / e-Reporting CNPM).
type PVICSRCase struct {
	ID                     uuid.UUID  `json:"id"`
	OrganizationID         uuid.UUID  `json:"organization_id"`
	WorldwideCaseID        string     `json:"worldwide_case_id"`
	CaseVersion            int        `json:"case_version"`
	ReportType             string     `json:"report_type"`
	MasterCaseID           *uuid.UUID `json:"master_case_id,omitempty"`
	Status                 string     `json:"status"`
	RetentionPolicy        string     `json:"retention_policy"`
	ReportingChannel       string     `json:"reporting_channel"` // POST_AMM | EUL_URGENCE | ESSAI_CLINIQUE_SUSAR
	DayZero                time.Time  `json:"day_zero"`
	SLADueAt               time.Time  `json:"sla_due_at"`
	SLARuleLabel           string     `json:"sla_rule_label,omitempty"`
	SLAStatus              string     `json:"sla_status,omitempty"` // ON_TIME | WARNING | OVERDUE | SUBMITTED
	MIPHDueAt              *time.Time `json:"miph_due_at,omitempty"`
	SubmittedAt            *time.Time `json:"submitted_at,omitempty"`
	CNPMAckRef             string     `json:"cnpm_ack_ref"`
	PatientCodeAnon        string     `json:"patient_code_anon"`
	PatientAgeValue        *float64   `json:"patient_age_value,omitempty"`
	PatientAgeUnit         string     `json:"patient_age_unit"`
	PatientAgeGroup        string     `json:"patient_age_group"`
	PatientSex             string     `json:"patient_sex"`
	PatientWeightKg        *float64   `json:"patient_weight_kg,omitempty"`
	IsPregnancyCase        bool       `json:"is_pregnancy_case"`
	ParentCaseRef          string     `json:"parent_case_ref"`
	ReporterQualification  string     `json:"reporter_qualification"`
	ReporterWilaya         string     `json:"reporter_wilaya"`
	ReporterInstitution    string     `json:"reporter_institution"`
	LiteratureVancouverRef string     `json:"literature_vancouver_ref"`
	SuspectBrandName       string     `json:"suspect_brand_name"`
	SuspectINNDCI          string     `json:"suspect_inn_dci"`
	SuspectDENumber        string     `json:"suspect_de_number"`
	IsBiological           bool       `json:"is_biological"`
	SuspectBatchNumber     string     `json:"suspect_batch_number"`
	SuspectDosage          string     `json:"suspect_dosage"`
	SuspectRoute           string     `json:"suspect_route"`
	SuspectIndication      string     `json:"suspect_indication"`
	SuspectIDMPCode        string     `json:"suspect_idmp_code"`
	SuspectStartDate       *string    `json:"suspect_start_date,omitempty"`
	SuspectEndDate         *string    `json:"suspect_end_date,omitempty"`
	ActionTaken            string     `json:"action_taken"`
	DechallengePositive    string     `json:"dechallenge_positive"`
	RechallengePositive    string     `json:"rechallenge_positive"`
	IsQualityDefect        bool       `json:"is_quality_defect"`
	ReactionTerm           string     `json:"reaction_term"`
	MedDRAVersion          string     `json:"meddra_version"`
	MedDRALLTCode          string     `json:"meddra_llt_code"`
	MedDRAPTCode           string     `json:"meddra_pt_code"`
	MedDRASOCName          string     `json:"meddra_soc_name"`
	ReactionOnsetDate      *string    `json:"reaction_onset_date,omitempty"`
	ReactionOutcome        string     `json:"reaction_outcome"`
	IsSerious              bool       `json:"is_serious"`
	SeriousDeath           bool       `json:"serious_death"`
	SeriousLifeThreatening bool       `json:"serious_life_threatening"`
	SeriousHospitalization bool       `json:"serious_hospitalization"`
	SeriousDisability      bool       `json:"serious_disability"`
	SeriousCongenital      bool       `json:"serious_congenital"`
	SeriousOtherMedically  bool       `json:"serious_other_medically"`
	NarrativeChronological string     `json:"narrative_chronological"`
	OMSUMCScore            string     `json:"oms_umc_score"`
	FrenchMethodScore      string     `json:"french_method_score"`
	OMSAEFIScore           string     `json:"oms_aefi_score"`
	NullificationReason    string     `json:"nullification_reason"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

// PVZeroReport représente une déclaration trimestrielle « Évènements Zéro » (ES-PV-02) au CNPM.
type PVZeroReport struct {
	ID                  uuid.UUID `json:"id"`
	OrganizationID      uuid.UUID `json:"organization_id"`
	ReportYear          int       `json:"report_year"`
	ReportQuarter       int       `json:"report_quarter"`
	ICSRCountInPeriod   int       `json:"icsr_count_in_period"`
	ReconciliationNotes string    `json:"reconciliation_notes"`
	Status              string    `json:"status"`
	SubmittedByName     string    `json:"submitted_by_name"`
	SubmittedAt         time.Time `json:"submitted_at"`
}
