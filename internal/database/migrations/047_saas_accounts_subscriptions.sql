-- Migration 047 : Jalon 2.9 - Console Super-Admin Éditeur, Abonnements Multi-Unités & DT Groupe

-- 1. Comptes Groupes SaaS (Holdings / Laboratoires)
CREATE TABLE IF NOT EXISTS saas_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_name VARCHAR(255) NOT NULL,
    contract_ref VARCHAR(120),
    billing_email VARCHAR(255),
    billing_phone VARCHAR(60),
    plan_code VARCHAR(32) NOT NULL DEFAULT 'core_rim', -- core_rim | suite_eqms | groupe_multi
    status VARCHAR(32) NOT NULL DEFAULT 'active',       -- active | grace_period | read_only_expired | suspended
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Abonnements & Quotas / Feature Flags
CREATE TABLE IF NOT EXISTS subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    saas_account_id UUID NOT NULL REFERENCES saas_accounts(id) ON DELETE CASCADE,
    plan_code VARCHAR(32) NOT NULL DEFAULT 'core_rim',
    billing_cycle VARCHAR(32) NOT NULL DEFAULT 'annual', -- trial | monthly | annual | multi_year
    amount_dzd BIGINT NOT NULL DEFAULT 0,
    starts_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    grace_period_days INT NOT NULL DEFAULT 15,
    status VARCHAR(32) NOT NULL DEFAULT 'active',        -- active | grace_period | read_only_expired | suspended
    max_units INT NOT NULL DEFAULT 1,
    max_users INT NOT NULL DEFAULT 15,
    storage_quota_bytes BIGINT NOT NULL DEFAULT 53687091200, -- 50 Go
    eqms_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ai_assistant_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    fts_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    multi_unit_dt_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    auto_renew BOOLEAN NOT NULL DEFAULT FALSE,
    validated_by UUID REFERENCES users(id) ON DELETE SET NULL,
    validated_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_subscriptions_account ON subscriptions(saas_account_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_subscriptions_expires ON subscriptions(expires_at, status);

-- 3. Factures DZD & Preuves de Paiement
CREATE TABLE IF NOT EXISTS subscription_invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    saas_account_id UUID NOT NULL REFERENCES saas_accounts(id) ON DELETE CASCADE,
    subscription_id UUID REFERENCES subscriptions(id) ON DELETE SET NULL,
    invoice_number VARCHAR(64) UNIQUE NOT NULL,
    period_label VARCHAR(120) NOT NULL,
    period_months INT NOT NULL DEFAULT 12,
    amount_dzd BIGINT NOT NULL DEFAULT 0,
    status VARCHAR(32) NOT NULL DEFAULT 'pending_payment', -- pending_payment | proof_uploaded | paid | rejected
    payment_reference VARCHAR(150),
    proof_storage_path VARCHAR(512),
    proof_filename VARCHAR(255),
    proof_mime_type VARCHAR(100),
    proof_uploaded_at TIMESTAMPTZ,
    proof_uploaded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at TIMESTAMPTZ,
    rejection_reason TEXT,
    paid_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_sub_invoices_account ON subscription_invoices(saas_account_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_sub_invoices_status ON subscription_invoices(status);

-- 4. Notifications & Relances Éditeur <-> Client
CREATE TABLE IF NOT EXISTS saas_notifications_relances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    saas_account_id UUID REFERENCES saas_accounts(id) ON DELETE CASCADE,
    organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    direction VARCHAR(32) NOT NULL, -- editor_to_client | client_to_editor
    category VARCHAR(64) NOT NULL,  -- relance_expiration | relance_quota | option_request | payment_proof | renewal_request
    title VARCHAR(255) NOT NULL,
    message TEXT NOT NULL,
    requested_feature VARCHAR(64),
    sent_via_email BOOLEAN NOT NULL DEFAULT FALSE,
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_saas_notif_direction ON saas_notifications_relances(direction, is_read, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_saas_notif_org ON saas_notifications_relances(organization_id, is_read, created_at DESC);

-- 5. Extension de organizations (Compte Groupe, Sous-domaine, Domaine personnalisé, Overrides)
ALTER TABLE organizations
    ADD COLUMN IF NOT EXISTS saas_account_id UUID REFERENCES saas_accounts(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS subdomain VARCHAR(255) UNIQUE,
    ADD COLUMN IF NOT EXISTS custom_domain VARCHAR(255) UNIQUE,
    ADD COLUMN IF NOT EXISTS eqms_override BOOLEAN,
    ADD COLUMN IF NOT EXISTS ai_assistant_override BOOLEAN,
    ADD COLUMN IF NOT EXISTS fts_override BOOLEAN;

-- 6. Habilitation Multi-Unités DT Groupe (strictement réservée au rôle directeur_technique)
CREATE TABLE IF NOT EXISTS dt_groupe_unit_access (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    granted_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, organization_id)
);

CREATE INDEX IF NOT EXISTS idx_dt_groupe_user ON dt_groupe_unit_access(user_id);

-- 7. Contexte d'unité active dans la session (pour bascule DT Groupe sans reconnexion)
ALTER TABLE sessions
    ADD COLUMN IF NOT EXISTS active_organization_id UUID REFERENCES organizations(id) ON DELETE SET NULL;

-- 8. Backfill non-destructif des organisations existantes sans compte SaaS
DO $$
DECLARE
    org_rec RECORD;
    acc_id UUID;
BEGIN
    FOR org_rec IN SELECT id, slug, legal_name, email, phone, storage_quota_bytes FROM organizations WHERE saas_account_id IS NULL LOOP
        INSERT INTO saas_accounts (group_name, contract_ref, billing_email, billing_phone, plan_code, status)
        VALUES (org_rec.legal_name, 'SANAD-INIT-' || UPPER(LEFT(org_rec.slug, 8)), org_rec.email, org_rec.phone, 'suite_eqms', 'active')
        RETURNING id INTO acc_id;

        INSERT INTO subscriptions (
            saas_account_id, plan_code, billing_cycle, amount_dzd,
            starts_at, expires_at, grace_period_days, status,
            max_units, max_users, storage_quota_bytes,
            eqms_enabled, ai_assistant_enabled, fts_enabled, multi_unit_dt_enabled,
            validated_at
        ) VALUES (
            acc_id, 'suite_eqms', 'annual', 0,
            NOW(), NOW() + INTERVAL '365 days', 15, 'active',
            3, 50, COALESCE(org_rec.storage_quota_bytes, 53687091200),
            TRUE, TRUE, TRUE, TRUE,
            NOW()
        );

        UPDATE organizations
        SET saas_account_id = acc_id,
            subdomain = COALESCE(subdomain, slug || '.sanad.dz')
        WHERE id = org_rec.id;
    END LOOP;
END $$;
