package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"homolog/internal/auth"
	"homolog/internal/domain"
)

// SaaSRepository gère la persistance des comptes groupes, abonnements, factures DZD, relances et accès DT Groupe.
type SaaSRepository struct {
	pool *pgxpool.Pool
}

// NewSaaSRepository instancie le dépôt SaaS.
func NewSaaSRepository(pool *pgxpool.Pool) *SaaSRepository {
	return &SaaSRepository{pool: pool}
}

// DefaultSaaSBaseDomain retourne le domaine de base SaaS configuré via SAAS_BASE_DOMAIN (défaut: pharma.dzairdev.com).
func DefaultSaaSBaseDomain() string {
	if d := strings.TrimSpace(os.Getenv("SAAS_BASE_DOMAIN")); d != "" {
		return strings.TrimPrefix(d, ".")
	}
	return "pharma.dzairdev.com"
}

// ListAccounts retourne tous les comptes groupes avec leur dernier abonnement et métriques consolidées en une seule requête SQL.
func (r *SaaSRepository) ListAccounts(ctx context.Context) ([]domain.SaaSAccount, error) {
	query := `
		WITH org_stats AS (
			SELECT
				o.saas_account_id,
				COUNT(*) AS units_count,
				COALESCE(SUM(o.storage_used_bytes), 0) AS storage_used_bytes
			FROM organizations o
			WHERE o.saas_account_id IS NOT NULL
			GROUP BY o.saas_account_id
		),
		user_stats AS (
			SELECT
				o.saas_account_id,
				COUNT(*) AS users_count
			FROM users u
			JOIN organizations o ON u.organization_id = o.id
			WHERE o.saas_account_id IS NOT NULL AND u.is_active = TRUE
			GROUP BY o.saas_account_id
		),
		latest_sub AS (
			SELECT DISTINCT ON (saas_account_id)
				id, saas_account_id, plan_code, billing_cycle, amount_dzd,
				starts_at, expires_at, grace_period_days, status,
				max_units, max_users, storage_quota_bytes,
				eqms_enabled, ai_assistant_enabled, fts_enabled, multi_unit_dt_enabled, stock_enabled,
				auto_renew, validated_by, validated_at, created_at
			FROM subscriptions
			ORDER BY saas_account_id, created_at DESC
		)
		SELECT
			a.id, a.group_name, COALESCE(a.contract_ref, ''), COALESCE(a.billing_email, ''),
			COALESCE(a.billing_phone, ''), a.plan_code, a.status, COALESCE(a.notes, ''),
			a.created_at, a.updated_at,
			COALESCE(os.units_count, 0) AS units_count,
			COALESCE(us.users_count, 0) AS users_count,
			COALESCE(os.storage_used_bytes, 0) AS storage_used_bytes,
			ls.id, ls.plan_code, ls.billing_cycle, ls.amount_dzd,
			ls.starts_at, ls.expires_at, ls.grace_period_days, ls.status,
			ls.max_units, ls.max_users, ls.storage_quota_bytes,
			ls.eqms_enabled, ls.ai_assistant_enabled, ls.fts_enabled, ls.multi_unit_dt_enabled, ls.stock_enabled,
			ls.auto_renew, ls.validated_by, ls.validated_at, ls.created_at
		FROM saas_accounts a
		LEFT JOIN org_stats os ON os.saas_account_id = a.id
		LEFT JOIN user_stats us ON us.saas_account_id = a.id
		LEFT JOIN latest_sub ls ON ls.saas_account_id = a.id
		ORDER BY a.created_at DESC
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("erreur lecture comptes saas: %w", err)
	}
	defer rows.Close()

	now := time.Now().UTC()
	var accounts []domain.SaaSAccount
	for rows.Next() {
		var acc domain.SaaSAccount
		var subID, subValidatedBy *uuid.UUID
		var subPlan, subCycle, subStatus *string
		var subAmount, subStorageQuota *int64
		var subStartsAt, subExpiresAt, subValidatedAt, subCreatedAt *time.Time
		var subGraceDays, subMaxUnits, subMaxUsers *int
		var subEQMS, subAI, subFTS, subMultiDT, subStock, subAutoRenew *bool

		if err := rows.Scan(
			&acc.ID, &acc.GroupName, &acc.ContractRef, &acc.BillingEmail,
			&acc.BillingPhone, &acc.PlanCode, &acc.Status, &acc.Notes,
			&acc.CreatedAt, &acc.UpdatedAt,
			&acc.UnitsCount, &acc.UsersCount, &acc.StorageUsed,
			&subID, &subPlan, &subCycle, &subAmount,
			&subStartsAt, &subExpiresAt, &subGraceDays, &subStatus,
			&subMaxUnits, &subMaxUsers, &subStorageQuota,
			&subEQMS, &subAI, &subFTS, &subMultiDT, &subStock,
			&subAutoRenew, &subValidatedBy, &subValidatedAt, &subCreatedAt,
		); err != nil {
			return nil, err
		}
		if subID != nil {
			stockVal := false
			if subStock != nil {
				stockVal = *subStock
			}
			sub := &domain.Subscription{
				ID:                 *subID,
				SaaSAccountID:      acc.ID,
				PlanCode:           domain.PlanCode(*subPlan),
				BillingCycle:       domain.BillingCycle(*subCycle),
				AmountDZD:          *subAmount,
				StartsAt:           *subStartsAt,
				ExpiresAt:          *subExpiresAt,
				GracePeriodDays:    *subGraceDays,
				Status:             domain.SubscriptionStatus(*subStatus),
				MaxUnits:           *subMaxUnits,
				MaxUsers:           *subMaxUsers,
				StorageQuotaBytes:  *subStorageQuota,
				EQMSEnabled:        *subEQMS,
				AIAssistantEnabled: *subAI,
				FTSEnabled:         *subFTS,
				MultiUnitDTEnabled: *subMultiDT,
				StockEnabled:       stockVal,
				AutoRenew:          *subAutoRenew,
				ValidatedBy:        subValidatedBy,
				ValidatedAt:        subValidatedAt,
				CreatedAt:          *subCreatedAt,
			}
			sub.EffectiveStatus = domain.ComputeEffectiveStatus(sub.Status, sub.ExpiresAt, sub.GracePeriodDays, now)
			sub.DaysRemaining = int(sub.ExpiresAt.Sub(now).Hours() / 24)
			acc.Subscription = sub
		}
		accounts = append(accounts, acc)
	}
	return accounts, rows.Err()
}

// GetLatestSubscription récupère le dernier abonnement d'un compte groupe et calcule son état effectif.
func (r *SaaSRepository) GetLatestSubscription(ctx context.Context, accountID uuid.UUID, now time.Time) (*domain.Subscription, error) {
	query := `
		SELECT
			id, saas_account_id, plan_code, billing_cycle, amount_dzd,
			starts_at, expires_at, grace_period_days, status,
			max_units, max_users, storage_quota_bytes,
			eqms_enabled, ai_assistant_enabled, fts_enabled, multi_unit_dt_enabled, stock_enabled,
			auto_renew, validated_by, validated_at, created_at
		FROM subscriptions
		WHERE saas_account_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`
	var sub domain.Subscription
	err := r.pool.QueryRow(ctx, query, accountID).Scan(
		&sub.ID, &sub.SaaSAccountID, &sub.PlanCode, &sub.BillingCycle, &sub.AmountDZD,
		&sub.StartsAt, &sub.ExpiresAt, &sub.GracePeriodDays, &sub.Status,
		&sub.MaxUnits, &sub.MaxUsers, &sub.StorageQuotaBytes,
		&sub.EQMSEnabled, &sub.AIAssistantEnabled, &sub.FTSEnabled, &sub.MultiUnitDTEnabled, &sub.StockEnabled,
		&sub.AutoRenew, &sub.ValidatedBy, &sub.ValidatedAt, &sub.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	sub.EffectiveStatus = domain.ComputeEffectiveStatus(sub.Status, sub.ExpiresAt, sub.GracePeriodDays, now)
	sub.DaysRemaining = int(sub.ExpiresAt.Sub(now).Hours() / 24)
	return &sub, nil
}

// CreateAccountInput définit les champs de création d'un Compte Groupe + abonnement initial.
type CreateAccountInput struct {
	GroupName          string
	ContractRef        string
	BillingEmail       string
	BillingPhone       string
	PlanCode           domain.PlanCode
	BillingCycle       domain.BillingCycle
	AmountDZD          int64
	CustomMonths       int
	GraceDays          int
	Notes              string
	ValidatedBy        uuid.UUID
	CreateInvoice      bool
	EQMSEnabled        *bool
	AIAssistantEnabled *bool
	FTSEnabled         *bool
	MultiUnitDTEnabled *bool
	StockEnabled       *bool
}

// CreateAccount crée un Compte Groupe, son abonnement initial et éventuellement sa première facture DZD.
func (r *SaaSRepository) CreateAccount(ctx context.Context, in CreateAccountInput) (*domain.SaaSAccount, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	defaults := domain.GetPlanDefaults(in.PlanCode)
	eqmsEnabled := defaults.EQMSEnabled
	if in.EQMSEnabled != nil {
		eqmsEnabled = *in.EQMSEnabled
	}
	aiEnabled := defaults.AIAssistantEnabled
	if in.AIAssistantEnabled != nil {
		aiEnabled = *in.AIAssistantEnabled
	}
	ftsEnabled := defaults.FTSEnabled
	if in.FTSEnabled != nil {
		ftsEnabled = *in.FTSEnabled
	}
	multiDTEnabled := defaults.MultiUnitDTEnabled
	if in.MultiUnitDTEnabled != nil {
		multiDTEnabled = *in.MultiUnitDTEnabled
	}
	stockEnabled := false
	if in.StockEnabled != nil {
		stockEnabled = *in.StockEnabled
	}
	now := time.Now().UTC()
	expiresAt := domain.ComputeCycleExpiry(now, in.BillingCycle, in.CustomMonths)
	graceDays := in.GraceDays
	if graceDays <= 0 {
		graceDays = 15
	}
	amountDZD := in.AmountDZD
	if amountDZD == 0 && in.BillingCycle != domain.CycleTrial {
		amountDZD = defaults.DefaultAnnualDZD
	}

	var acc domain.SaaSAccount
	err = tx.QueryRow(ctx, `
		INSERT INTO saas_accounts (group_name, contract_ref, billing_email, billing_phone, plan_code, status, notes)
		VALUES ($1, $2, $3, $4, $5, 'active', $6)
		RETURNING id, group_name, COALESCE(contract_ref,''), COALESCE(billing_email,''), COALESCE(billing_phone,''), plan_code, status, COALESCE(notes,''), created_at, updated_at
	`, in.GroupName, in.ContractRef, in.BillingEmail, in.BillingPhone, string(in.PlanCode), in.Notes).Scan(
		&acc.ID, &acc.GroupName, &acc.ContractRef, &acc.BillingEmail, &acc.BillingPhone,
		&acc.PlanCode, &acc.Status, &acc.Notes, &acc.CreatedAt, &acc.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erreur création saas_account: %w", err)
	}

	var sub domain.Subscription
	err = tx.QueryRow(ctx, `
		INSERT INTO subscriptions (
			saas_account_id, plan_code, billing_cycle, amount_dzd, starts_at, expires_at,
			grace_period_days, status, max_units, max_users, storage_quota_bytes,
			eqms_enabled, ai_assistant_enabled, fts_enabled, multi_unit_dt_enabled, stock_enabled,
			validated_by, validated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, 'active', $8, $9, $10, $11, $12, $13, $14, $15, $16, $5
		)
		RETURNING id, saas_account_id, plan_code, billing_cycle, amount_dzd, starts_at, expires_at,
			grace_period_days, status, max_units, max_users, storage_quota_bytes,
			eqms_enabled, ai_assistant_enabled, fts_enabled, multi_unit_dt_enabled, stock_enabled, auto_renew, validated_by, validated_at, created_at
	`, acc.ID, string(in.PlanCode), string(in.BillingCycle), amountDZD, now, expiresAt, graceDays,
		defaults.MaxUnits, defaults.MaxUsers, defaults.StorageQuotaBytes,
		eqmsEnabled, aiEnabled, ftsEnabled, multiDTEnabled, stockEnabled,
		in.ValidatedBy,
	).Scan(
		&sub.ID, &sub.SaaSAccountID, &sub.PlanCode, &sub.BillingCycle, &sub.AmountDZD,
		&sub.StartsAt, &sub.ExpiresAt, &sub.GracePeriodDays, &sub.Status,
		&sub.MaxUnits, &sub.MaxUsers, &sub.StorageQuotaBytes,
		&sub.EQMSEnabled, &sub.AIAssistantEnabled, &sub.FTSEnabled, &sub.MultiUnitDTEnabled, &sub.StockEnabled,
		&sub.AutoRenew, &sub.ValidatedBy, &sub.ValidatedAt, &sub.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erreur création abonnement: %w", err)
	}

	if in.CreateInvoice && amountDZD > 0 {
		invNum := fmt.Sprintf("FAC-%s-%04d", now.Format("200601"), now.Unix()%10000)
		months := 12
		if in.BillingCycle == domain.CycleMonthly {
			months = 1
		} else if in.BillingCycle == domain.CycleMultiYear && in.CustomMonths > 0 {
			months = in.CustomMonths
		}
		periodLabel := fmt.Sprintf("%s -> %s", now.Format("02/01/2006"), expiresAt.Format("02/01/2006"))
		_, err = tx.Exec(ctx, `
			INSERT INTO subscription_invoices (saas_account_id, subscription_id, invoice_number, period_label, period_months, amount_dzd, status)
			VALUES ($1, $2, $3, $4, $5, $6, 'pending_payment')
		`, acc.ID, sub.ID, invNum, periodLabel, months, amountDZD)
		if err != nil {
			return nil, fmt.Errorf("erreur création facture initiale: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	sub.EffectiveStatus = domain.SubStatusActive
	sub.DaysRemaining = int(sub.ExpiresAt.Sub(now).Hours() / 24)
	acc.Subscription = &sub
	return &acc, nil
}

// UpdateSubscriptionInput permet au Super-Admin de modifier plan, quotas, options, durée ou statut.
type UpdateSubscriptionInput struct {
	PlanCode           domain.PlanCode
	BillingCycle       domain.BillingCycle
	AmountDZD          int64
	ExpiresAt          *time.Time
	ExtendMonths       int
	GracePeriodDays    int
	Status             domain.SubscriptionStatus
	MaxUnits           int
	MaxUsers           int
	StorageQuotaBytes  int64
	EQMSEnabled        bool
	AIAssistantEnabled bool
	FTSEnabled         bool
	MultiUnitDTEnabled bool
	StockEnabled       bool
	ValidatedBy        uuid.UUID
}

// UpdateSubscription met à jour le dernier abonnement d'un Compte Groupe.
func (r *SaaSRepository) UpdateSubscription(ctx context.Context, accountID uuid.UUID, in UpdateSubscriptionInput) (*domain.Subscription, error) {
	now := time.Now().UTC()
	current, err := r.GetLatestSubscription(ctx, accountID, now)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, fmt.Errorf("aucun abonnement trouvé pour ce compte")
	}

	expiresAt := current.ExpiresAt
	if in.ExpiresAt != nil {
		expiresAt = *in.ExpiresAt
	} else if in.ExtendMonths > 0 {
		base := current.ExpiresAt
		if base.Before(now) {
			base = now
		}
		expiresAt = base.AddDate(0, in.ExtendMonths, 0)
	}
	graceDays := in.GracePeriodDays
	if graceDays <= 0 {
		graceDays = current.GracePeriodDays
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		UPDATE subscriptions SET
			plan_code = $2, billing_cycle = $3, amount_dzd = $4,
			expires_at = $5, grace_period_days = $6, status = $7,
			max_units = $8, max_users = $9, storage_quota_bytes = $10,
			eqms_enabled = $11, ai_assistant_enabled = $12, fts_enabled = $13, multi_unit_dt_enabled = $14, stock_enabled = $15,
			validated_by = $16, validated_at = NOW(), updated_at = NOW()
		WHERE id = $1
	`, current.ID, string(in.PlanCode), string(in.BillingCycle), in.AmountDZD,
		expiresAt, graceDays, string(in.Status),
		in.MaxUnits, in.MaxUsers, in.StorageQuotaBytes,
		in.EQMSEnabled, in.AIAssistantEnabled, in.FTSEnabled, in.MultiUnitDTEnabled, in.StockEnabled,
		in.ValidatedBy,
	)
	if err != nil {
		return nil, fmt.Errorf("erreur mise à jour abonnement: %w", err)
	}

	_, err = tx.Exec(ctx, `
		UPDATE saas_accounts SET plan_code = $2, status = $3, updated_at = NOW() WHERE id = $1
	`, accountID, string(in.PlanCode), string(in.Status))
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.GetLatestSubscription(ctx, accountID, now)
}

