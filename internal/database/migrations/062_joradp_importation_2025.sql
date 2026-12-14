-- ============================================================================
-- Migration 062 : Embarquement de l'Arrêté du 1er octobre 2025 (Importation)
-- Format A4 Mono-Colonne (JORADP N° 19 du 15/03/2026) — Refonte 4/4 complète
-- ============================================================================

INSERT INTO regulatory_watch_items (
    organization_id, title_fr, legal_reference, joradp_number,
    published_date, effective_date, category, impact_level,
    summary_fr, impact_analysis, compliance_status, document_filename
)
SELECT
    o.id,
    'Arrêté du 9 Rabie Ethani 1447 correspondant au 1er octobre 2025 fixant les éléments du dossier d''agrément d''un établissement pharmaceutique d''importation',
    'Arrêté Importation du 1er Octobre 2025',
    'JORADP N° 19 du 15/03/2026',
    '2026-03-15'::date,
    '2026-03-15'::date,
    'bpf_inspection',
    'critique',
    'Refonte 2025/2026 du dossier d''agrément, des modalités de traitement, des annexes techniques et des modifications substantielles des établissements pharmaceutiques d''importation.',
    'Aligné avec la checklist Sanad Corporate Importation (IMP.ADM / IMP.TEC / IMP.BPF).',
    'conforme',
    'joradp_arrete_01_10_2025_importation.pdf'
FROM organizations o
WHERE NOT EXISTS (
    SELECT 1 FROM regulatory_watch_items r
    WHERE (r.organization_id = o.id OR r.organization_id IS NULL)
      AND r.legal_reference = 'Arrêté Importation du 1er Octobre 2025'
);
