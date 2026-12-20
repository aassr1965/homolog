package domain

import (
	"time"

	"github.com/google/uuid"
)

// PlanCode identifie les 3 formules commerciales alignées sur la vitrine SANAD PHARMA.
type PlanCode string

const (
	PlanCoreRIM     PlanCode = "core_rim"
	PlanSuiteEQMS   PlanCode = "suite_eqms"
	PlanGroupeMulti PlanCode = "groupe_multi"
)

// BillingCycle identifie la durée contractuelle d'un abonnement SaaS.
type BillingCycle string

const (
	CycleTrial     BillingCycle = "trial"
	CycleMonthly   BillingCycle = "monthly"
	CycleAnnual    BillingCycle = "annual"
	CycleMultiYear BillingCycle = "multi_year"
)

// SubscriptionStatus représente l'automate à 4 états d'un abonnement GxP.
type SubscriptionStatus string

const (
	SubStatusActive          SubscriptionStatus = "active"
	SubStatusGracePeriod     SubscriptionStatus = "grace_period"
	SubStatusReadOnlyExpired SubscriptionStatus = "read_only_expired"
	SubStatusSuspended       SubscriptionStatus = "suspended"
)

// PlanDefaults définit les quotas et options par défaut pour chaque formule.
type PlanDefaults struct {
	MaxUnits           int
	MaxUsers           int
	StorageQuotaBytes  int64
	EQMSEnabled        bool
	AIAssistantEnabled bool
	FTSEnabled         bool
	MultiUnitDTEnabled bool
	DefaultAnnualDZD   int64
}

// GetPlanDefaults retourne la configuration par défaut d'un plan donné.
func GetPlanDefaults(plan PlanCode) PlanDefaults {
	switch plan {
	case PlanSuiteEQMS:
		return PlanDefaults{
			MaxUnits:           2,
			MaxUsers:           35,
			StorageQuotaBytes:  100 * 1024 * 1024 * 1024, // 100 Go
			EQMSEnabled:        true,
			AIAssistantEnabled: false,
			FTSEnabled:         true,
			MultiUnitDTEnabled: false,
			DefaultAnnualDZD:   1200000,
		}
	case PlanGroupeMulti:
		return PlanDefaults{
			MaxUnits:           10,
			MaxUsers:           150,
			StorageQuotaBytes:  500 * 1024 * 1024 * 1024, // 500 Go
			EQMSEnabled:        true,
			AIAssistantEnabled: true,
			FTSEnabled:         true,
			MultiUnitDTEnabled: true,
			DefaultAnnualDZD:   2800000,
		}
	default: // PlanCoreRIM
		return PlanDefaults{
			MaxUnits:           1,
			MaxUsers:           15,
			StorageQuotaBytes:  50 * 1024 * 1024 * 1024, // 50 Go
			EQMSEnabled:        false,
			AIAssistantEnabled: false,
			FTSEnabled:         true,
			MultiUnitDTEnabled: false,
			DefaultAnnualDZD:   650000,
		}
	}
}

// ComputeCycleDuration calcule la date d'échéance à partir d'une date de début et d'un cycle.
func ComputeCycleExpiry(start time.Time, cycle BillingCycle, customMonths int) time.Time {
	switch cycle {
	case CycleTrial:
		return start.AddDate(0, 0, 14)
	case CycleMonthly:
		return start.AddDate(0, 1, 0)
	case CycleMultiYear:
		months := customMonths
		if months <= 0 {
			months = 24
		}
		return start.AddDate(0, months, 0)
	default: // CycleAnnual
		return start.AddDate(1, 0, 0)
	}
}

// ComputeEffectiveStatus détermine l'état effectif (4 états) selon la date courante et la période de grâce.
func ComputeEffectiveStatus(storedStatus SubscriptionStatus, expiresAt time.Time, graceDays int, now time.Time) SubscriptionStatus {
	if storedStatus == SubStatusSuspended {
		return SubStatusSuspended
	}
	if !now.After(expiresAt) {
		return SubStatusActive
	}
	if graceDays <= 0 {
		graceDays = 15
	}
	graceEnd := expiresAt.AddDate(0, 0, graceDays)
	if !now.After(graceEnd) {
		return SubStatusGracePeriod
	}
	return SubStatusReadOnlyExpired
}

// TenantFeatures représente les drapeaux de fonctionnalités actifs pour une organisation.
type TenantFeatures struct {
	EQMSEnabled        bool `json:"eqms_enabled"`
	AIAssistantEnabled bool `json:"ai_assistant_enabled"`
	FTSEnabled         bool `json:"fts_enabled"`
	MultiUnitDTEnabled bool `json:"multi_unit_dt_enabled"`
	StockEnabled       bool `json:"stock_enabled"`
}

