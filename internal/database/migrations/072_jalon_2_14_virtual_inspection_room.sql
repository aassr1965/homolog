-- Migration 072 : Jalon 2.14 — Salle d'Inspection Virtuelle & Mode "Inspection ANPP" (Inspection Readiness)

CREATE TABLE IF NOT EXISTS inspection_room_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    session_code VARCHAR(80) NOT NULL,
    title VARCHAR(255) NOT NULL,
    authority_name VARCHAR(150) NOT NULL DEFAULT 'ANPP / DVTIV',
    inspector_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    inspector_name VARCHAR(180) NOT NULL DEFAULT '',
    allowed_dossier_ids UUID[] NOT NULL DEFAULT '{}',
    allowed_lot_release_ids UUID[] NOT NULL DEFAULT '{}',
    include_corporate_agrements BOOLEAN NOT NULL DEFAULT TRUE,
    include_sops BOOLEAN NOT NULL DEFAULT TRUE,
    include_asmf_restricted BOOLEAN NOT NULL DEFAULT TRUE,
    mask_financials BOOLEAN NOT NULL DEFAULT TRUE,
    duration_hours INT NOT NULL DEFAULT 48,
    starts_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'active',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    revoked_by UUID REFERENCES users(id) ON DELETE SET NULL,
    revoked_at TIMESTAMPTZ,
    notes TEXT NOT NULL DEFAULT '',
    last_pack_sha256 VARCHAR(64) NOT NULL DEFAULT '',
    last_pack_exported_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, session_code)
);

CREATE INDEX IF NOT EXISTS idx_insp_room_org_status
    ON inspection_room_sessions(organization_id, status, expires_at DESC);
CREATE INDEX IF NOT EXISTS idx_insp_room_inspector
    ON inspection_room_sessions(inspector_user_id, status, expires_at DESC);
