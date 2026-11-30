-- Migration 046 : Moteur de Recherche Plein Texte Bilingue FR/AR (PostgreSQL FTS - Jalon 2.8)

ALTER TABLE ged_documents
    ADD COLUMN IF NOT EXISTS extracted_text TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS fts_vector TSVECTOR,
    ADD COLUMN IF NOT EXISTS fts_indexed_at TIMESTAMPTZ;

-- Fonction trigger maintenant le vecteur FTS bilingue (Français + Arabe/Simple)
CREATE OR REPLACE FUNCTION update_ged_document_fts_vector() RETURNS trigger AS $$
BEGIN
    NEW.fts_vector :=
        setweight(to_tsvector('french', COALESCE(NEW.title_fr, '') || ' ' || COALESCE(NEW.document_code, '') || ' ' || COALESCE(NEW.taxonomy_path, '')), 'A') ||
        setweight(to_tsvector('simple', COALESCE(NEW.title_ar, '') || ' ' || COALESCE(NEW.document_code, '')), 'A') ||
        setweight(to_tsvector('french', COALESCE(NEW.extracted_text, '')), 'B') ||
        setweight(to_tsvector('simple', COALESCE(NEW.extracted_text, '')), 'C');
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_ged_documents_fts_update ON ged_documents;
CREATE TRIGGER trg_ged_documents_fts_update
    BEFORE INSERT OR UPDATE OF title_fr, title_ar, document_code, taxonomy_path, extracted_text
    ON ged_documents
    FOR EACH ROW
    EXECUTE FUNCTION update_ged_document_fts_vector();

-- Indexation rétroactive des documents existants
UPDATE ged_documents
SET fts_vector =
    setweight(to_tsvector('french', COALESCE(title_fr, '') || ' ' || COALESCE(document_code, '') || ' ' || COALESCE(taxonomy_path, '')), 'A') ||
    setweight(to_tsvector('simple', COALESCE(title_ar, '') || ' ' || COALESCE(document_code, '')), 'A') ||
    setweight(to_tsvector('french', COALESCE(extracted_text, '')), 'B') ||
    setweight(to_tsvector('simple', COALESCE(extracted_text, '')), 'C')
WHERE fts_vector IS NULL;

-- Index GIN haute performance pour recherche instantanée
CREATE INDEX IF NOT EXISTS idx_ged_documents_fts_gin ON ged_documents USING GIN (fts_vector);
