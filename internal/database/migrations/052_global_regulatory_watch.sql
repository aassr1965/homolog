-- ============================================================================
-- Migration 052 : Veille Juridique Centralisée & Hybride (Socle Global + Privé)
-- 1. Rendre regulatory_watch_items.organization_id nullable (NULL = socle global SaaS)
-- 2. Index unique partiel sur legal_reference pour le socle global
-- 3. Table tenant_watch_assessments pour l'évaluation indépendante par laboratoire
-- 4. Déduplication idempotente des textes officiels existants vers organization_id = NULL
-- ============================================================================

ALTER TABLE regulatory_watch_items
    ALTER COLUMN organization_id DROP NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_regulatory_watch_global_ref
    ON regulatory_watch_items (legal_reference)
    WHERE organization_id IS NULL;

CREATE INDEX IF NOT EXISTS idx_regulatory_watch_global_only
    ON regulatory_watch_items (published_date DESC)
    WHERE organization_id IS NULL;

CREATE TABLE IF NOT EXISTS tenant_watch_assessments (
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    watch_item_id UUID NOT NULL REFERENCES regulatory_watch_items(id) ON DELETE CASCADE,
    compliance_status VARCHAR(32) NOT NULL DEFAULT 'en_vigueur',
    impact_analysis TEXT,
    updated_by UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (organization_id, watch_item_id)
);

CREATE INDEX IF NOT EXISTS idx_tenant_watch_assessments_item
    ON tenant_watch_assessments (watch_item_id);

-- Promotion idempotente des textes officiels (created_by IS NULL) vers le socle global (organization_id IS NULL)
DO $$
DECLARE
    ref_rec RECORD;
    global_id UUID;
BEGIN
    FOR ref_rec IN
        SELECT DISTINCT legal_reference
        FROM regulatory_watch_items
        WHERE organization_id IS NOT NULL
          AND created_by IS NULL
          AND legal_reference IS NOT NULL
          AND legal_reference <> ''
    LOOP
        -- 1. Vérifier si l'entrée globale existe déjà
        SELECT id INTO global_id
        FROM regulatory_watch_items
        WHERE organization_id IS NULL AND legal_reference = ref_rec.legal_reference
        LIMIT 1;

        -- 2. Sinon, promouvoir l'entrée officielle la plus complète/ancienne vers organization_id = NULL
        IF global_id IS NULL THEN
            SELECT id INTO global_id
            FROM regulatory_watch_items
            WHERE organization_id IS NOT NULL
              AND created_by IS NULL
              AND legal_reference = ref_rec.legal_reference
            ORDER BY
                (document_pdf IS NOT NULL) DESC,
                (COALESCE(document_filename, '') <> '') DESC,
                created_at ASC,
                id ASC
            LIMIT 1;

            IF global_id IS NOT NULL THEN
                INSERT INTO tenant_watch_assessments (organization_id, watch_item_id, compliance_status, impact_analysis, updated_at)
                SELECT organization_id, id, compliance_status, impact_analysis, updated_at
                FROM regulatory_watch_items
                WHERE id = global_id AND organization_id IS NOT NULL
                ON CONFLICT (organization_id, watch_item_id) DO NOTHING;

                UPDATE regulatory_watch_items
                SET organization_id = NULL
                WHERE id = global_id;
            END IF;
        END IF;

        -- 3. Transférer les évaluations des autres tenants vers tenant_watch_assessments puis supprimer les doublons
        IF global_id IS NOT NULL THEN
            INSERT INTO tenant_watch_assessments (organization_id, watch_item_id, compliance_status, impact_analysis, updated_at)
            SELECT organization_id, global_id, compliance_status, impact_analysis, updated_at
            FROM regulatory_watch_items
            WHERE organization_id IS NOT NULL
              AND created_by IS NULL
              AND legal_reference = ref_rec.legal_reference
            ON CONFLICT (organization_id, watch_item_id) DO NOTHING;

            DELETE FROM regulatory_watch_items
            WHERE organization_id IS NOT NULL
              AND created_by IS NULL
              AND legal_reference = ref_rec.legal_reference;
        END IF;
    END LOOP;
END $$;
