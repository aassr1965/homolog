-- Migration 073 : Jalon 2.10 — Mises à Jour Réglementaires Hors-Ligne (.pkg Signés Ed25519)

CREATE TABLE IF NOT EXISTS regulatory_update_packages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    package_id VARCHAR(120) NOT NULL UNIQUE,
    package_version VARCHAR(40) NOT NULL,
    title VARCHAR(255) NOT NULL,
    issued_by VARCHAR(150) NOT NULL DEFAULT 'SANAD PHARMA / ANPP',
    issued_at TIMESTAMPTZ NOT NULL,
    release_notes TEXT NOT NULL DEFAULT '',
    payload_sha256 VARCHAR(64) NOT NULL,
    signature_hex VARCHAR(128) NOT NULL,
    signer_pubkey_hex VARCHAR(64) NOT NULL,
    added_count INT NOT NULL DEFAULT 0,
    modified_count INT NOT NULL DEFAULT 0,
    applied_by UUID REFERENCES users(id) ON DELETE SET NULL,
    applied_by_email VARCHAR(255) NOT NULL DEFAULT '',
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    raw_package_json JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS idx_reg_pkg_applied_at
    ON regulatory_update_packages(applied_at DESC);

CREATE TABLE IF NOT EXISTS regulatory_model_overrides (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    model_kind VARCHAR(32) NOT NULL CHECK (model_kind IN ('ctd_checklist', 'variation_rubrique')),
    procedure_or_category VARCHAR(40) NOT NULL DEFAULT '',
    item_code VARCHAR(64) NOT NULL,
    title_fr VARCHAR(300) NOT NULL,
    description_fr TEXT NOT NULL DEFAULT '',
    requirement_or_type VARCHAR(32) NOT NULL DEFAULT '',
    payload_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_package_id VARCHAR(120) NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (model_kind, procedure_or_category, item_code)
);

CREATE INDEX IF NOT EXISTS idx_reg_model_overrides_kind
    ON regulatory_model_overrides(model_kind, procedure_or_category);
