-- ============================================================================
-- Migration 059 : Jalon 2.15 — Mode « Démo Prospect Sécurisée » Multi-Prospects
-- ============================================================================
-- Permet au Super-Administrateur Éditeur de délivrer, prolonger, révoquer et
-- supprimer des Pass Démo nominatifs avec filigrane dynamique, expiration
-- automatique et suivi des visites / tentatives d'export bloquées.
-- ============================================================================

CREATE TABLE IF NOT EXISTS demo_prospect_passes (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    prospect_name           TEXT NOT NULL,
    contact_email           TEXT NOT NULL DEFAULT '',
    passcode_hash           TEXT NOT NULL UNIQUE,
    passcode_hint           TEXT NOT NULL DEFAULT '',
    expires_at              TIMESTAMPTZ NOT NULL,
    status                  TEXT NOT NULL DEFAULT 'active'
                            CHECK (status IN ('active', 'revoked', 'expired')),
    allow_writes            BOOLEAN NOT NULL DEFAULT FALSE,
    visit_count             INTEGER NOT NULL DEFAULT 0,
    last_ip                 TEXT NOT NULL DEFAULT '',
    last_seen_at            TIMESTAMPTZ,
    blocked_export_attempts INTEGER NOT NULL DEFAULT 0,
    notes                   TEXT NOT NULL DEFAULT '',
    created_by              UUID,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at              TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_demo_prospect_passes_status_expires
    ON demo_prospect_passes (status, expires_at);