// ListUnits retourne les unités de production (toutes ou filtrées par compte groupe).
func (r *SaaSRepository) ListUnits(ctx context.Context, accountID *uuid.UUID) ([]domain.SaaSUnit, error) {
	query := `
		WITH user_counts AS (
			SELECT organization_id, COUNT(*) AS cnt
			FROM users
			WHERE is_active = TRUE
			GROUP BY organization_id
		)
		SELECT
			o.id, COALESCE(o.saas_account_id, '00000000-0000-0000-0000-000000000000'::uuid),
			o.slug, o.legal_name, COALESCE(o.miph_license_number, ''),
			COALESCE(o.subdomain, o.slug || '.` + DefaultSaaSBaseDomain() + `'), COALESCE(o.custom_domain, ''),
			o.is_active,
			COALESCE(uc.cnt, 0) AS users_count,
			COALESCE(o.storage_used_bytes, 0), COALESCE(o.storage_quota_bytes, 53687091200),
			o.eqms_override, o.ai_assistant_override, o.fts_override,
			COALESCE(o.isolation_mode, 'shared_db'), COALESCE(o.silo_base_url, ''),
			(COALESCE(o.silo_token_hash, '') <> ''), o.silo_last_health_at,
			COALESCE(o.silo_last_status, ''), COALESCE(o.silo_last_version, ''),
			COALESCE(o.silo_remote_users_count, 0), COALESCE(o.silo_remote_storage_bytes, 0),
			o.created_at
		FROM organizations o
		LEFT JOIN user_counts uc ON uc.organization_id = o.id
	`
	var args []any
	if accountID != nil {
		query += ` WHERE o.saas_account_id = $1`
		args = append(args, *accountID)
	}
	query += ` ORDER BY o.created_at DESC`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var units []domain.SaaSUnit
	for rows.Next() {
		var u domain.SaaSUnit
		if err := rows.Scan(
			&u.ID, &u.SaaSAccountID, &u.Slug, &u.LegalName, &u.MIPHLicenseNumber,
			&u.Subdomain, &u.CustomDomain, &u.IsActive, &u.UsersCount,
			&u.StorageUsedBytes, &u.StorageQuotaBytes,
			&u.EQMSOverride, &u.AIAssistantOverride, &u.FTSOverride,
			&u.IsolationMode, &u.SiloBaseURL,
			&u.SiloTokenConfigured, &u.SiloLastHealthAt,
			&u.SiloLastStatus, &u.SiloLastVersion,
			&u.SiloRemoteUsersCount, &u.SiloRemoteStorageBytes,
			&u.CreatedAt,
		); err != nil {
			return nil, err
		}
		units = append(units, u)
	}
	return units, rows.Err()
}

