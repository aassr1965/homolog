-- ============================================================================
-- Migration 067 : Complément Corpus Réglementaire Officiel Algérien
--   • 9 textes JORADP (Arrêtés 2020–2021 + Décret exécutif n° 24-196) en A4 mono-colonne
--   • 13 Notes circulaires officielles ANPP 2026 (PDF originaux anpp.dz)
--   • Note n° 13/MIPP/2026 (Échéance légale 11 juin 2027 — Établissements classés)
-- Tous insérés en veille globale (organization_id = NULL), synchronisés automatiquement par SyncGuidelinePDFsToDB.
-- ============================================================================

INSERT INTO regulatory_watch_items (
    organization_id, title_fr, legal_reference, joradp_number,
    published_date, effective_date, category, impact_level,
    summary_fr, impact_analysis, compliance_status, source_url, document_filename
)
VALUES
-- 1. Textes JORADP 2020–2024 (9 PDF A4 mono-colonne)
(
    NULL,
    'Arrêté du 26 décembre 2020 fixant le modèle du formulaire de la demande de pré-soumission des produits pharmaceutiques à l''enregistrement',
    'Arrêté du 26 Décembre 2020 (Pré-soumission)',
    'JORADP n° 78 du 27/12/2020',
    '2020-12-27', '2020-12-27', 'enregistrement', 'eleve',
    'Instaure le formulaire officiel de demande de pré-soumission obligatoire auprès de l''ANPP préalablement à tout dépôt de dossier CTD.',
    'Couvert par le volet 1.A.5 (Pré-soumission ANPP) du Cockpit CTD.',
    'en_vigueur', 'https://www.joradp.dz/FTP/jo-francais/2020/F2020078.pdf',
    'joradp_arrete_26_12_2020_presoumission.pdf'
),
(
    NULL,
    'Arrêté du 26 décembre 2020 fixant la procédure de l''évaluation documentaire et technique des dossiers d''enregistrement',
    'Arrêté du 26 Décembre 2020 (Évaluation)',
    'JORADP n° 78 du 27/12/2020',
    '2020-12-27', '2020-12-27', 'enregistrement', 'eleve',
    'Fixe les modalités d''évaluation administrative, documentaire et technico-scientifique des dossiers d''enregistrement soumis à l''ANPP.',
    'Encadre la recevabilité et le traitement des lettres de réserves / compléments CTD.',
    'en_vigueur', 'https://www.joradp.dz/FTP/jo-francais/2020/F2020078.pdf',
    'joradp_arrete_26_12_2020_evaluation_technique.pdf'
),
(
    NULL,
    'Arrêté du 26 décembre 2020 fixant la procédure de fixation des prix des médicaments par le Comité Économique Intersectoriel des Médicaments (CEIM)',
    'Arrêté du 26 Décembre 2020 (Prix CEIM)',
    'JORADP n° 78 du 27/12/2020',
    '2020-12-27', '2020-12-27', 'prix_redevances', 'eleve',
    'Définit les critères économiques, le benchmark international, le taux d''intégration et la réévaluation quinquennale des prix des médicaments par le CEIM.',
    'Complète les Décrets n° 20-326 et 23-105 et alimente le sous-module 1.H.4 / 1.H.5 (PCSU / FOB / Benchmark).',
    'en_vigueur', 'https://www.joradp.dz/FTP/jo-francais/2020/F2020078.pdf',
    'joradp_arrete_26_12_2020_prix_ceim.pdf'
),
(
    NULL,
    'Arrêté du 14 février 2021 fixant le cahier des conditions techniques à l''importation des produits pharmaceutiques et des dispositifs médicaux',
    'Arrêté du 14 Février 2021 (Importation)',
    'JORADP n° 15 du 02/03/2021',
    '2021-03-02', '2021-03-02', 'importation', 'critique',
    'Fixe le cahier des charges techniques à l''importation : durée de validité minimale des 2/3 au dédouanement, programmes prévisionnels, contrôle libératoire ANPP et chaîne du froid.',
    'Socle réglementaire des modules Libération de Lots (DCE) et Agrément d''Importation.',
    'en_vigueur', 'https://www.joradp.dz/FTP/jo-francais/2021/F2021015.pdf',
    'joradp_arrete_14_02_2021_conditions_importation.pdf'
),
(
    NULL,
    'Arrêté du 10 mai 2021 fixant la composition du dossier d''enregistrement et du dossier de renouvellement de la décision d''enregistrement des médicaments',
    'Arrêté du 10 Mai 2021 (Renouvellement DE)',
    'JORADP n° 55 du 14/07/2021',
    '2021-07-14', '2021-07-14', 'enregistrement', 'eleve',
    'Détaille les pièces administratives, pharmaceutiques, analytiques et cliniques exigées pour l''enregistrement initial et le renouvellement quinquennal de la DE des médicaments.',
    'Régit les procédures RI et RF (Renouvellement Importé / Fabriqué) dans le Studio CTD.',
    'en_vigueur', 'https://www.joradp.dz/FTP/jo-francais/2021/F2021055.pdf',
    'joradp_arrete_10_05_2021_renouvellement_de.pdf'
),
(
    NULL,
    'Arrêté du 3 octobre 2021 fixant les modalités de modification de la décision d''enregistrement des produits pharmaceutiques',
    'Arrêté du 3 Octobre 2021 (Modifications DE)',
    'JORADP n° 85 du 07/11/2021',
    '2021-11-07', '2021-11-07', 'variations', 'critique',
    'Définit les types de modifications (mineures, modérées, majeures), les conditions d''instruction et la composition des dossiers de variations post-enregistrement.',
    'Socle juridique direct du moteur Sanad Variations et de la Ligne Directrice LD-DEPP07/V01.',
    'en_vigueur', 'https://www.joradp.dz/FTP/jo-francais/2021/F2021085.pdf',
    'joradp_arrete_03_10_2021_modif_de.pdf'
),
(
    NULL,
    'Arrêté du 3 octobre 2021 fixant les modalités d''étude de la demande et le modèle du formulaire de pré-soumission des produits pharmaceutiques',
    'Arrêté du 3 Octobre 2021 (Pré-soumission)',
    'JORADP n° 87 du 17/11/2021',
    '2021-11-17', '2021-11-17', 'enregistrement', 'eleve',
    'Actualise les modalités d''étude de la demande de pré-soumission auprès de l''ANPP et fixe le modèle révisé du formulaire.',
    'Applicable à toute nouvelle soumission NI, NF, MI et MF (Volet 1.A.5).',
    'en_vigueur', 'https://www.joradp.dz/FTP/jo-francais/2021/F2021087.pdf',
    'joradp_arrete_03_10_2021_presoumission.pdf'
),
(
    NULL,
    'Arrêté du 4 octobre 2021 fixant les critères d''exonération des médicaments génériques et biothérapeutiques similaires de l''étude de bioéquivalence',
    'Arrêté du 4 Octobre 2021 (Bioéquivalence)',
    'JORADP n° 87 du 17/11/2021',
    '2021-11-17', '2021-11-17', 'enregistrement', 'eleve',
    'Fixe les critères scientifiques d''exonération d''étude de bioéquivalence (Biowaiver BCS, solutions aqueuses, dosages proportionnels) pour les génériques et biosimilaires.',
    'Directement applicable au Module 5 et à la pièce 1.M.P.3 du Cockpit CTD.',
    'en_vigueur', 'https://www.joradp.dz/FTP/jo-francais/2021/F2021087.pdf',
    'joradp_arrete_04_10_2021_bioequivalence.pdf'
),
(
    NULL,
    'Décret exécutif n° 24-196 du 11 juin 2024 modifiant et complétant le décret exécutif n° 06-198 relatif aux établissements classés pour la protection de l''environnement',
    'Décret Exécutif N° 24-196',
    'JORADP n° 42 du 19/06/2024',
    '2024-06-19', '2024-06-19', 'etablissements', 'critique',
    'Modifie la réglementation des établissements classés (ICPE) et encadre la régularisation environnementale obligatoire exigée pour l''agrément d''ouverture des fabricants pharmaceutiques.',
    'Lié à l''Arrêté du 22/09/2025 (Agrément d''ouverture fabrication) et à la Note n° 13/MIPP/2026 (échéance légale : 11 juin 2027).',
    'en_vigueur', 'https://www.joradp.dz/FTP/jo-francais/2024/F2024042.pdf',
    'joradp_decret_24_196_etablissements_classes.pdf'
),

