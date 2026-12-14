-- ============================================================================
-- Migration 061 : Embarquement des 6 Textes Prioritaires JORADP (2021-2026)
-- Format A4 Mono-Colonne : Arrêtés DM 10/05/2021, Loi 25-11 & Refonte 2025/2026
-- ============================================================================

-- 1. Rattacher les PDF A4 aux fiches existantes 2025 (+ correction des n° JO 18 et 19 de mars 2026)
UPDATE regulatory_watch_items
SET document_filename = 'joradp_arrete_22_09_2025_fabrication.pdf',
    joradp_number = 'JORADP N° 18 du 10/03/2026'
WHERE legal_reference = 'Arrêté du 22 Septembre 2025' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_arrete_01_10_2025_exploitation.pdf',
    joradp_number = 'JORADP N° 19 du 15/03/2026'
WHERE legal_reference = 'Arrêté du 1er Octobre 2025' AND (document_filename IS NULL OR document_filename = '');

-- 2. Ajouter les 4 fiches manquantes (Arrêtés DM 10/05/2021, Loi 25-11, Arrêté Distribution 30/09/2025)
INSERT INTO regulatory_watch_items (
    organization_id, title_fr, legal_reference, joradp_number,
    published_date, effective_date, category, impact_level,
    summary_fr, impact_analysis, compliance_status, document_filename
)
SELECT
    o.id, v.title_fr, v.legal_reference, v.joradp_number,
    v.pub_date::date, v.pub_date::date, v.category, v.impact_level,
    v.summary_fr, v.impact_analysis, 'conforme', v.document_filename
FROM organizations o
CROSS JOIN (VALUES
    (
        'Arrêté du 10 mai 2021 fixant la composition du dossier d''homologation et du dossier de renouvellement des dispositifs médicaux',
        'Arrêté DM du 10 Mai 2021',
        'JORADP N° 55 du 14/07/2021',
        '2021-07-14',
        'dispositifs_medicaux',
        'critique',
        'Fixe la composition détaillée des dossiers d''homologation et de renouvellement des dispositifs médicaux (Classes I, IIa, IIb et III) ainsi que les règles de classification.',
        'Référentiel direct du module Dispositifs Médicaux (fiche 6 sections et grille de recevabilité 13 points).',
        'joradp_arrete_10_05_2021_homologation_dm.pdf'
    ),
    (
        'Arrêté du 10 mai 2021 fixant les modalités de régularisation du dossier d''homologation des dispositifs médicaux',
        'Arrêté Régularisation DM du 10 Mai 2021',
        'JORADP N° 55 du 14/07/2021',
        '2021-07-14',
        'dispositifs_medicaux',
        'majeur',
        'Encadre les mesures transitoires et modalités de régularisation des dispositifs médicaux déjà commercialisés sans décision d''homologation.',
        'Intégré dans l''onglet Mesures Transitoires et le canevas Excel dérogatoire.',
        'joradp_arrete_10_05_2021_regularisation_dm.pdf'
    ),
    (
        'Loi n° 25-11 du 24 juillet 2025 modifiant et complétant la loi n° 18-07 relative à la protection des données à caractère personnel',
        'Loi n° 25-11 (ANPDP)',
        'JORADP N° 48 du 27/07/2025',
        '2025-07-27',
        'pharmacovigilance',
        'critique',
        'Renforce la protection des données personnelles et de santé (pseudonymisation, notification de violation sous 5 jours, prérogatives ANPDP).',
        'Appliqué dans les garde-fous bloquants d''anonymisation ICSR (rejet des données nominatives patients).',
        'joradp_loi_25_11_donnees_personnelles.pdf'
    ),
    (
        'Arrêté du 30 septembre 2025 fixant les éléments du dossier d''agrément de l''établissement pharmaceutique de distribution en gros',
        'Arrêté du 30 Septembre 2025',
        'JORADP N° 18 du 10/03/2026',
        '2026-03-10',
        'bpf_inspection',
        'critique',
        'Refonte 2025/2026 du dossier d''agrément, des modalités de traitement et des modifications substantielles des établissements de distribution en gros.',
        'Aligné avec la checklist Sanad Corporate Distribution en Gros (BPDG).',
        'joradp_arrete_30_09_2025_distribution.pdf'
    )
) AS v(title_fr, legal_reference, joradp_number, pub_date, category, impact_level, summary_fr, impact_analysis, document_filename)
WHERE NOT EXISTS (
    SELECT 1 FROM regulatory_watch_items r
    WHERE (r.organization_id = o.id OR r.organization_id IS NULL)
      AND r.legal_reference = v.legal_reference
);
