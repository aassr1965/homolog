-- ============================================================================
-- Migration 060 : Embarquement des 17 Textes Officiels JORADP (Format A4 Épuré)
-- dans la Veille Juridique & correction des références JORADP vérifiées
-- ============================================================================

-- 1. Rattacher les PDF A4 aux fiches existantes de regulatory_watch_items (+ correction des 5 n° JO vérifiés)
UPDATE regulatory_watch_items
SET document_filename = 'joradp_loi_18_11_sante.pdf'
WHERE legal_reference = 'Loi n° 18-11' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_decret_19_190_anpp.pdf'
WHERE legal_reference = 'Décret Exécutif N° 19-190' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_decret_21_82_etablissements_pharma.pdf'
WHERE legal_reference = 'Décret Exécutif N° 21-82' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_arrete_05_10_2021_distribution_bpdg.pdf'
WHERE legal_reference = 'Arrêté du 5 Octobre 2021' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_arrete_20_12_2021_importation.pdf',
    joradp_number = 'JORADP N° 09 du 02/02/2022'
WHERE legal_reference = 'Arrêté du 20 Décembre 2021' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_arrete_27_12_2020_dossier_ctd.pdf',
    joradp_number = 'JORADP N° 78 du 27/12/2020'
WHERE legal_reference = 'Arrêté CTD du 27 Décembre 2020' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_arrete_23_06_2021_modif_dm.pdf'
WHERE legal_reference = 'Arrêté du 23 Juin 2021' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_decret_22_247_bpf.pdf',
    joradp_number = 'JORADP N° 46 du 06/07/2022'
WHERE legal_reference = 'Décret Exécutif N° 22-247' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_decret_23_105_ceim_prix.pdf'
WHERE legal_reference = 'Décret Exécutif N° 20-326 / 23-105' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_decret_24_112_psychotropes.pdf',
    joradp_number = 'JORADP N° 19 du 18/03/2024'
WHERE legal_reference = 'Décret Exécutif N° 24-112 / 19-379' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_decret_21_551_redevances_anpp.pdf'
WHERE legal_reference = 'Décret Exécutif N° 21-551' AND (document_filename IS NULL OR document_filename = '');

UPDATE regulatory_watch_items
SET document_filename = 'joradp_loi_15_04_signature_electronique.pdf'
WHERE legal_reference = 'Loi 15-04 / Loi 18-07 / 21 CFR Part 11' AND (document_filename IS NULL OR document_filename = '');

-- 2. Ajouter les fiches individuelles manquantes (20-324, 20-325, 20-326, 19-379, Loi 18-07) pour toutes les organisations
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
        'Décret exécutif n° 20-324 du 22 novembre 2020 relatif aux modalités d''homologation des dispositifs médicaux à usage de la médecine humaine',
        'Décret Exécutif N° 20-324',
        'JORADP N° 69 du 25/11/2020',
        '2020-11-25',
        'dispositifs_medicaux',
        'critique',
        'Fixe les conditions et modalités d''homologation, de renouvellement, de modification et de retrait des dispositifs médicaux en Algérie.',
        'Socle juridique du module Dispositifs Médicaux (6 sections, 8 gabarits DDM et mesures transitoires).',
        'joradp_decret_20_324_homologation_dm.pdf'
    ),
    (
        'Décret exécutif n° 20-325 du 22 novembre 2020 relatif aux modalités d''enregistrement des produits pharmaceutiques',
        'Décret Exécutif N° 20-325',
        'JORADP N° 69 du 25/11/2020',
        '2020-11-25',
        'enregistrement_amm',
        'critique',
        'Fixe les conditions d''enregistrement des médicaments à usage humain auprès de l''ANPP, la durée quinquennale et les motifs de retrait.',
        'Socle juridique du Studio CTD (Modules 1 à 5) et des variations post-AMM.',
        'joradp_decret_20_325_enregistrement_medicaments.pdf'
    ),
    (
        'Décret exécutif n° 20-326 du 22 novembre 2020 fixant les missions, la composition, l''organisation et le fonctionnement du comité économique intersectoriel des médicaments',
        'Décret Exécutif N° 20-326',
        'JORADP N° 69 du 25/11/2020',
        '2020-11-25',
        'redevances_tarifs',
        'majeur',
        'Institue le Comité économique intersectoriel des médicaments (CEIM) chargé de la fixation des prix des médicaments enregistrés.',
        'Intégré au référentiel Prix (PCSU / FOB) et structure de prix DEPP.',
        'joradp_decret_20_326_ceim_prix.pdf'
    ),
    (
        'Décret exécutif n° 19-379 du 31 décembre 2019 fixant les modalités de contrôle administratif, technique et de sécurité des substances et médicaments ayant des propriétés psychotropes',
        'Décret Exécutif N° 19-379',
        'JORADP N° 01 du 05/01/2020',
        '2020-01-05',
        'pharmacovigilance',
        'critique',
        'Fixe les règles strictes de détention, registres cotés et paraphés, ordonnances sécurisées et contrôle des substances et médicaments psychotropes.',
        'Texte fondateur complété par le Décret n° 24-112.',
        'joradp_decret_19_379_psychotropes.pdf'
    ),
    (
        'Loi n° 18-07 du 10 juin 2018 relative à la protection des personnes physiques dans le traitement des données à caractère personnel',
        'Loi n° 18-07 (ANPDP)',
        'JORADP N° 34 du 10/06/2018',
        '2018-06-10',
        'bpf_inspection',
        'critique',
        'Encadre la protection des données personnelles et de santé en Algérie (anonymisation obligatoire des patients en pharmacovigilance).',
        'Appliqué dans les garde-fous ICSR (anonymisation MSK) et le chiffrement AES-256-GCM.',
        'joradp_loi_18_07_donnees_personnelles.pdf'
    )
) AS v(title_fr, legal_reference, joradp_number, pub_date, category, impact_level, summary_fr, impact_analysis, document_filename)
WHERE NOT EXISTS (
    SELECT 1 FROM regulatory_watch_items r
    WHERE (r.organization_id = o.id OR r.organization_id IS NULL)
      AND r.legal_reference = v.legal_reference
);