// GetUnitByID récupère une unité spécifique par son identifiant.
func (r *SaaSRepository) GetUnitByID(ctx context.Context, unitID uuid.UUID) (*domain.SaaSUnit, error) {
	var u domain.SaaSUnit
	err := r.pool.QueryRow(ctx, `
		SELECT
			o.id, COALESCE(o.saas_account_id, '00000000-0000-0000-0000-000000000000'::uuid),
			o.slug, o.legal_name, COALESCE(o.miph_license_number, ''),
			COALESCE(o.subdomain, o.slug || '.`+DefaultSaaSBaseDomain()+`'), COALESCE(o.custom_domain, ''),
			o.is_active,
			(SELECT COUNT(*) FROM users u WHERE u.organization_id = o.id AND u.is_active = TRUE) AS users_count,
			COALESCE(o.storage_used_bytes, 0), COALESCE(o.storage_quota_bytes, 53687091200),
			o.eqms_override, o.ai_assistant_override, o.fts_override,
			COALESCE(o.isolation_mode, 'shared_db'), COALESCE(o.silo_base_url, ''),
			(COALESCE(o.silo_token_hash, '') <> ''), o.silo_last_health_at,
			COALESCE(o.silo_last_status, ''), COALESCE(o.silo_last_version, ''),
			COALESCE(o.silo_remote_users_count, 0), COALESCE(o.silo_remote_storage_bytes, 0),
			o.created_at
		FROM organizations o WHERE o.id = $1
	`, unitID).Scan(
		&u.ID, &u.SaaSAccountID, &u.Slug, &u.LegalName, &u.MIPHLicenseNumber,
		&u.Subdomain, &u.CustomDomain, &u.IsActive, &u.UsersCount,
		&u.StorageUsedBytes, &u.StorageQuotaBytes,
		&u.EQMSOverride, &u.AIAssistantOverride, &u.FTSOverride,
		&u.IsolationMode, &u.SiloBaseURL,
		&u.SiloTokenConfigured, &u.SiloLastHealthAt,
		&u.SiloLastStatus, &u.SiloLastVersion,
		&u.SiloRemoteUsersCount, &u.SiloRemoteStorageBytes,
		&u.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// ProvisionUnitInput contient les informations pour provisionner une nouvelle unité en un clic.
type ProvisionUnitInput struct {
	SaaSAccountID     uuid.UUID
	Slug              string
	LegalName         string
	MIPHLicenseNumber string
	Subdomain         string
	CustomDomain      string
	IsolationMode     string
	SiloBaseURL       string
	AdminEmail        string
	AdminFirstName    string
	AdminLastName     string
	AdminPassword     string
}

// ProvisionUnit crée l'organisation, ses paramètres réglementaires et son premier administrateur laboratoire.
func (r *SaaSRepository) ProvisionUnit(ctx context.Context, in ProvisionUnitInput) (*domain.SaaSUnit, error) {
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	subdomain := strings.TrimSpace(in.Subdomain)
	if subdomain == "" {
		subdomain = slug + "." + DefaultSaaSBaseDomain()
	}
	var customDomain *string
	if cd := strings.TrimSpace(in.CustomDomain); cd != "" {
		customDomain = &cd
	}
	isoMode := strings.TrimSpace(in.IsolationMode)
	if isoMode != "dedicated_silo" {
		isoMode = "shared_db"
	}
	siloURL := strings.TrimRight(strings.TrimSpace(in.SiloBaseURL), "/")
	if isoMode == "dedicated_silo" && siloURL == "" {
		siloURL = "https://" + subdomain
	}

	hashedPwd, err := auth.HashPassword(in.AdminPassword, nil)
	if err != nil {
		return nil, fmt.Errorf("erreur hachage mot de passe admin: %w", err)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var unit domain.SaaSUnit
	err = tx.QueryRow(ctx, `
		INSERT INTO organizations (saas_account_id, slug, legal_name, miph_license_number, subdomain, custom_domain, isolation_mode, silo_base_url, is_active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), TRUE)
		RETURNING id, saas_account_id, slug, legal_name, COALESCE(miph_license_number,''), COALESCE(subdomain,''), COALESCE(custom_domain,''), COALESCE(isolation_mode,'shared_db'), COALESCE(silo_base_url,''), is_active, storage_used_bytes, storage_quota_bytes, created_at
	`, in.SaaSAccountID, slug, in.LegalName, in.MIPHLicenseNumber, subdomain, customDomain, isoMode, siloURL).Scan(
		&unit.ID, &unit.SaaSAccountID, &unit.Slug, &unit.LegalName, &unit.MIPHLicenseNumber,
		&unit.Subdomain, &unit.CustomDomain, &unit.IsolationMode, &unit.SiloBaseURL, &unit.IsActive, &unit.StorageUsedBytes, &unit.StorageQuotaBytes, &unit.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erreur provisioning organisation: %w", err)
	}

	// Création du premier admin_laboratoire
	_, err = tx.Exec(ctx, `
		INSERT INTO users (organization_id, email, password_hash, first_name, last_name, role, is_active)
		VALUES ($1, $2, $3, $4, $5, 'admin_laboratoire', TRUE)
	`, unit.ID, strings.ToLower(strings.TrimSpace(in.AdminEmail)), hashedPwd, in.AdminFirstName, in.AdminLastName)
	if err != nil {
		return nil, fmt.Errorf("erreur création admin laboratoire initial: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	unit.UsersCount = 1
	return &unit, nil
}

// UpdateUnitOverrides met à jour le statut, les domaines, le mode d'isolation et les surcharges d'options d'une unité.
func (r *SaaSRepository) UpdateUnitOverrides(ctx context.Context, unitID uuid.UUID, isActive bool, customDomain, isolationMode, siloBaseURL string, eqmsOverride, aiOverride, ftsOverride *bool) error {
	var cd *string
	if strings.TrimSpace(customDomain) != "" {
		v := strings.TrimSpace(customDomain)
		cd = &v
	}
	isoMode := strings.TrimSpace(isolationMode)
	if isoMode != "dedicated_silo" {
		isoMode = "shared_db"
	}
	siloURL := strings.TrimRight(strings.TrimSpace(siloBaseURL), "/")
	_, err := r.pool.Exec(ctx, `
		UPDATE organizations
		SET is_active = $2, custom_domain = $3,
		    isolation_mode = $4, silo_base_url = NULLIF($5, ''),
		    eqms_override = $6, ai_assistant_override = $7, fts_override = $8
		WHERE id = $1
	`, unitID, isActive, cd, isoMode, siloURL, eqmsOverride, aiOverride, ftsOverride)
	return err
}

// SaveSiloTokenHash enregistre le hash SHA-256 du jeton d'appairage Control Plane <-> Silo.
func (r *SaaSRepository) SaveSiloTokenHash(ctx context.Context, unitID uuid.UUID, tokenHash string) error {
	return r.SaveSiloTokenCredentials(ctx, unitID, tokenHash, "")
}

// SaveSiloTokenCredentials enregistre le hash SHA-256 et la copie chiffrée AES-GCM du jeton Silo.
func (r *SaaSRepository) SaveSiloTokenCredentials(ctx context.Context, unitID uuid.UUID, tokenHash, encryptedToken string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE organizations
		SET silo_token_hash = $2,
		    silo_control_token_enc = NULLIF($3, '')
		WHERE id = $1
	`, unitID, tokenHash, encryptedToken)
	return err
}

// GetSiloEncryptedToken retourne le jeton Silo chiffré stocké pour une unité (ou chaîne vide).
func (r *SaaSRepository) GetSiloEncryptedToken(ctx context.Context, unitID uuid.UUID) (string, error) {
	var enc string
	err := r.pool.QueryRow(ctx, `SELECT COALESCE(silo_control_token_enc, '') FROM organizations WHERE id = $1`, unitID).Scan(&enc)
	return enc, err
}

// EnsureDedicatedSiloConfig bascule l'unité en mode dedicated_silo avec son URL par défaut si non définie.
func (r *SaaSRepository) EnsureDedicatedSiloConfig(ctx context.Context, unitID uuid.UUID, siloBaseURL string) error {
	cleanURL := strings.TrimRight(strings.TrimSpace(siloBaseURL), "/")
	_, err := r.pool.Exec(ctx, `
		UPDATE organizations
		SET isolation_mode = 'dedicated_silo',
		    silo_base_url = COALESCE(NULLIF(silo_base_url, ''), NULLIF($2, ''))
		WHERE id = $1
	`, unitID, cleanURL)
	return err
}

// UpdateSiloHealth enregistre le résultat du dernier contrôle /health sur un silo.
func (r *SaaSRepository) UpdateSiloHealth(ctx context.Context, unitID uuid.UUID, status, version string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE organizations
		SET silo_last_health_at = NOW(), silo_last_status = $2, silo_last_version = NULLIF($3, '')
		WHERE id = $1
	`, unitID, status, version)
	return err
}

// UpdateSiloMetrics persiste les métriques distantes remontées par le connecteur Silo.
func (r *SaaSRepository) UpdateSiloMetrics(ctx context.Context, unitID uuid.UUID, usersCount int, storageBytes int64, version string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE organizations
		SET silo_last_health_at = NOW(), silo_last_status = 'UP',
		    silo_last_version = NULLIF($4, ''),
		    silo_remote_users_count = $2, silo_remote_storage_bytes = $3
		WHERE id = $1
	`, unitID, usersCount, storageBytes, version)
	return err
}

// GetLocalSiloMetrics retourne la télémétrie locale de l'instance (exécuté côté Silo).
func (r *SaaSRepository) GetLocalSiloMetrics(ctx context.Context, binaryVersion string) (*domain.SiloMetricsPayload, error) {
	var m domain.SiloMetricsPayload
	m.Version = binaryVersion
	err := r.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM users WHERE is_active = TRUE),
			COALESCE((SELECT SUM(storage_used_bytes) FROM organizations), 0)
	`).Scan(&m.ActiveUsersCount, &m.StorageUsedBytes)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// ApplyLocalSiloPolicy applique les mises à jour d'abonnement/flags poussées par le Control Plane vers la base locale du Silo.
func (r *SaaSRepository) ApplyLocalSiloPolicy(ctx context.Context, p domain.SiloSyncPolicyPayload) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Met à jour toutes les organisations locales du Silo (en mode Silo il n'y en a qu'une principale)
	_, err = tx.Exec(ctx, `
		UPDATE organizations
		SET eqms_override = $1, ai_assistant_override = $2, fts_override = $3,
		    storage_quota_bytes = CASE WHEN $4::bigint > 0 THEN $4::bigint ELSE storage_quota_bytes END,
		    is_active = ($5::text <> 'suspended')
	`, p.EQMSEnabled, p.AIAssistantEnabled, p.FTSEnabled, p.StorageQuotaBytes, p.Status)
	if err != nil {
		return err
	}

	// Met à jour l'abonnement local et le compte SaaS local si présents
	_, err = tx.Exec(ctx, `
		UPDATE subscriptions
		SET status = $1, eqms_enabled = $2, ai_assistant_enabled = $3, fts_enabled = $4,
		    max_users = CASE WHEN $5::int > 0 THEN $5::int ELSE max_users END,
		    storage_quota_bytes = CASE WHEN $6::bigint > 0 THEN $6::bigint ELSE storage_quota_bytes END,
		    updated_at = NOW()
	`, p.Status, p.EQMSEnabled, p.AIAssistantEnabled, p.FTSEnabled, p.MaxUsers, p.StorageQuotaBytes)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `UPDATE saas_accounts SET status = $1, updated_at = NOW()`, p.Status)
	if err != nil {
		return err
	}

	if len(p.Users) > 0 {
		var targetOrgID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM organizations ORDER BY created_at ASC LIMIT 1`).Scan(&targetOrgID); err == nil {
			for _, u := range p.Users {
				email := strings.ToLower(strings.TrimSpace(u.Email))
				if email == "" || strings.TrimSpace(u.PasswordHash) == "" || u.Role == "super_admin_editeur" {
					continue
				}
				_, err = tx.Exec(ctx, `
					INSERT INTO users (organization_id, email, password_hash, first_name, last_name, role, is_active)
					VALUES ($1, $2, $3, $4, $5, $6, $7)
					ON CONFLICT ON CONSTRAINT uq_org_email DO UPDATE
					SET password_hash = EXCLUDED.password_hash,
					    first_name = EXCLUDED.first_name,
					    last_name = EXCLUDED.last_name,
					    role = EXCLUDED.role,
					    is_active = EXCLUDED.is_active,
					    updated_at = NOW()
				`, targetOrgID, email, u.PasswordHash, u.FirstName, u.LastName, u.Role, u.IsActive)
				if err != nil {
					return err
				}
			}
		}
	}

	return tx.Commit(ctx)
}

// ListUnitUsersForSiloSync retourne les utilisateurs d'une unité (hors super_admin_editeur) pour synchronisation vers un Silo dédié.
func (r *SaaSRepository) ListUnitUsersForSiloSync(ctx context.Context, orgID uuid.UUID) ([]domain.SiloSyncUser, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT email, password_hash, first_name, last_name, role, is_active
		FROM users
		WHERE organization_id = $1 AND role <> 'super_admin_editeur'
		ORDER BY created_at ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []domain.SiloSyncUser
	for rows.Next() {
		var u domain.SiloSyncUser
		if err := rows.Scan(&u.Email, &u.PasswordHash, &u.FirstName, &u.LastName, &u.Role, &u.IsActive); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// FindUnitAdminForReset localise l'utilisateur cible d'une unité (hors super_admin_editeur) pour réinitialisation du mot de passe.
func (r *SaaSRepository) FindUnitAdminForReset(ctx context.Context, unitID uuid.UUID, targetEmail string) (uuid.UUID, string, string, error) {
	var (
		userID uuid.UUID
		email  string
		role   string
	)
	cleanEmail := strings.ToLower(strings.TrimSpace(targetEmail))
	var err error
	if cleanEmail != "" {
		err = r.pool.QueryRow(ctx, `
			SELECT id, email, role
			FROM users
			WHERE organization_id = $1 AND LOWER(email) = $2 AND role <> 'super_admin_editeur'
			LIMIT 1
		`, unitID, cleanEmail).Scan(&userID, &email, &role)
	} else {
		err = r.pool.QueryRow(ctx, `
			SELECT id, email, role
			FROM users
			WHERE organization_id = $1 AND role <> 'super_admin_editeur'
			ORDER BY is_active DESC, (role = 'admin_lab') DESC, (role = 'directeur_technique') DESC, created_at ASC
			LIMIT 1
		`, unitID).Scan(&userID, &email, &role)
	}
	return userID, email, role, err
}

// ResetUserPasswordAndRevokeSessions met à jour le hash Argon2id de l'utilisateur et révoque ses sessions actives.
func (r *SaaSRepository) ResetUserPasswordAndRevokeSessions(ctx context.Context, unitID, userID uuid.UUID, passwordHash string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE users
		SET password_hash = $3, updated_at = NOW()
		WHERE id = $1 AND organization_id = $2
	`, userID, unitID, passwordHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("utilisateur introuvable dans cette unité")
	}

	if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// GetTenantStatusAndFeatures retourne l'état effectif de l'abonnement et les feature flags résolus pour une organisation.
func (r *SaaSRepository) GetTenantStatusAndFeatures(ctx context.Context, orgID uuid.UUID) (domain.SubscriptionStatus, domain.TenantFeatures, *domain.Subscription, error) {
	var (
		accountID *uuid.UUID
		eqmsOver  *bool
		aiOver    *bool
		ftsOver   *bool
		stockOver *bool
	)
	err := r.pool.QueryRow(ctx, `
		SELECT saas_account_id, eqms_override, ai_assistant_override, fts_override, stock_override
		FROM organizations WHERE id = $1
	`, orgID).Scan(&accountID, &eqmsOver, &aiOver, &ftsOver, &stockOver)
	if err != nil {
		return domain.SubStatusActive, domain.TenantFeatures{EQMSEnabled: true, FTSEnabled: true, StockEnabled: strings.EqualFold(strings.TrimSpace(os.Getenv("ENABLE_STOCK_MODULE")), "true")}, nil, err
	}

	// Valeurs par défaut : stock_enabled est strictement optionnel (false par défaut, ou ENABLE_STOCK_MODULE=true en On-Premise)
	features := domain.TenantFeatures{
		EQMSEnabled:        true,
		AIAssistantEnabled: true,
		FTSEnabled:         true,
		MultiUnitDTEnabled: false,
		StockEnabled:       strings.EqualFold(strings.TrimSpace(os.Getenv("ENABLE_STOCK_MODULE")), "true"),
	}
	var sub *domain.Subscription
	status := domain.SubStatusActive

	if accountID != nil {
		sub, err = r.GetLatestSubscription(ctx, *accountID, time.Now().UTC())
		if err == nil && sub != nil {
			status = sub.EffectiveStatus
			features.EQMSEnabled = sub.EQMSEnabled
			features.AIAssistantEnabled = sub.AIAssistantEnabled
			features.FTSEnabled = sub.FTSEnabled
			features.MultiUnitDTEnabled = sub.MultiUnitDTEnabled
			features.StockEnabled = sub.StockEnabled
		}
	}
	if eqmsOver != nil {
		features.EQMSEnabled = *eqmsOver
	}
	if aiOver != nil {
		features.AIAssistantEnabled = *aiOver
	}
	if ftsOver != nil {
		features.FTSEnabled = *ftsOver
	}
	if stockOver != nil {
		features.StockEnabled = *stockOver
	}
	return status, features, sub, nil
}

// ListInvoices retourne les factures DZD (toutes pour Super-Admin, ou filtrées par saas_account_id).
func (r *SaaSRepository) ListInvoices(ctx context.Context, accountID *uuid.UUID) ([]domain.SubscriptionInvoice, error) {
	query := `
		SELECT
			i.id, i.saas_account_id, a.group_name, i.subscription_id,
			i.invoice_number, i.period_label, i.period_months, i.amount_dzd, i.status,
			COALESCE(i.payment_reference,''), COALESCE(i.proof_filename,''), COALESCE(i.proof_mime_type,''),
			i.proof_uploaded_at, i.reviewed_at, COALESCE(i.rejection_reason,''), i.paid_at, i.created_at
		FROM subscription_invoices i
		JOIN saas_accounts a ON a.id = i.saas_account_id
	`
	var args []any
	if accountID != nil {
		query += ` WHERE i.saas_account_id = $1`
		args = append(args, *accountID)
	}
	query += ` ORDER BY i.created_at DESC`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.SubscriptionInvoice
	for rows.Next() {
		var inv domain.SubscriptionInvoice
		if err := rows.Scan(
			&inv.ID, &inv.SaaSAccountID, &inv.GroupName, &inv.SubscriptionID,
			&inv.InvoiceNumber, &inv.PeriodLabel, &inv.PeriodMonths, &inv.AmountDZD, &inv.Status,
			&inv.PaymentReference, &inv.ProofFilename, &inv.ProofMimeType,
			&inv.ProofUploadedAt, &inv.ReviewedAt, &inv.RejectionReason, &inv.PaidAt, &inv.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, inv)
	}
	return list, rows.Err()
}

// CreateInvoice crée une nouvelle facture DZD en attente de paiement.
func (r *SaaSRepository) CreateInvoice(ctx context.Context, accountID uuid.UUID, periodLabel string, periodMonths int, amountDZD int64) (*domain.SubscriptionInvoice, error) {
	if periodMonths <= 0 {
		periodMonths = 12
	}
	now := time.Now().UTC()
	invNum := fmt.Sprintf("FAC-%s-%04d", now.Format("20060102"), now.UnixNano()%10000)

	var inv domain.SubscriptionInvoice
	err := r.pool.QueryRow(ctx, `
		INSERT INTO subscription_invoices (saas_account_id, invoice_number, period_label, period_months, amount_dzd, status)
		VALUES ($1, $2, $3, $4, $5, 'pending_payment')
		RETURNING id, saas_account_id, invoice_number, period_label, period_months, amount_dzd, status, created_at
	`, accountID, invNum, periodLabel, periodMonths, amountDZD).Scan(
		&inv.ID, &inv.SaaSAccountID, &inv.InvoiceNumber, &inv.PeriodLabel,
		&inv.PeriodMonths, &inv.AmountDZD, &inv.Status, &inv.CreatedAt,
	)
	return &inv, err
}

// GetAccountIDByOrgID retrouve le saas_account_id associé à une organisation.
func (r *SaaSRepository) GetAccountIDByOrgID(ctx context.Context, orgID uuid.UUID) (*uuid.UUID, error) {
	var accID *uuid.UUID
	err := r.pool.QueryRow(ctx, `SELECT saas_account_id FROM organizations WHERE id = $1`, orgID).Scan(&accID)
	return accID, err
}

// AttachPaymentProof enregistre la preuve de paiement téléversée par le client et notifie l'éditeur.
func (r *SaaSRepository) AttachPaymentProof(ctx context.Context, invoiceID, accountID, orgID, userID uuid.UUID, payRef, storagePath, filename, mimeType string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE subscription_invoices
		SET status = 'proof_uploaded',
		    payment_reference = $3,
		    proof_storage_path = $4,
		    proof_filename = $5,
		    proof_mime_type = $6,
		    proof_uploaded_at = NOW(),
		    proof_uploaded_by = $7,
		    rejection_reason = NULL
		WHERE id = $1 AND saas_account_id = $2
	`, invoiceID, accountID, payRef, storagePath, filename, mimeType, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("facture introuvable pour ce compte")
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO saas_notifications_relances (saas_account_id, organization_id, direction, category, title, message, created_by)
		VALUES ($1, $2, 'client_to_editor', 'payment_proof', 'Preuve de paiement téléversée', $3, $4)
	`, accountID, orgID, fmt.Sprintf("Le client a téléversé un justificatif (%s) pour la facture %s.", payRef, filename), userID)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// GetInvoiceProofInfo retourne le chemin CAS et les métadonnées de preuve d'une facture.
func (r *SaaSRepository) GetInvoiceProofInfo(ctx context.Context, invoiceID uuid.UUID) (accountID uuid.UUID, storagePath, filename, mimeType string, err error) {
	err = r.pool.QueryRow(ctx, `
		SELECT saas_account_id, COALESCE(proof_storage_path,''), COALESCE(proof_filename,''), COALESCE(proof_mime_type,'')
		FROM subscription_invoices WHERE id = $1
	`, invoiceID).Scan(&accountID, &storagePath, &filename, &mimeType)
	return
}

// GetInvoiceForRender retourne une facture enrichie avec le nom du groupe et l'email de facturation.
func (r *SaaSRepository) GetInvoiceForRender(ctx context.Context, invoiceID uuid.UUID) (*domain.SubscriptionInvoice, string, string, error) {
	var (
		inv         domain.SubscriptionInvoice
		contractRef string
		billingMail string
	)
	err := r.pool.QueryRow(ctx, `
		SELECT
			i.id, i.saas_account_id, a.group_name, COALESCE(a.contract_ref,''), COALESCE(a.billing_email,''),
			i.invoice_number, i.period_label, i.period_months, i.amount_dzd, i.status,
			COALESCE(i.payment_reference,''), i.paid_at, i.created_at
		FROM subscription_invoices i
		JOIN saas_accounts a ON a.id = i.saas_account_id
		WHERE i.id = $1
	`, invoiceID).Scan(
		&inv.ID, &inv.SaaSAccountID, &inv.GroupName, &contractRef, &billingMail,
		&inv.InvoiceNumber, &inv.PeriodLabel, &inv.PeriodMonths, &inv.AmountDZD, &inv.Status,
		&inv.PaymentReference, &inv.PaidAt, &inv.CreatedAt,
	)
	if err != nil {
		return nil, "", "", err
	}
	return &inv, contractRef, billingMail, nil
}

// ReviewPaymentProof valide ou rejette une preuve de paiement ; en cas d'acceptation, prolonge l'abonnement.
func (r *SaaSRepository) ReviewPaymentProof(ctx context.Context, invoiceID, reviewerID uuid.UUID, accept bool, rejectionReason string) (*domain.SubscriptionInvoice, string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		accountID    uuid.UUID
		periodMonths int
		invNum       string
		billingEmail string
	)
	err = tx.QueryRow(ctx, `
		SELECT i.saas_account_id, i.period_months, i.invoice_number, COALESCE(a.billing_email,'')
		FROM subscription_invoices i
		JOIN saas_accounts a ON a.id = i.saas_account_id
		WHERE i.id = $1
	`, invoiceID).Scan(&accountID, &periodMonths, &invNum, &billingEmail)
	if err != nil {
		return nil, "", fmt.Errorf("facture introuvable: %w", err)
	}

	if accept {
		_, err = tx.Exec(ctx, `
			UPDATE subscription_invoices
			SET status = 'paid', reviewed_by = $2, reviewed_at = NOW(), paid_at = NOW(), rejection_reason = NULL
			WHERE id = $1
		`, invoiceID, reviewerID)
		if err != nil {
			return nil, "", err
		}
		if periodMonths <= 0 {
			periodMonths = 12
		}
		_, err = tx.Exec(ctx, `
			UPDATE subscriptions
			SET status = 'active',
			    expires_at = GREATEST(expires_at, NOW()) + ($2 || ' months')::interval,
			    validated_by = $3,
			    validated_at = NOW(),
			    updated_at = NOW()
			WHERE id = (SELECT id FROM subscriptions WHERE saas_account_id = $1 ORDER BY created_at DESC LIMIT 1)
		`, accountID, fmt.Sprintf("%d", periodMonths), reviewerID)
		if err != nil {
			return nil, "", err
		}
		_, err = tx.Exec(ctx, `UPDATE saas_accounts SET status = 'active', updated_at = NOW() WHERE id = $1`, accountID)
		if err != nil {
			return nil, "", err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO saas_notifications_relances (saas_account_id, direction, category, title, message, created_by)
			VALUES ($1, 'editor_to_client', 'payment_proof', $2, $3, $4)
		`, accountID, fmt.Sprintf("Paiement validé — Facture %s", invNum),
			fmt.Sprintf("Votre paiement pour la facture %s a été validé. Votre abonnement a été prolongé de %d mois et votre facture acquittée est disponible.", invNum, periodMonths),
			reviewerID)
		if err != nil {
			return nil, "", err
		}
	} else {
		_, err = tx.Exec(ctx, `
			UPDATE subscription_invoices
			SET status = 'rejected', reviewed_by = $2, reviewed_at = NOW(), rejection_reason = $3
			WHERE id = $1
		`, invoiceID, reviewerID, rejectionReason)
		if err != nil {
			return nil, "", err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO saas_notifications_relances (saas_account_id, direction, category, title, message, created_by)
			VALUES ($1, 'editor_to_client', 'payment_proof', $2, $3, $4)
		`, accountID, fmt.Sprintf("Justificatif refusé — Facture %s", invNum),
			fmt.Sprintf("Le justificatif pour la facture %s a été refusé : %s", invNum, rejectionReason),
			reviewerID)
		if err != nil {
			return nil, "", err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, "", err
	}
	inv, _, _, err := r.GetInvoiceForRender(ctx, invoiceID)
	return inv, billingEmail, err
}

// CreateNotificationOrRelance enregistre une relance éditeur ou une demande client.
func (r *SaaSRepository) CreateNotificationOrRelance(ctx context.Context, n domain.SaaSNotification, createdBy uuid.UUID) (*domain.SaaSNotification, error) {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO saas_notifications_relances (
			saas_account_id, organization_id, direction, category, title, message, requested_feature, sent_via_email, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, created_at
	`, n.SaaSAccountID, n.OrganizationID, n.Direction, n.Category, n.Title, n.Message, n.RequestedFeature, n.SentViaEmail, createdBy).Scan(&n.ID, &n.CreatedAt)
	return &n, err
}

// ListNotifications retourne les notifications selon la direction (editor_to_client ou client_to_editor).
func (r *SaaSRepository) ListNotifications(ctx context.Context, direction string, accountID, orgID *uuid.UUID) ([]domain.SaaSNotification, error) {
	query := `
		SELECT
			n.id, n.saas_account_id, n.organization_id, COALESCE(a.group_name,''),
			n.direction, n.category, n.title, n.message, COALESCE(n.requested_feature,''),
			n.sent_via_email, n.is_read, n.created_at
		FROM saas_notifications_relances n
		LEFT JOIN saas_accounts a ON a.id = n.saas_account_id
		WHERE n.direction = $1
	`
	args := []any{direction}
	if accountID != nil {
		args = append(args, *accountID)
		query += fmt.Sprintf(` AND (n.saas_account_id = $%d OR n.organization_id = $%d)`, len(args), len(args))
	} else if orgID != nil {
		args = append(args, *orgID)
		query += fmt.Sprintf(` AND (n.organization_id = $%d OR n.saas_account_id = (SELECT saas_account_id FROM organizations WHERE id = $%d))`, len(args), len(args))
	}
	query += ` ORDER BY n.created_at DESC LIMIT 50`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.SaaSNotification
	for rows.Next() {
		var item domain.SaaSNotification
		if err := rows.Scan(
			&item.ID, &item.SaaSAccountID, &item.OrganizationID, &item.GroupName,
			&item.Direction, &item.Category, &item.Title, &item.Message, &item.RequestedFeature,
			&item.SentViaEmail, &item.IsRead, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

// GetDashboardKPIs calcule les KPIs synthétiques et la liste des alertes exploitables pour la Console Super-Admin.
func (r *SaaSRepository) GetDashboardKPIs(ctx context.Context) (*domain.SuperAdminDashboardKPIs, error) {
	accounts, err := r.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}

	kpis := &domain.SuperAdminDashboardKPIs{
		TotalAccounts: len(accounts),
	}

	for _, acc := range accounts {
		kpis.TotalUnits += acc.UnitsCount
		if acc.Subscription == nil {
			continue
		}
		sub := acc.Subscription
		switch sub.EffectiveStatus {
		case domain.SubStatusActive:
			kpis.ActiveSubscriptions++
			kpis.AnnualContractDZD += sub.AmountDZD
		case domain.SubStatusGracePeriod:
			kpis.GracePeriodCount++
			kpis.Alerts = append(kpis.Alerts, domain.TenantAlertItem{
				SaaSAccountID: acc.ID,
				GroupName:     acc.GroupName,
				BillingEmail:  acc.BillingEmail,
				AlertType:     "grace_period",
				Severity:      "critical",
				Message:       fmt.Sprintf("Période de grâce active (expiré depuis %d j)", -sub.DaysRemaining),
				DaysRemaining: sub.DaysRemaining,
			})
		case domain.SubStatusReadOnlyExpired:
			kpis.ExpiredReadOnly++
			kpis.Alerts = append(kpis.Alerts, domain.TenantAlertItem{
				SaaSAccountID: acc.ID,
				GroupName:     acc.GroupName,
				BillingEmail:  acc.BillingEmail,
				AlertType:     "expired_readonly",
				Severity:      "critical",
				Message:       "Abonnement expiré — Mode lecture seule GxP actif",
				DaysRemaining: sub.DaysRemaining,
			})
		}

		if sub.EffectiveStatus == domain.SubStatusActive && sub.DaysRemaining <= 30 {
			kpis.ExpiringSoonCount++
			sev := "warning"
			if sub.DaysRemaining <= 7 {
				sev = "critical"
			}
			kpis.Alerts = append(kpis.Alerts, domain.TenantAlertItem{
				SaaSAccountID: acc.ID,
				GroupName:     acc.GroupName,
				BillingEmail:  acc.BillingEmail,
				AlertType:     "expiring_soon",
				Severity:      sev,
				Message:       fmt.Sprintf("Échéance abonnement dans %d jours", sub.DaysRemaining),
				DaysRemaining: sub.DaysRemaining,
			})
		}

		if sub.StorageQuotaBytes > 0 {
			pct := int((acc.StorageUsed * 100) / sub.StorageQuotaBytes)
			if pct >= 80 {
				kpis.QuotaAlertCount++
				alertType, sev := "quota_80", "warning"
				if pct >= 100 {
					alertType, sev = "quota_100", "critical"
				}
				kpis.Alerts = append(kpis.Alerts, domain.TenantAlertItem{
					SaaSAccountID: acc.ID,
					GroupName:     acc.GroupName,
					BillingEmail:  acc.BillingEmail,
					AlertType:     alertType,
					Severity:      sev,
					Message:       fmt.Sprintf("Stockage CAS à %d%% du quota", pct),
					UsagePercent:  pct,
				})
			}
		}
	}

	_ = r.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM subscription_invoices WHERE status = 'proof_uploaded'),
			(SELECT COUNT(*) FROM saas_notifications_relances WHERE direction = 'client_to_editor' AND is_read = FALSE),
			(SELECT COUNT(*) FROM public_leads WHERE COALESCE(status, 'new') = 'new')
	`).Scan(&kpis.PendingProofsCount, &kpis.UnreadRequestsCount, &kpis.NewLeadsCount)

	return kpis, nil
}

// ListDTGroupeUnits retourne toutes les unités accessibles au DT Groupe avec ses KPIs critiques.
func (r *SaaSRepository) ListDTGroupeUnits(ctx context.Context, userID, currentOrgID uuid.UUID) ([]domain.DTGroupeUnitSummary, error) {
	query := `
		SELECT
			o.id, o.slug, o.legal_name, COALESCE(o.miph_license_number, ''),
			(SELECT COUNT(*) FROM dossiers d WHERE d.organization_id = o.id AND d.status NOT IN ('approuve','archive')) AS open_dossiers,
			(SELECT COUNT(*) FROM dm_materiovigilance mv WHERE mv.organization_id = o.id AND mv.status <> 'cloture') AS pending_mv,
			(SELECT COUNT(*) FROM ged_documents g WHERE g.organization_id = o.id AND g.status = 'en_approbation_dt') AS pending_ged
		FROM organizations o
		WHERE o.is_active = TRUE
		  AND (o.id = (SELECT organization_id FROM users WHERE id = $1)
		       OR EXISTS (SELECT 1 FROM dt_groupe_unit_access a WHERE a.user_id = $1 AND a.organization_id = o.id))
		ORDER BY o.legal_name ASC
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var units []domain.DTGroupeUnitSummary
	for rows.Next() {
		var u domain.DTGroupeUnitSummary
		if err := rows.Scan(&u.OrganizationID, &u.Slug, &u.LegalName, &u.MIPHLicenseNumber, &u.OpenDossiers, &u.PendingMVAlerts, &u.PendingGEDSigns); err != nil {
			return nil, err
		}
		u.IsCurrent = (u.OrganizationID == currentOrgID)
		units = append(units, u)
	}
	return units, rows.Err()
}

// GrantDTGroupeAccess accorde à un directeur_technique l'accès multi-unités sur une organisation.
func (r *SaaSRepository) GrantDTGroupeAccess(ctx context.Context, userID, orgID, grantedBy uuid.UUID) error {
	var role string
	if err := r.pool.QueryRow(ctx, `SELECT role FROM users WHERE id = $1`, userID).Scan(&role); err != nil {
		return fmt.Errorf("utilisateur introuvable: %w", err)
	}
	if role != string(domain.RoleDirecteurTechnique) {
		return fmt.Errorf("l'habilitation DT Groupe est strictement réservée au rôle directeur_technique")
	}
	_, err := r.pool.Exec(ctx, `
		INSERT INTO dt_groupe_unit_access (user_id, organization_id, granted_by)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, organization_id) DO NOTHING
	`, userID, orgID, grantedBy)
	return err
}

// HasDTGroupeAccess vérifie si un utilisateur peut basculer vers targetOrgID.
func (r *SaaSRepository) HasDTGroupeAccess(ctx context.Context, userID, targetOrgID uuid.UUID) (bool, error) {
	var allowed bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM users u WHERE u.id = $1 AND u.role = 'directeur_technique' AND (
				u.organization_id = $2
				OR EXISTS (SELECT 1 FROM dt_groupe_unit_access a WHERE a.user_id = $1 AND a.organization_id = $2)
			)
		)
	`, userID, targetOrgID).Scan(&allowed)
	return allowed, err
}

// SwitchSessionUnit met à jour l'organisation active de la session courante.
func (r *SaaSRepository) SwitchSessionUnit(ctx context.Context, sessionID, targetOrgID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `UPDATE sessions SET active_organization_id = $2 WHERE id = $1`, sessionID, targetOrgID)
	return err
}

