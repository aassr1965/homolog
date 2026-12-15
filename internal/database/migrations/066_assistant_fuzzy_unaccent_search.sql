-- ============================================================================
-- Migration 066 : Recherche insensible aux accents & tolérante aux fautes (pg_trgm)
-- pour Sanad Assistant (Jalon 3.10)
-- ============================================================================

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Fonction IMMUTABLE pure SQL pour supprimer les accents et normaliser en minuscules (FR/Latin/AR préservé)
CREATE OR REPLACE FUNCTION sanad_fold_text(input TEXT) RETURNS TEXT
LANGUAGE SQL
IMMUTABLE
PARALLEL SAFE
AS $$
    SELECT translate(
        lower(coalesce(input, '')),
        'àâäáãåçéèêëíìîïñóòôöõúùûüýÿœæ’',
        'aaaaaaceeeeiiiinooooouuuuyyoa'''
    );
$$;

ALTER TABLE assistant_knowledge_chunks
    ADD COLUMN IF NOT EXISTS tsv_folded tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('french', sanad_fold_text(title)), 'A') ||
        setweight(to_tsvector('french', sanad_fold_text(legal_reference)), 'A') ||
        setweight(to_tsvector('french', sanad_fold_text(section_label)), 'B') ||
        setweight(to_tsvector('french', sanad_fold_text(content)), 'C')
    ) STORED;

ALTER TABLE assistant_knowledge_chunks
    ADD COLUMN IF NOT EXISTS search_text_folded TEXT GENERATED ALWAYS AS (
        sanad_fold_text(coalesce(title, '') || ' ' || coalesce(legal_reference, '') || ' ' || coalesce(section_label, ''))
    ) STORED;

CREATE INDEX IF NOT EXISTS idx_assistant_chunks_tsv_folded
    ON assistant_knowledge_chunks USING GIN (tsv_folded);

CREATE INDEX IF NOT EXISTS idx_assistant_chunks_trgm_title
    ON assistant_knowledge_chunks USING GIN (search_text_folded gin_trgm_ops);
