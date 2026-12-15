-- ============================================================================
-- Migration 068 : Mise en conformité Workflows 2026 (Notes ANPP 28/39/44/60/62-2026,
-- Note 13/MIPP/2026 Décret 24-196 & Arrêté du 14/02/2021 règle des 2/3)
-- ============================================================================

-- 1. Arrêté du 14/02/2021 : Colonnes de contrôle de validité résiduelle (règle des 2/3 au dédouanement)
ALTER TABLE import_lot_releases
    ADD COLUMN IF NOT EXISTS customs_arrival_date DATE,
    ADD COLUMN IF NOT EXISTS shelf_life_ratio_pct REAL,
    ADD COLUMN IF NOT EXISTS meets_two_thirds_rule BOOLEAN NOT NULL DEFAULT TRUE;

-- 2. Note ANPP n° 44-2026 : Backfill pièce 1.A.10 (Attestation de situation fiscale apurée) sur les dossiers CTD existants
INSERT INTO dossier_checklist_items (
    dossier_id, module_number, sub_module, item_code,
    title_fr, title_ar, description_fr,
    requirement_level, is_mandatory, status, sort_order
)
SELECT
    d.id, 1, '1.A', '1.A.10',
    'Attestation de situation fiscale apurée des taxes (Note ANPP n° 44-2026)',
    'شهادة تسوية الوضعية الجبائية الخالية من الديون (مذكرة الوكالة رقم 44-2026)',
    'Extrait de rôle / attestation fiscale apurée (< 3 mois) exigée pour tout dépôt auprès de l''ANPP (Note n° 44-2026 du 18/05/2026)',
    'E', TRUE, 'manquant', 95
FROM dossiers d
WHERE d.procedure_code IN ('NI', 'RI', 'MI', 'NF', 'RF', 'MF')
  AND NOT EXISTS (
      SELECT 1 FROM dossier_checklist_items ci
      WHERE ci.dossier_id = d.id AND ci.item_code = '1.A.10'
  );

-- 3. Note ANPP n° 60-2026 : Backfill pièce 3.2.R.2.TA (Transfert analytique effectif) sur dossiers CTD fabrication locale (NF / MF)
INSERT INTO dossier_checklist_items (
    dossier_id, module_number, sub_module, item_code,
    title_fr, title_ar, description_fr,
    requirement_level, is_mandatory, status, sort_order
)
SELECT
    d.id, 3, '3.CMC', '3.2.R.2.TA',
    'Protocole et Rapport de Transfert Analytique Effectif sur site LCQ (Note ANPP n° 60-2026)',
    'بروتوكول وتقرير التحويل التحليلي الفعلي بمخبر مراقبة الجودة (مذكرة الوكالة رقم 60-2026)',
    'Exigence impérative de réalisation effective des transferts de méthodes analytiques pour les lots fabriqués localement (Note n° 60-2026 du 27/10/2026)',
    'E', TRUE, 'manquant', 525
FROM dossiers d
WHERE d.procedure_code IN ('NF', 'MF')
  AND NOT EXISTS (
      SELECT 1 FROM dossier_checklist_items ci
      WHERE ci.dossier_id = d.id AND ci.item_code = '3.2.R.2.TA'
  );

-- 4. Notes ANPP n° 44-2026 & n° 62-2026 : Backfill DM.A.6 (Situation fiscale) & DM.T.4 (Études de stabilité DM/DMDIV) sur dossiers DM existants
INSERT INTO dossier_checklist_items (
    dossier_id, module_number, sub_module, item_code,
    title_fr, title_ar, description_fr,
    requirement_level, is_mandatory, status, sort_order
)
SELECT
    d.id, 1, 'DM.A', 'DM.A.6',
    'Attestation de situation fiscale apurée des taxes (Note ANPP n° 44-2026)',
    'شهادة تسوية الوضعية الجبائية الخالية من الديون (مذكرة الوكالة رقم 44-2026)',
    'Extrait de rôle / attestation fiscale apurée (< 3 mois) obligatoire pour tout dépôt DM auprès de l''ANPP',
    'E', TRUE, 'manquant', 65
FROM dossiers d
WHERE (d.procedure_code = 'HOMOLOG_DM' OR d.medical_device_id IS NOT NULL)
  AND NOT EXISTS (
      SELECT 1 FROM dossier_checklist_items ci
      WHERE ci.dossier_id = d.id AND ci.item_code = 'DM.A.6'
  );

INSERT INTO dossier_checklist_items (
    dossier_id, module_number, sub_module, item_code,
    title_fr, title_ar, description_fr,
    requirement_level, is_mandatory, status, sort_order
)
SELECT
    d.id, 3, 'DM.T', 'DM.T.4',
    'Études de stabilité DM / DMDIV : temps réel, accélérée, après ouverture & transport (Note ANPP n° 62-2026)',
    'دراسات استقرار المستلزمات الطبية والمخبرية (الزمن الحقيقي، المسرّع، بعد الفتح والنقل — مذكرة 62-2026)',
    'Protocole et rapports de stabilité complets conformément aux exigences de la Note ANPP n° 62-2026 du 10/11/2026',
    'E', TRUE, 'manquant', 135
FROM dossiers d
WHERE (d.procedure_code = 'HOMOLOG_DM' OR d.medical_device_id IS NOT NULL)
  AND NOT EXISTS (
      SELECT 1 FROM dossier_checklist_items ci
      WHERE ci.dossier_id = d.id AND ci.item_code = 'DM.T.4'
  );

-- 5. Note n° 13/MIPP/2026 & Décret exécutif n° 24-196 : Backfill FAB.ENV.01 (Établissement classé ICPE — échéance 11/06/2027)
INSERT INTO corporate_checklist_items (
    application_id, item_code, title, section, requirement_level,
    is_mandatory, sort_order, condition_rule, status
)
SELECT
    a.id,
    'FAB.ENV.01',
    'Autorisation environnementale / Décision de régularisation d''établissement classé (Décret 24-196 & Note 13/MIPP/2026 — Échéance légale : 11 juin 2027)',
    'TECHNIQUE_LOCAUX',
    'E',
    TRUE,
    175,
    'Obligatoire pour tout établissement de fabrication (régularisation impérative avant le 11/06/2027)',
    'manquant'
FROM corporate_applications a
WHERE a.category = 'fabrication'
  AND a.nature IN ('ouverture_initiale', 'agrement_initial', 'renouvellement')
  AND NOT EXISTS (
      SELECT 1 FROM corporate_checklist_items cci
      WHERE cci.application_id = a.id AND cci.item_code = 'FAB.ENV.01'
  );
