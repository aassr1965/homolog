-- Migration 054 : Jalon 2.12 — Chiffrement Applicatif AES-256-GCM du Coffre-Fort GED (Enveloppe KEK/DEK par Tenant & Séquestre Shamir 2/3)

CREATE TABLE IF NOT EXISTS tenant_encryption_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    key_version INT NOT NULL,
    wrapped_dek TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_tenant_enc_key_version UNIQUE (organization_id, key_version)
);

CREATE INDEX IF NOT EXISTS idx_tenant_enc_keys_org_active
    ON tenant_encryption_keys (organization_id, is_active);

ALTER TABLE organizations
    ADD COLUMN IF NOT EXISTS encryption_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS shamir_initialized_at TIMESTAMPTZ;