// ListDTUsersByAccount retourne les utilisateurs directeur_technique d'un compte groupe pour gestion des accès multi-unités.
func (r *SaaSRepository) ListDTUsersByAccount(ctx context.Context, accountID uuid.UUID) ([]map[string]any, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.id, u.email, u.first_name, u.last_name, u.organization_id, o.legal_name,
		       COALESCE((SELECT ARRAY_AGG(a.organization_id::text) FROM dt_groupe_unit_access a WHERE a.user_id = u.id), '{}')
		FROM users u
		JOIN organizations o ON o.id = u.organization_id
		WHERE o.saas_account_id = $1 AND u.role = 'directeur_technique' AND u.is_active = TRUE
		ORDER BY u.last_name, u.first_name
	`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []map[string]any
	for rows.Next() {
		var id, orgID uuid.UUID
		var email, first, last, orgName string
		var granted []string
		if err := rows.Scan(&id, &email, &first, &last, &orgID, &orgName, &granted); err != nil {
			return nil, err
		}
		result = append(result, map[string]any{
			"id":                id,
			"email":             email,
			"first_name":        first,
			"last_name":         last,
			"organization_id":   orgID,
			"organization_name": orgName,
			"granted_units":     granted,
		})
	}
	return result, rows.Err()
}

// ListPublicLeads retourne les leads issus de la vitrine pour la Console Super-Admin.
func (r *SaaSRepository) ListPublicLeads(ctx context.Context) ([]map[string]any, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, lead_type, full_name, email, COALESCE(organization_name,''), COALESCE(role_title,''),
		       COALESCE(phone,''), COALESCE(deployment_interest,''), COALESCE(requested_plan,''),
		       COALESCE(requested_billing_cycle,''), COALESCE(requested_options,'{}'::jsonb),
		       COALESCE(message,''), COALESCE(status,'new'),
		       COALESCE(quote_number,''), COALESCE(quote_amount_dzd,0), COALESCE(quote_valid_days,30),
		       COALESCE(quote_notes,''), quote_sent_at, quote_accepted_at, created_at
		FROM public_leads
		ORDER BY created_at DESC
		LIMIT 100
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var leads []map[string]any
	for rows.Next() {
		var id uuid.UUID
		var ltype, name, email, company, roleTitle, phone, mode, reqPlan, reqCycle, msg, status string
		var quoteNum, quoteNotes string
		var quoteAmount int64
		var quoteValidDays int
		var quoteSentAt, quoteAcceptedAt *time.Time
		var reqOpts map[string]any
		var createdAt time.Time
		if err := rows.Scan(
			&id, &ltype, &name, &email, &company, &roleTitle, &phone, &mode,
			&reqPlan, &reqCycle, &reqOpts, &msg, &status,
			&quoteNum, &quoteAmount, &quoteValidDays, &quoteNotes, &quoteSentAt, &quoteAcceptedAt,
			&createdAt,
		); err != nil {
			return nil, err
		}
		leads = append(leads, map[string]any{
			"id":                      id,
			"lead_type":               ltype,
			"full_name":               name,
			"email":                   email,
			"company_name":            company,
			"role_title":              roleTitle,
			"phone":                   phone,
			"deployment_mode":         mode,
			"requested_plan":          reqPlan,
			"requested_billing_cycle": reqCycle,
			"requested_options":       reqOpts,
			"message":                 msg,
			"status":                  status,
			"quote_number":            quoteNum,
			"quote_amount_dzd":        quoteAmount,
			"quote_valid_days":        quoteValidDays,
			"quote_notes":             quoteNotes,
			"quote_sent_at":           quoteSentAt,
			"quote_accepted_at":       quoteAcceptedAt,
			"created_at":              createdAt,
		})
	}
	return leads, rows.Err()
}

// GetPublicLeadByID récupère un lead vitrine complet pour émission/rendu de devis.
func (r *SaaSRepository) GetPublicLeadByID(ctx context.Context, leadID uuid.UUID) (map[string]any, error) {
	var id uuid.UUID
	var ltype, name, email, company, roleTitle, phone, mode, reqPlan, reqCycle, msg, status string
	var quoteNum, quoteNotes string
	var quoteAmount int64
	var quoteValidDays int
	var quoteSentAt, quoteAcceptedAt *time.Time
	var reqOpts map[string]any
	var createdAt time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT id, lead_type, full_name, email, COALESCE(organization_name,''), COALESCE(role_title,''),
		       COALESCE(phone,''), COALESCE(deployment_interest,''), COALESCE(requested_plan,''),
		       COALESCE(requested_billing_cycle,''), COALESCE(requested_options,'{}'::jsonb),
		       COALESCE(message,''), COALESCE(status,'new'),
		       COALESCE(quote_number,''), COALESCE(quote_amount_dzd,0), COALESCE(quote_valid_days,30),
		       COALESCE(quote_notes,''), quote_sent_at, quote_accepted_at, created_at
		FROM public_leads WHERE id = $1
	`, leadID).Scan(
		&id, &ltype, &name, &email, &company, &roleTitle, &phone, &mode,
		&reqPlan, &reqCycle, &reqOpts, &msg, &status,
		&quoteNum, &quoteAmount, &quoteValidDays, &quoteNotes, &quoteSentAt, &quoteAcceptedAt,
		&createdAt,
	)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":                      id,
		"lead_type":               ltype,
		"full_name":               name,
		"email":                   email,
		"company_name":            company,
		"role_title":              roleTitle,
		"phone":                   phone,
		"deployment_mode":         mode,
		"requested_plan":          reqPlan,
		"requested_billing_cycle": reqCycle,
		"requested_options":       reqOpts,
		"message":                 msg,
		"status":                  status,
		"quote_number":            quoteNum,
		"quote_amount_dzd":        quoteAmount,
		"quote_valid_days":        quoteValidDays,
		"quote_notes":             quoteNotes,
		"quote_sent_at":           quoteSentAt,
		"quote_accepted_at":       quoteAcceptedAt,
		"created_at":              createdAt,
	}, nil
}