// SaaSAccount représente un Compte Groupe (Holding ou Laboratoire).
type SaaSAccount struct {
	ID           uuid.UUID     `json:"id"`
	GroupName    string        `json:"group_name"`
	ContractRef  string        `json:"contract_ref"`
	BillingEmail string        `json:"billing_email"`
	BillingPhone string        `json:"billing_phone"`
	PlanCode     PlanCode      `json:"plan_code"`
	Status       string        `json:"status"`
	Notes        string        `json:"notes"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
	Subscription *Subscription `json:"subscription,omitempty"`
	UnitsCount   int           `json:"units_count"`
	UsersCount   int           `json:"users_count"`
	StorageUsed  int64         `json:"storage_used_bytes"`
}

// Subscription représente un abonnement actif ou historique d'un Compte Groupe.
type Subscription struct {
	ID                 uuid.UUID          `json:"id"`
	SaaSAccountID      uuid.UUID          `json:"saas_account_id"`
	PlanCode           PlanCode           `json:"plan_code"`
	BillingCycle       BillingCycle       `json:"billing_cycle"`
	AmountDZD          int64              `json:"amount_dzd"`
	StartsAt           time.Time          `json:"starts_at"`
	ExpiresAt          time.Time          `json:"expires_at"`
	GracePeriodDays    int                `json:"grace_period_days"`
	Status             SubscriptionStatus `json:"status"`
	EffectiveStatus    SubscriptionStatus `json:"effective_status"`
	DaysRemaining      int                `json:"days_remaining"`
	MaxUnits           int                `json:"max_units"`
	MaxUsers           int                `json:"max_users"`
	StorageQuotaBytes  int64              `json:"storage_quota_bytes"`
	EQMSEnabled        bool               `json:"eqms_enabled"`
	AIAssistantEnabled bool               `json:"ai_assistant_enabled"`
	FTSEnabled         bool               `json:"fts_enabled"`
	MultiUnitDTEnabled bool               `json:"multi_unit_dt_enabled"`
	StockEnabled       bool               `json:"stock_enabled"`
	AutoRenew          bool               `json:"auto_renew"`
	ValidatedBy        *uuid.UUID         `json:"validated_by,omitempty"`
	ValidatedAt        *time.Time         `json:"validated_at,omitempty"`
	CreatedAt          time.Time          `json:"created_at"`
}

// SaaSUnit représente une unité de production / organisation rattachée à un Compte Groupe.
type SaaSUnit struct {
	ID                     uuid.UUID  `json:"id"`
	SaaSAccountID          uuid.UUID  `json:"saas_account_id"`
	Slug                   string     `json:"slug"`
	LegalName              string     `json:"legal_name"`
	MIPHLicenseNumber      string     `json:"miph_license_number"`
	Subdomain              string     `json:"subdomain"`
	CustomDomain           string     `json:"custom_domain"`
	IsActive               bool       `json:"is_active"`
	UsersCount             int        `json:"users_count"`
	StorageUsedBytes       int64      `json:"storage_used_bytes"`
	StorageQuotaBytes      int64      `json:"storage_quota_bytes"`
	EQMSOverride           *bool      `json:"eqms_override"`
	AIAssistantOverride    *bool      `json:"ai_assistant_override"`
	FTSOverride            *bool      `json:"fts_override"`
	IsolationMode          string     `json:"isolation_mode"` // shared_db | dedicated_silo
	SiloBaseURL            string     `json:"silo_base_url,omitempty"`
	SiloTokenConfigured    bool       `json:"silo_token_configured"`
	SiloLastHealthAt       *time.Time `json:"silo_last_health_at,omitempty"`
	SiloLastStatus         string     `json:"silo_last_status,omitempty"`
	SiloLastVersion        string     `json:"silo_last_version,omitempty"`
	SiloRemoteUsersCount   int        `json:"silo_remote_users_count"`
	SiloRemoteStorageBytes int64      `json:"silo_remote_storage_bytes"`
	CreatedAt              time.Time  `json:"created_at"`
}

// SiloKitResponse contient les secrets générés une seule fois pour déployer un silo Docker dédié.
type SiloKitResponse struct {
	UnitID        uuid.UUID `json:"unit_id"`
	Slug          string    `json:"slug"`
	Domain        string    `json:"domain"`
	EnvContent    string    `json:"env_content"`
	DockerCommand string    `json:"docker_command"`
	SiloToken     string    `json:"silo_control_token"`
}

// SiloMetricsPayload représente la télémétrie remontée par une instance Silo.
type SiloMetricsPayload struct {
	ActiveUsersCount int    `json:"active_users_count"`
	StorageUsedBytes int64  `json:"storage_used_bytes"`
	Version          string `json:"version"`
}

// SiloSyncUser représente un compte utilisateur synchronisé du Control Plane vers un Silo dédié (hash Argon2id uniquement).
type SiloSyncUser struct {
	Email        string `json:"email"`
	PasswordHash string `json:"password_hash"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	Role         string `json:"role"`
	IsActive     bool   `json:"is_active"`
}

