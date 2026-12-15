-- ============================================================================
-- Migration 065 : Jalon 3.10 — Sanad Assistant (Base de connaissances RAG & Config LLM)
-- ============================================================================

-- 1. Chunks indexés de la base documentaire (43+ PDF officiels ANPP/JORADP + Guide SANAD)
CREATE TABLE IF NOT EXISTS assistant_knowledge_chunks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_type VARCHAR(40) NOT NULL, -- 'regulatory_pdf' | 'guide_sanad' | 'fee_schedule' | 'sla'
    source_key VARCHAR(200) NOT NULL, -- clé stable par source (ex: watch_item_id ou guide:ctd_export)
    watch_item_id UUID NULL REFERENCES regulatory_watch_items(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    legal_reference TEXT NOT NULL DEFAULT '',
    section_label TEXT NOT NULL DEFAULT '',
    chunk_index INT NOT NULL DEFAULT 0,
    content TEXT NOT NULL,
    content_hash CHAR(64) NOT NULL,
    tsv_fr tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('french', coalesce(title, '')), 'A') ||
        setweight(to_tsvector('french', coalesce(legal_reference, '')), 'A') ||
        setweight(to_tsvector('french', coalesce(section_label, '')), 'B') ||
        setweight(to_tsvector('french', coalesce(content, '')), 'C')
    ) STORED,
    tsv_simple tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('simple', coalesce(title, '')), 'A') ||
        setweight(to_tsvector('simple', coalesce(legal_reference, '')), 'A') ||
        setweight(to_tsvector('simple', coalesce(content, '')), 'C')
    ) STORED,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (source_key, chunk_index)
);

CREATE INDEX IF NOT EXISTS idx_assistant_chunks_tsv_fr ON assistant_knowledge_chunks USING GIN (tsv_fr);
CREATE INDEX IF NOT EXISTS idx_assistant_chunks_tsv_simple ON assistant_knowledge_chunks USING GIN (tsv_simple);
CREATE INDEX IF NOT EXISTS idx_assistant_chunks_source_type ON assistant_knowledge_chunks (source_type);
CREATE INDEX IF NOT EXISTS idx_assistant_chunks_watch_item ON assistant_knowledge_chunks (watch_item_id);

-- 2. Configuration LLM Super-Admin (singleton id = 1, clé API chiffrée AES-256-GCM)
CREATE TABLE IF NOT EXISTS assistant_llm_settings (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    provider VARCHAR(30) NOT NULL DEFAULT 'local', -- 'local' | 'gemini' | 'openai' | 'ollama'
    model_name VARCHAR(120) NOT NULL DEFAULT 'gemini-2.5-flash',
    api_base_url TEXT NOT NULL DEFAULT '',
    api_key_enc BYTEA NULL,
    api_key_hint VARCHAR(32) NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    max_context_chunks INT NOT NULL DEFAULT 6,
    temperature REAL NOT NULL DEFAULT 0.15,
    updated_by TEXT NOT NULL DEFAULT 'system',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO assistant_llm_settings (id, provider, model_name, api_base_url, enabled)
VALUES (1, 'local', 'gemini-2.5-flash', '', TRUE)
ON CONFLICT (id) DO NOTHING;