// IssueLeadQuote enregistre un Devis / Proforma DZD sur un lead et le passe au statut quote_sent.
func (r *SaaSRepository) IssueLeadQuote(ctx context.Context, leadID uuid.UUID, amountDZD int64, validDays int, notes string) (string, error) {
	if validDays <= 0 {
		validDays = 30
	}
	quoteNum := fmt.Sprintf("DEV-%d-%s", time.Now().UTC().Year(), strings.ToUpper(leadID.String()[:6]))
	_, err := r.pool.Exec(ctx, `
		UPDATE public_leads
		SET quote_number = CASE WHEN COALESCE(quote_number,'') = '' THEN $2 ELSE quote_number END,
		    quote_amount_dzd = $3,
		    quote_valid_days = $4,
		    quote_notes = $5,
		    quote_sent_at = NOW(),
		    status = 'quote_sent'
		WHERE id = $1
	`, leadID, quoteNum, amountDZD, validDays, strings.TrimSpace(notes))
	if err != nil {
		return "", err
	}
	var savedNum string
	_ = r.pool.QueryRow(ctx, `SELECT COALESCE(quote_number,'') FROM public_leads WHERE id = $1`, leadID).Scan(&savedNum)
	if savedNum != "" {
		quoteNum = savedNum
	}
	return quoteNum, nil
}