// SiloSyncPolicyPayload représente la politique d'abonnement poussée par le Control Plane vers un Silo.
type SiloSyncPolicyPayload struct {
	Status             string         `json:"status"`
	EQMSEnabled        bool           `json:"eqms_enabled"`
	AIAssistantEnabled bool           `json:"ai_assistant_enabled"`
	FTSEnabled         bool           `json:"fts_enabled"`
	StockEnabled       bool           `json:"stock_enabled"`
	MaxUsers           int            `json:"max_users"`
	StorageQuotaBytes  int64          `json:"storage_quota_bytes"`
	Users              []SiloSyncUser `json:"users,omitempty"`
}

// SubscriptionInvoice représente une facture DZD et sa preuve de paiement.
type SubscriptionInvoice struct {
	ID               uuid.UUID  `json:"id"`
	SaaSAccountID    uuid.UUID  `json:"saas_account_id"`
	GroupName        string     `json:"group_name,omitempty"`
	SubscriptionID   *uuid.UUID `json:"subscription_id,omitempty"`
	InvoiceNumber    string     `json:"invoice_number"`
	PeriodLabel      string     `json:"period_label"`
	PeriodMonths     int        `json:"period_months"`
	AmountDZD        int64      `json:"amount_dzd"`
	Status           string     `json:"status"` // pending_payment | proof_uploaded | paid | rejected
	PaymentReference string     `json:"payment_reference,omitempty"`
	ProofFilename    string     `json:"proof_filename,omitempty"`
	ProofMimeType    string     `json:"proof_mime_type,omitempty"`
	ProofUploadedAt  *time.Time `json:"proof_uploaded_at,omitempty"`
	ReviewedAt       *time.Time `json:"reviewed_at,omitempty"`
	RejectionReason  string     `json:"rejection_reason,omitempty"`
	PaidAt           *time.Time `json:"paid_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

// SaaSNotification représente une relance ou demande entre l'éditeur et le client.
type SaaSNotification struct {
	ID               uuid.UUID  `json:"id"`
	SaaSAccountID    *uuid.UUID `json:"saas_account_id,omitempty"`
	OrganizationID   *uuid.UUID `json:"organization_id,omitempty"`
	GroupName        string     `json:"group_name,omitempty"`
	Direction        string     `json:"direction"`
	Category         string     `json:"category"`
	Title            string     `json:"title"`
	Message          string     `json:"message"`
	RequestedFeature string     `json:"requested_feature,omitempty"`
	SentViaEmail     bool       `json:"sent_via_email"`
	IsRead           bool       `json:"is_read"`
	CreatedAt        time.Time  `json:"created_at"`
}

// SuperAdminDashboardKPIs agrège les indicateurs synthétiques et alertes tenants pour l'éditeur.
type SuperAdminDashboardKPIs struct {
	TotalAccounts       int               `json:"total_accounts"`
	TotalUnits          int               `json:"total_units"`
	ActiveSubscriptions int               `json:"active_subscriptions"`
	GracePeriodCount    int               `json:"grace_period_count"`
	ExpiredReadOnly     int               `json:"expired_read_only_count"`
	ExpiringSoonCount   int               `json:"expiring_soon_count"`
	QuotaAlertCount     int               `json:"quota_alert_count"`
	PendingProofsCount  int               `json:"pending_proofs_count"`
	UnreadRequestsCount int               `json:"unread_requests_count"`
	NewLeadsCount       int               `json:"new_leads_count"`
	AnnualContractDZD   int64             `json:"annual_contract_dzd"`
	Alerts              []TenantAlertItem `json:"alerts"`
}

// TenantAlertItem décrit une alerte exploitable avec bouton de relance dans la Console Super-Admin.
type TenantAlertItem struct {
	SaaSAccountID uuid.UUID `json:"saas_account_id"`
	GroupName     string    `json:"group_name"`
	BillingEmail  string    `json:"billing_email"`
	AlertType     string    `json:"alert_type"` // expiring_soon | grace_period | expired_readonly | quota_80 | quota_100 | proof_uploaded
	Severity      string    `json:"severity"`   // warning | critical | info
	Message       string    `json:"message"`
	DaysRemaining int       `json:"days_remaining,omitempty"`
	UsagePercent  int       `json:"usage_percent,omitempty"`
}

// DTGroupeUnitSummary représente une unité accessible pour un DT Groupe avec ses alertes critiques.
type DTGroupeUnitSummary struct {
	OrganizationID    uuid.UUID `json:"organization_id"`
	Slug              string    `json:"slug"`
	LegalName         string    `json:"legal_name"`
	MIPHLicenseNumber string    `json:"miph_license_number"`
	IsCurrent         bool      `json:"is_current"`
	OpenDossiers      int       `json:"open_dossiers"`
	PendingMVAlerts   int       `json:"pending_mv_alerts"`
	PendingGEDSigns   int       `json:"pending_ged_signs"`
}
