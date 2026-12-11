-- Migration 058 : Module Numérisation Directe, Capture Caméra & OCR BPF / ALCOA+ (Jalon 3.6)

CREATE TABLE IF NOT EXISTS scanner_configs (
    organization_id         UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    default_source          TEXT NOT NULL DEFAULT 'camera',       -- camera | escl | hot_folder | local_agent
    escl_host               TEXT NOT NULL DEFAULT '',             -- URL / IP scanner réseau eSCL / AirScan
    escl_username           TEXT NOT NULL DEFAULT '',
    escl_skip_tls_verify    BOOLEAN NOT NULL DEFAULT TRUE,
    hot_folder_path         TEXT NOT NULL DEFAULT '',             -- Chemin répertoire surveillé (Hot Folder)
    hot_folder_archive_mode TEXT NOT NULL DEFAULT 'move_processed', -- move_processed | keep | delete
    local_agent_url         TEXT NOT NULL DEFAULT 'http://127.0.0.1:9191',
    default_profile         TEXT NOT NULL DEFAULT 'ctd_300dpi',   -- ctd_300dpi | quittance_nb_200dpi | color_300dpi
    ocr_enabled             BOOLEAN NOT NULL DEFAULT TRUE,
    ocr_languages           TEXT NOT NULL DEFAULT 'fra+ara+eng',
    updated_by              UUID REFERENCES users(id),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS scan_ingestion_logs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id   UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id           UUID REFERENCES users(id),
    source_type       TEXT NOT NULL,          -- camera | escl | hot_folder | local_agent
    profile_code      TEXT NOT NULL DEFAULT 'ctd_300dpi',
    file_name         TEXT NOT NULL,
    page_count        INTEGER NOT NULL DEFAULT 1,
    sha256_hash       TEXT NOT NULL,
    size_bytes        BIGINT NOT NULL DEFAULT 0,
    ocr_applied       BOOLEAN NOT NULL DEFAULT FALSE,
    ocr_engine        TEXT NOT NULL DEFAULT '',
    ocr_char_count    INTEGER NOT NULL DEFAULT 0,
    ocr_text_preview  TEXT NOT NULL DEFAULT '',
    detected_routing  TEXT NOT NULL DEFAULT '', -- Suggestion auto (ex: 1.A.4, 1.A.5, DM.A)
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_scan_logs_org ON scan_ingestion_logs(organization_id, created_at DESC);