// UpdatePublicLeadStatus met à jour le statut d'un lead vitrine.
func (r *SaaSRepository) UpdatePublicLeadStatus(ctx context.Context, leadID uuid.UUID, status string) error {
	if status == "quote_accepted" {
		_, err := r.pool.Exec(ctx, `
			UPDATE public_leads
			SET status = $2, quote_accepted_at = COALESCE(quote_accepted_at, NOW())
			WHERE id = $1
		`, leadID, status)
		return err
	}
	_, err := r.pool.Exec(ctx, `UPDATE public_leads SET status = $2 WHERE id = $1`, leadID, status)
	return err
}

// ResolveOrganizationByHost résout une organisation par sous-domaine ou domaine personnalisé.
func (r *SaaSRepository) ResolveOrganizationByHost(ctx context.Context, host string) (*uuid.UUID, string, error) {
	cleanHost := strings.ToLower(strings.TrimSpace(strings.Split(host, ":")[0]))
	if cleanHost == "" || cleanHost == "localhost" || cleanHost == "127.0.0.1" {
		return nil, "", nil
	}
	var id uuid.UUID
	var legalName string
	err := r.pool.QueryRow(ctx, `
		SELECT id, legal_name FROM organizations
		WHERE (LOWER(subdomain) = $1 OR LOWER(custom_domain) = $1) AND is_active = TRUE
		LIMIT 1
	`, cleanHost).Scan(&id, &legalName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", nil
		}
		return nil, "", err
	}
	return &id, legalName, nil
}

