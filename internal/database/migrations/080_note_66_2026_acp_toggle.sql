-- ============================================================================
-- Migration 069 : Note ANPP n° 66-2026 (21/12/2026) — Parcours Transitoire ACP DM
-- avec Interrupteur Global Super-Admin SaaS (activation / désactivation sans redéploiement)
-- ============================================================================

-- 1. Table générique des mesures réglementaires transitoires pilotables par le Super-Admin SaaS
CREATE TABLE IF NOT EXISTS global_regulatory_flags (
    flag_key VARCHAR(80) PRIMARY KEY,
    label_fr TEXT NOT NULL,
    legal_reference TEXT NOT NULL DEFAULT '',
    description_fr TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    expires_hint DATE NULL,
    updated_by TEXT NOT NULL DEFAULT 'system',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO global_regulatory_flags (flag_key, label_fr, legal_reference, description_fr, enabled, expires_hint)
VALUES (
    'dm_acp_note_66_2026',
    'Parcours ACP Dispositifs Médicaux (Autorisation de Commercialisation Provisoire)',
    'ANPP Note N° 66-2026',
    'Active le statut « ACP octroyée » et le rappel des 4 pièces ACP (demande, quittance, certification DM, dossier technico-administratif) dans le module Régularisation DM (Arrêté du 20/02/2025 — période transitoire de 2 ans). Une fois désactivé par le Super-Admin SaaS, l''option disparaît des nouveaux dossiers tout en préservant l''historique ALCOA+.',
    TRUE,
    '2027-02-20'
)
ON CONFLICT (flag_key) DO NOTHING;

-- 2. Colonne optionnelle N° ACP sur dm_regularizations (rétrocompatible)
ALTER TABLE dm_regularizations
    ADD COLUMN IF NOT EXISTS acp_number VARCHAR(120);

-- 3. Enregistrement du PDF officiel Note N° 66/MIP/ANPP/DG/NOTE/2026 (21 décembre 2026) en Veille Globale
INSERT INTO regulatory_watch_items (
    organization_id, title_fr, legal_reference, joradp_number,
    published_date, effective_date, category, impact_level,
    summary_fr, impact_analysis, compliance_status, source_url, document_filename
)
VALUES (
    NULL,
    'Note n° 66-2026 — Dépôt des dossiers d''homologation DM en vue de l''octroi d''une Autorisation de Commercialisation Provisoire (ACP)',
    'ANPP Note N° 66-2026',
    'Note ANPP du 21/12/2026',
    '2026-12-21', '2026-12-21', 'dm', 'critique',
    'En application de l''art. 28 de l''Arrêté du 14/02/2021 et de l''Arrêté du 20/02/2025 (période transitoire de 2 ans), invite les fabricants et exploitants de DM à déposer leur dossier d''homologation pour obtenir une ACP (4 pièces : demande, justificatif de paiement, certification DM, dossier technico-administratif).',
    'Mesure transitoire pilotable ON/OFF depuis la Console Super-Admin SaaS (global_regulatory_flags: dm_acp_note_66_2026).',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_66_2026_acp_dm.pdf'
)
ON CONFLICT (legal_reference) WHERE organization_id IS NULL DO UPDATE
SET title_fr = EXCLUDED.title_fr,
    joradp_number = EXCLUDED.joradp_number,
    published_date = EXCLUDED.published_date,
    effective_date = EXCLUDED.effective_date,
    category = EXCLUDED.category,
    impact_level = EXCLUDED.impact_level,
    summary_fr = EXCLUDED.summary_fr,
    impact_analysis = EXCLUDED.impact_analysis,
    source_url = EXCLUDED.source_url,
    document_filename = EXCLUDED.document_filename;