-- 2. Notes circulaires officielles ANPP & MIPP 2026 (14 fiches, 13 PDF originaux anpp.dz + Note 13/MIPP/2026)
(
    NULL,
    'Note n° 28-2026 — Modalités de dépôt des dossiers d''homologation des dispositifs médicaux sous format numérique',
    'ANPP Note N° 28-2026',
    'Note ANPP du 15/03/2026',
    '2026-03-15', '2026-03-15', 'dm', 'critique',
    'Impose et encadre le dépôt dématérialisé (format numérique structuré) des dossiers d''homologation des dispositifs médicaux auprès de la DDM / ANPP.',
    'Applicable directement aux exports numériques du module Dispositifs Médicaux.',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_28_2026_dm_numerique.pdf'
),
(
    NULL,
    'Note n° 29-2026 — Mise en œuvre du Guide algérien des Bonnes Pratiques de Pharmacovigilance (BPPV v2)',
    'ANPP Note N° 29-2026',
    'Note ANPP du 16/03/2026',
    '2026-03-16', '2026-03-16', 'pharmacovigilance', 'critique',
    'Officialise l''entrée en application opérationnelle du Guide algérien des Bonnes Pratiques de Pharmacovigilance (BPPV v2) pour tous les établissements pharmaceutiques.',
    'Complète le Guide BPPV v2 et le module Pharmacovigilance SANAD (PSMF, ICSR E2B(R3), PGR, PBRER).',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_29_2026_bppv.pdf'
),
(
    NULL,
    'Note n° 30-2026 — Profil exigé pour le Responsable de Pharmacovigilance (QPPV / RLPV)',
    'ANPP Note N° 30-2026',
    'Note ANPP du 16/03/2026',
    '2026-03-16', '2026-03-16', 'pharmacovigilance', 'critique',
    'Précise les qualifications, conditions de résidence, formation et responsabilités exigées pour la désignation du QPPV / RLPV dans le cadre des BPPV.',
    'Directement vérifié dans l''onglet Gouvernance QPPV/RLPV du module Pharmacovigilance SANAD.',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_30_2026_profil_qppv.pdf'
),
(
    NULL,
    'Note n° 31-2026 — Renforcement du contrôle de la publicité des produits pharmaceutiques',
    'ANPP Note N° 31-2026',
    'Note ANPP du 26/03/2026',
    '2026-03-26', '2026-03-26', 'exploitation', 'eleve',
    'Rappelle et renforce le contrôle préalable de toute publicité et information médicale portant sur les produits pharmaceutiques sous la responsabilité du PDT.',
    'Impacte les établissements d''exploitation et le visa préalable PDT des supports promotionnels.',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_31_2026_publicite.pdf'
),
(
    NULL,
    'Note n° 36-2026 — Pratiques de confiance réglementaire (Reliance) pour l''enregistrement et la modification des DE',
    'ANPP Note N° 36-2026',
    'Note ANPP (Avril 2026)',
    '2026-04-15', '2026-04-15', 'enregistrement', 'eleve',
    'Encadre la mise en œuvre de la voie de confiance réglementaire (Reliance) et de reconnaissance pour l''enregistrement initial et les variations des produits pharmaceutiques.',
    'Associée au parcours Reliance intégré au Cockpit CTD SANAD.',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_36_2026_reliance_enreg.pdf'
),
(
    NULL,
    'Note n° 37-2026 — Pratiques de confiance réglementaire (Reliance) en matière de pharmacovigilance',
    'ANPP Note N° 37-2026',
    'Note ANPP (Avril 2026)',
    '2026-04-15', '2026-04-15', 'pharmacovigilance', 'eleve',
    'Précise les modalités d''application de la confiance réglementaire (Reliance) dans le domaine de la pharmacovigilance.',
    'Associée à la Ligne Directrice ANPP Reliance PV déjà intégrée.',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_37_2026_reliance_pv.pdf'
),
(
    NULL,
    'Note n° 39-2026 — Obligation de levée globale (et non partielle) des réserves sur les dossiers d''homologation DM',
    'ANPP Note N° 39-2026',
    'Note ANPP du 22/04/2026',
    '2026-04-22', '2026-04-22', 'dm', 'critique',
    'Exige que toute réponse aux réserves émises sur un dossier d''homologation de dispositif médical soit soumise en une seule levée globale complète (tout dépôt partiel est rejeté).',
    'Règle impérative pour le suivi des compléments et réserves DM dans SANAD.',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_39_2026_levee_reserves_dm.pdf'
),
(
    NULL,
    'Note n° 42-2026 — Mise en conformité des mentions obligatoires sur les articles de conditionnement des PP et DM',
    'ANPP Note N° 42-2026',
    'Note ANPP du 11/05/2026',
    '2026-05-11', '2026-05-11', 'conditionnement', 'critique',
    'Exige la stricte conformité des mentions obligatoires bilingues sur les étuis, étiquettes, notices et articles de conditionnement des médicaments et dispositifs médicaux.',
    'Renforce les contrôles du sous-module 1.P.2 (Notices & Maquettes) et du verrou de parité FR/AR.',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_42_2026_conditionnement.pdf'
),
(
    NULL,
    'Note n° 43-2026 — Pratiques de confiance réglementaire (Reliance) en matière d''inspection BPF',
    'ANPP Note N° 43-2026',
    'Note ANPP (Mai 2026)',
    '2026-05-15', '2026-05-15', 'bpf', 'eleve',
    'Met en application la ligne directrice relative à la confiance réglementaire et la reconnaissance en matière d''inspections des Bonnes Pratiques de Fabrication.',
    'Associée aux certificats BPF/GMP des sites fabricants (1.M.S.2 / 1.M.P.2) et au module Inspections.',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_43_2026_reliance_bpf.pdf'
),
(
    NULL,
    'Note n° 44-2026 — Obligation de joindre une attestation de situation fiscale apurée des taxes pour tout dépôt de dossier auprès de l''ANPP',
    'ANPP Note N° 44-2026',
    'Note ANPP du 18/05/2026',
    '2026-05-18', '2026-05-18', 'prix_redevances', 'critique',
    'Rend obligatoire la présentation d''une attestation de situation fiscale apurée des taxes (extrait de rôle apuré) pour tout dépôt de dossier (PP ou DM) auprès de l''ANPP.',
    'Pièce administrative bloquante à vérifier avant tout dépôt de dossier CTD, Variation ou Homologation DM.',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_44_2026_situation_fiscale.pdf'
),
(
    NULL,
    'Note n° 13/MIPP/2026 — Rappel aux fabricants de l''obligation de régulariser le statut d''établissement classé (Décret n° 24-196) avant le 11 juin 2027',
    'Note N° 13/MIPP/2026',
    'Note MIPP du 26/07/2026',
    '2026-07-26', '2027-06-11', 'etablissements', 'critique',
    'Rappelle à tous les établissements pharmaceutiques de fabrication l''obligation impérative de régulariser leur statut d''établissement classé (protection de l''environnement, Décret exécutif n° 24-196) avant l''échéance légale du 11 juin 2027.',
    'Échéance réglementaire critique au 11/06/2027 à suivre dans Sanad Corporate (Agrément Fabrication). PDF joint : Décret exécutif n° 24-196.',
    'en_vigueur', 'https://www.joradp.dz/FTP/jo-francais/2024/F2024042.pdf',
    'joradp_decret_24_196_etablissements_classes.pdf'
),
(
    NULL,
    'Note n° 60-2026 — Exigences relatives à la réalisation effective des transferts analytiques pour les lots fabriqués localement',
    'ANPP Note N° 60-2026',
    'Note ANPP du 27/10/2026',
    '2026-10-27', '2026-10-27', 'controle_qualite', 'critique',
    'Impose la réalisation effective et documentée des transferts de méthodes analytiques pour tous les lots de médicaments fabriqués localement (validation sur site LCQ).',
    'Impacte directement la section 3.2.R.2 (Validation analytique sur site) et la libération du 1er lot DCE.',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_60_2026_transferts_analytiques.pdf'
),
(
    NULL,
    'Note n° 62-2026 — Exigences relatives aux études de stabilité des dispositifs médicaux et des DMDIV',
    'ANPP Note N° 62-2026',
    'Note ANPP du 10/11/2026',
    '2026-11-10', '2026-11-10', 'dm', 'critique',
    'Précise les exigences techniques de conduite et de documentation des études de stabilité (temps réel et accélérée) pour les dispositifs médicaux et dispositifs de diagnostic in vitro (DMDIV).',
    'Applicable à la section Stabilité du dossier technique d''homologation DM (Arrêté du 10 mai 2021).',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_62_2026_stabilite_dm.pdf'
),
(
    NULL,
    'Note n° 63-2026 — Ligne directrice des pratiques de confiance réglementaire (Reliance) en matière de pharmacovigilance en Algérie',
    'ANPP Note N° 63-2026',
    'Note ANPP (Nov. 2026)',
    '2026-11-15', '2026-11-15', 'pharmacovigilance', 'eleve',
    'Complète et met à jour le dispositif de confiance réglementaire (Reliance) applicable à la pharmacovigilance en Algérie.',
    'Complète la Note n° 37-2026 et la Ligne Directrice ANPP-LD-RELIANCE-PV.',
    'en_vigueur', 'https://anpp.dz/fr/notes/',
    'anpp_note_63_2026_reliance_pv_v2.pdf'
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
