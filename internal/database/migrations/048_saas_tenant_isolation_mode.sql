-- Migration 048 : Jalon 2.9bis - Support des Silos Conteneurisés Dédiés (Control Plane <-> Silo)

ALTER TABLE organizations
    ADD COLUMN IF NOT EXISTS isolation_mode VARCHAR(32) NOT NULL DEFAULT 'shared_db', -- shared_db | dedicated_silo
    ADD COLUMN IF NOT EXISTS silo_base_url TEXT,
    ADD COLUMN IF NOT EXISTS silo_token_hash VARCHAR(64),
    ADD COLUMN IF NOT EXISTS silo_last_health_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS silo_last_status VARCHAR(32),
    ADD COLUMN IF NOT EXISTS silo_last_version VARCHAR(32),
    ADD COLUMN IF NOT EXISTS silo_remote_users_count INT DEFAULT 0,
    ADD COLUMN IF NOT EXISTS silo_remote_storage_bytes BIGINT DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_organizations_isolation_mode ON organizations(isolation_mode);
