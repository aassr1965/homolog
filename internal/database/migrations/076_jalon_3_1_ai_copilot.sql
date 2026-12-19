-- =============================================================================
-- Migration 076 : Jalon 3.1 — Copilote IA Réglementaire & Assistant Pharmaceutique
-- Option Commerciale & Modulaire (gated par saas_subscriptions.ai_assistant_enabled)
-- Gouvernance Human-in-the-Loop, Souveraineté Loi 18-07 & Traçabilité ALCOA+
-- =============================================================================

-- 1. Gouvernance & Souveraineté IA par organisation (Loi 18-07 / Secret Industriel)
CREATE TABLE IF NOT EXISTS ai_copilot_tenant_settings (
    organization_id UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    sovereign_only BOOLEAN NOT NULL DEFAULT TRUE,
    cloud_consent_granted BOOLEAN NOT NULL DEFAULT FALSE,
    cloud_consent_by UUID REFERENCES users(id) ON DELETE SET NULL,
    cloud_consent_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Journal ALCOA+ des générations IA (Drafts CTD/DM, SOP BPF, Audits de cohérence, Traductions FR/AR)
CREATE TABLE IF NOT EXISTS ai_copilot_generations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    generation_type VARCHAR(40) NOT NULL CHECK (generation_type IN ('ctd_draft', 'dm_draft', 'sop_bpf', 'coherence_audit', 'translation_fr_ar')),
    target_entity_type VARCHAR(40) NOT NULL DEFAULT '',
    target_entity_id UUID,
    section_code VARCHAR(80) NOT NULL DEFAULT '',
    title VARCHAR(255) NOT NULL,
    provider VARCHAR(30) NOT NULL DEFAULT 'local',
    model_name VARCHAR(120) NOT NULL DEFAULT 'sanad-deterministic-v1',
    prompt_hash VARCHAR(64) NOT NULL,
    watermark_label VARCHAR(120) NOT NULL DEFAULT 'Draft v0.1 - Suggestion IA',
    content_markdown TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    saved_ged_document_id UUID REFERENCES ged_documents(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ai_copilot_gen_org_created
    ON ai_copilot_generations(organization_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_ai_copilot_gen_type
    ON ai_copilot_generations(organization_id, generation_type);
