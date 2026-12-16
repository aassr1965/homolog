-- ============================================================================
-- Migration 069 : Sanad Assistant — connaissance fonctionnelle dérivée du code
-- (catalogue UI, règles métier/RBAC, procédures OQ/PQ sanitisées)
-- Cloisonnement par module UI, niveau de visibilité et permissions requises.
-- Rétrocompatible : les lignes existantes (PDF ANPP, fiches guide) restent visibles par tous.
-- ============================================================================

ALTER TABLE assistant_knowledge_chunks
    ADD COLUMN IF NOT EXISTS domain_module VARCHAR(40) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS visibility_scope VARCHAR(30) NOT NULL DEFAULT 'all',
    ADD COLUMN IF NOT EXISTS required_permissions TEXT[] NOT NULL DEFAULT '{}';

-- Valeurs autorisées : 'all' | 'lab_admin' | 'sys_admin' | 'super_admin'
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'chk_assistant_chunks_visibility_scope'
    ) THEN
        ALTER TABLE assistant_knowledge_chunks
            ADD CONSTRAINT chk_assistant_chunks_visibility_scope
            CHECK (visibility_scope IN ('all', 'lab_admin', 'sys_admin', 'super_admin'));
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_assistant_chunks_visibility_domain
    ON assistant_knowledge_chunks (visibility_scope, domain_module);

CREATE INDEX IF NOT EXISTS idx_assistant_chunks_required_perms
    ON assistant_knowledge_chunks USING GIN (required_permissions);
