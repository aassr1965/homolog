-- ============================================================================
-- Migration 081 : Note ANPP n° 41-2026 (10/05/2026) — Demandes de Classification
-- des Produits & Complétion du Parcours Fabrication Locale des DM (Décret 20-324)
-- ============================================================================

-- 1. Élargir procedure_code sur dossiers pour supporter les codes longs (ex: CLASSIF_PRODUIT)
ALTER TABLE dossiers
    ALTER COLUMN procedure_code TYPE VARCHAR(32);

-- 2. Enregistrement officiel de la Note N° 41/MIP/ANPP/DG/NOTE/26 (10 mai 2026) en Veille Globale
INSERT INTO regulatory_watch_items (
    organization_id, title_fr, legal_reference, joradp_number,
    published_date, effective_date, category, impact_level,
    summary_fr, impact_analysis, compliance_status, source_url, document_filename
)
VALUES (
    NULL,
    'Note n° 41-2026 — Relative aux demandes de classification des produits (DM, PP ou autres)',
    'ANPP Note N° 41-2026',
    'Note ANPP du 10/05/2026',
    '2026-05-10', '2026-05-10', 'dm', 'critique',
    'Fixe la composition obligatoire de tout dossier soumis à l''ANPP dans le cadre d''une demande de classification de produit (DM, PP ou autres) : courrier de demande motivé + liste nominative + contacts, fiche technique détaillée (6 rubriques), documents supports (étiquetage, notice/IFU, brochures), statut réglementaire pays d''origine (produit importé), renseignements sur le produit de référence (production locale), et copie du RC (+ Agrément MIPH pour les établissements pharmaceutiques).',
    'Intégrée au Cockpit Dossiers via la procédure dédiée CLASSIF_PRODUIT avec checklist dynamique conditionnelle (Importation vs Production Locale, Établissement Pharmaceutique vs Opérateur Économique).',
    'en_vigueur', 'https://anpp.dz/download/146/notes/22224/note-n41-2026-relative-aux-demandes-de-classification-des-produits.pdf',
    'anpp_note_41_2026_classification_produits.pdf'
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