// OnboardingStep représente une étape de l'assistant de démarrage client in-app.
type OnboardingStep struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Completed   bool   `json:"completed"`
}

// TenantOnboardingStatus représente la progression d'onboarding d'un nouveau laboratoire.
type TenantOnboardingStatus struct {
	CompletedCount int              `json:"completed_count"`
	TotalCount     int              `json:"total_count"`
	AllDone        bool             `json:"all_done"`
	Steps          []OnboardingStep `json:"steps"`
}

// GetTenantOnboardingStatus calcule dynamiquement l'avancement des 5 étapes GxP de mise en service (Jalon 3.11).
func (r *SaaSRepository) GetTenantOnboardingStatus(ctx context.Context, orgID, userID uuid.UUID) (*TenantOnboardingStatus, error) {
	var hasSecurity, hasEstAndDocs, hasPortfolioPack, hasPVOrDCE, hasGoLivePV bool
	err := r.pool.QueryRow(ctx, `
		SELECT
			COALESCE((SELECT totp_enabled FROM users WHERE id = $2), FALSE),
			(
				EXISTS (SELECT 1 FROM establishments WHERE organization_id = $1 AND COALESCE(name_fr, '') <> '')
				AND (
					(SELECT COUNT(*) FROM users WHERE organization_id = $1 AND is_active = TRUE) >= 2
					OR EXISTS (SELECT 1 FROM users WHERE organization_id = $1 AND is_active = TRUE AND role = 'directeur_technique')
				)
			),
			(
				(EXISTS (SELECT 1 FROM medicines WHERE organization_id = $1) OR EXISTS (SELECT 1 FROM medical_devices WHERE organization_id = $1))
				AND EXISTS (SELECT 1 FROM ged_documents WHERE organization_id = $1)
			),
			(
				EXISTS (SELECT 1 FROM pv_qppv_profiles WHERE organization_id = $1)
				OR EXISTS (SELECT 1 FROM pv_psmf_records WHERE organization_id = $1)
				OR EXISTS (SELECT 1 FROM pv_icsr_cases WHERE organization_id = $1)
				OR EXISTS (SELECT 1 FROM import_lot_releases WHERE organization_id = $1)
			),
			EXISTS (
				SELECT 1 FROM audit_logs
				WHERE organization_id = $1
				  AND action IN ('ONBOARDING_GOLIVE_PV_GENERATED', 'LEGACY_PORTFOLIO_IMPORTED')
			)
	`, orgID, userID).Scan(&hasSecurity, &hasEstAndDocs, &hasPortfolioPack, &hasPVOrDCE, &hasGoLivePV)
	if err != nil {
		return nil, err
	}

	steps := []OnboardingStep{
		{
			Key:         "security",
			Title:       "Socle Vierge, 2FA & Clés AES-256-GCM / Shamir",
			Description: "Activez la double authentification TOTP (21 CFR Part 11) et vérifiez le chiffrement de votre coffre-fort.",
			Completed:   hasSecurity,
		},
		{
			Key:         "establishment",
			Title:       "Reprise Agrément MIPH, Équipe PDT, SOP & QTA",
			Description: "Renseignez votre établissement MIPH, rattachez le Pharmacien DT (1.A.7) et déposez vos SOP/QTA.",
			Completed:   hasEstAndDocs,
		},
		{
			Key:         "portfolio_import",
			Title:       "Import Massif DE/DH & « Pack Vivant » GED",
			Description: "Importez votre portefeuille existant (.xlsx/.csv + .zip) et rattachez DE/DH, RCP (1.P.1), Notice (1.P.2), Spécifications & CoA.",
			Completed:   hasPortfolioPack,
		},
		{
			Key:         "pv_dce",
			Title:       "Activation Pharmacovigilance (QPPV/PSMF) & DCE (LCQ)",
			Description: "Initialisez votre PSMF / QPPV (BPPV v2.0) et paramétrez votre circuit de libération de lots DCE.",
			Completed:   hasPVOrDCE,
		},
		{
			Key:         "golive_pq",
			Title:       "Qualification Pilote (PQ) & PV de Mise en Production GxP",
			Description: "Validez la reprise sur un produit pilote et téléchargez le Procès-Verbal PDF de mise en production GxP.",
			Completed:   hasGoLivePV,
		},
	}

	completed := 0
	for _, s := range steps {
		if s.Completed {
			completed++
		}
	}
	return &TenantOnboardingStatus{
		CompletedCount: completed,
		TotalCount:     len(steps),
		AllDone:        completed == len(steps),
		Steps:          steps,
	}, nil
}
