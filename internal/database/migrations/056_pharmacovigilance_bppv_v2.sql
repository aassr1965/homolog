-- Migration 056 : Module Pharmacovigilance Complète (BPPV v2.0 — Arrêté interministériel du 10/09/2025)
-- Lot 1 : Gouvernance QPPV/RLPV Algérie, PSMF structuré (7 sections + 9 Annexes A-I + Logbook 5 ans),
--         Registre ICSR (ICH-E2D / E2B(R3) / e-Reporting CNPM / SLA / Anonymisation Loi 25-11)
--         et Déclarations Trimestrielles « Évènements Zéro » (ES-PV-02).

-- 1. Gouvernance QPPV / RLPV Algérie
CREATE TABLE IF NOT EXISTS pv_qppv_profiles (
    organization_id          UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    full_name                TEXT NOT NULL DEFAULT '',
    qualification            TEXT NOT NULL DEFAULT 'Docteur en Pharmacie', -- Pharmacien / Docteur en Pharmacie
    resides_in_algeria       BOOLEAN NOT NULL DEFAULT TRUE,
    is_multinational         BOOLEAN NOT NULL DEFAULT FALSE,
    is_full_time             BOOLEAN NOT NULL DEFAULT TRUE,
    experience_years         NUMERIC(4,1) NOT NULL DEFAULT 2.0,
    transitional_period_end  DATE,
    last_training_date       DATE,          -- Formation continue biennale obligatoire
    on_call_phone_24_7       TEXT NOT NULL DEFAULT '',
    email                    TEXT NOT NULL DEFAULT '',
    backup_qppv_name         TEXT NOT NULL DEFAULT '',
    backup_qppv_phone        TEXT NOT NULL DEFAULT '',
    cnpm_ereporting_users    JSONB NOT NULL DEFAULT '[]'::jsonb, -- Max 3 utilisateurs désignés CNPM
    delegation_contracts     TEXT NOT NULL DEFAULT '',
    performance_target_pct   NUMERIC(5,2) NOT NULL DEFAULT 90.00,
    bcp_summary              TEXT NOT NULL DEFAULT '', -- Plan de continuité d'activité PV
    last_change_notified_at  DATE,          -- Notification changement ANPP/CNPM <= 15 jours
    updated_by               UUID REFERENCES users(id),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Dossier Maître du Système de Pharmacovigilance (PSMF — 7 sections + 9 Annexes A-I)
CREATE TABLE IF NOT EXISTS pv_psmf_records (
    organization_id          UUID PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
    psmf_code                TEXT NOT NULL DEFAULT '',
    version_label            TEXT NOT NULL DEFAULT '1.0',
    scope_mode               TEXT NOT NULL DEFAULT 'NATIONAL_ALGERIE', -- NATIONAL_ALGERIE | DUAL_GLOBAL_ALGERIE
    global_psmf_ref          TEXT NOT NULL DEFAULT '',
    status                   TEXT NOT NULL DEFAULT 'brouillon',        -- brouillon | en_vigueur | archive
    retention_years_post_end INTEGER NOT NULL DEFAULT 5,               -- +5 ans après arrêt du système (BPPV v2.0)
    anpp_summary_text        TEXT NOT NULL DEFAULT '',                 -- Résumé PSMF pour la base nationale ANPP
    sections_json            JSONB NOT NULL DEFAULT '{}'::jsonb,       -- 7 sections structurées BPPV v2.0
    annexes_json             JSONB NOT NULL DEFAULT '{}'::jsonb,       -- 9 Annexes (A à I)
    signed_by_id             UUID REFERENCES users(id),
    signed_at                TIMESTAMPTZ,
    updated_by               UUID REFERENCES users(id),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Journal immuable des modifications PSMF (Logbook 5 ans)
CREATE TABLE IF NOT EXISTS pv_psmf_logbook (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    version_label   TEXT NOT NULL,
    section_ref     TEXT NOT NULL,
    change_summary  TEXT NOT NULL,
    reason          TEXT NOT NULL DEFAULT '',
    changed_by      UUID REFERENCES users(id),
    changed_by_name TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_pv_psmf_logbook_org ON pv_psmf_logbook(organization_id, created_at DESC);

-- 4. Registre ICSR (Individual Case Safety Reports — ICH E2B(R3) / e-Reporting CNPM)
CREATE TABLE IF NOT EXISTS pv_icsr_cases (
    id                        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id           UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    worldwide_case_id         TEXT NOT NULL,
    case_version              INTEGER NOT NULL DEFAULT 1,
    report_type               TEXT NOT NULL DEFAULT 'initial',       -- initial | follow_up | nullification
    master_case_id            UUID REFERENCES pv_icsr_cases(id),
    status                    TEXT NOT NULL DEFAULT 'brouillon',     -- brouillon | valide_qppv | soumis_cnpm | annule
    retention_policy          TEXT NOT NULL DEFAULT 'PERMANENT',     -- Conservation permanente BPPV v2.0

    -- Circuit réglementaire & Moteur SLA légal BPPV v2.0
    reporting_channel         TEXT NOT NULL DEFAULT 'POST_AMM',      -- POST_AMM | EUL_URGENCE | ESSAI_CLINIQUE_SUSAR
    day_zero                  TIMESTAMPTZ NOT NULL DEFAULT NOW(),    -- J0 : date de réception initiale
    sla_due_at                TIMESTAMPTZ NOT NULL,                  -- Échéance légale CNPM / CIOMS
    miph_due_at               TIMESTAMPTZ,                           -- Échéance MIPh (Art. 395-396 <= 7j essais cliniques)
    submitted_at              TIMESTAMPTZ,
    cnpm_ack_ref              TEXT NOT NULL DEFAULT '',

    -- Critère 1 ICH-E2D : Patient identifiable anonymisé (Loi 18-07 / Loi 25-11)
    patient_code_anon         TEXT NOT NULL,                         -- Jamais de nom en clair (ex: DZ-PAT-001 ou MSK)
    patient_age_value         NUMERIC(6,2),
    patient_age_unit          TEXT NOT NULL DEFAULT 'a',             -- UCUM: a (année), mo (mois), d (jour)
    patient_age_group         TEXT NOT NULL DEFAULT '',              -- Nouveau-né, Enfant, Adolescent, Adulte, Sujet âgé
    patient_sex               TEXT NOT NULL DEFAULT 'UNK',           -- M | F | UNK | MSK
    patient_weight_kg         NUMERIC(6,2),
    is_pregnancy_case         BOOLEAN NOT NULL DEFAULT FALSE,
    parent_case_ref           TEXT NOT NULL DEFAULT '',

    -- Critère 2 ICH-E2D : Notificateur identifiable
    reporter_qualification    TEXT NOT NULL DEFAULT 'Medecin',       -- Medecin | Pharmacien | Dentiste | Patient | Point_Focal_PV | Litterature
    reporter_wilaya           TEXT NOT NULL DEFAULT '',
    reporter_institution      TEXT NOT NULL DEFAULT '',
    literature_vancouver_ref  TEXT NOT NULL DEFAULT '',              -- Citation style Vancouver + champ C.4.r.2

    -- Critère 3 ICH-E2D : Médicament suspect (Biologiques : nom commercial + n° lot obligatoires)
    suspect_brand_name        TEXT NOT NULL,
    suspect_inn_dci           TEXT NOT NULL DEFAULT '',
    suspect_de_number         TEXT NOT NULL DEFAULT '',
    is_biological             BOOLEAN NOT NULL DEFAULT FALSE,
    suspect_batch_number      TEXT NOT NULL DEFAULT '',
    suspect_dosage            TEXT NOT NULL DEFAULT '',
    suspect_route             TEXT NOT NULL DEFAULT '',
    suspect_indication        TEXT NOT NULL DEFAULT '',
    suspect_idmp_code         TEXT NOT NULL DEFAULT '',
    suspect_start_date        DATE,
    suspect_end_date          DATE,
    action_taken              TEXT NOT NULL DEFAULT 'Inconnu',       -- Arret | Reduction | Inchange | Inconnu
    dechallenge_positive      TEXT NOT NULL DEFAULT 'UNK',
    rechallenge_positive      TEXT NOT NULL DEFAULT 'UNK',
    is_quality_defect         BOOLEAN NOT NULL DEFAULT FALSE,

    -- Critère 4 ICH-E2D : Effet indésirable + MedDRA + Gravité + Narratif chronologique
    reaction_term             TEXT NOT NULL,
    meddra_version            TEXT NOT NULL DEFAULT '27.1',
    meddra_llt_code           TEXT NOT NULL DEFAULT '',
    meddra_pt_code            TEXT NOT NULL DEFAULT '',
    meddra_soc_name           TEXT NOT NULL DEFAULT '',
    reaction_onset_date       DATE,
    reaction_outcome          TEXT NOT NULL DEFAULT 'Inconnu',       -- Gueri | En_cours | Sequelles | Deces | Inconnu
    is_serious                BOOLEAN NOT NULL DEFAULT FALSE,
    serious_death             BOOLEAN NOT NULL DEFAULT FALSE,
    serious_life_threatening  BOOLEAN NOT NULL DEFAULT FALSE,
    serious_hospitalization   BOOLEAN NOT NULL DEFAULT FALSE,
    serious_disability        BOOLEAN NOT NULL DEFAULT FALSE,
    serious_congenital        BOOLEAN NOT NULL DEFAULT FALSE,
    serious_other_medically   BOOLEAN NOT NULL DEFAULT FALSE,
    narrative_chronological   TEXT NOT NULL DEFAULT '',

    -- Imputabilité (OMS-UMC, Méthode française, OMS-AEFI)
    oms_umc_score             TEXT NOT NULL DEFAULT 'Inclassable',
    french_method_score       TEXT NOT NULL DEFAULT '',
    oms_aefi_score            TEXT NOT NULL DEFAULT '',

    -- Annulation motivée (jamais de DELETE physique)
    nullification_reason      TEXT NOT NULL DEFAULT '',
    created_by                UUID REFERENCES users(id),
    validated_by              UUID REFERENCES users(id),
    created_at                TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, worldwide_case_id)
);
CREATE INDEX IF NOT EXISTS idx_pv_icsr_org_sla ON pv_icsr_cases(organization_id, status, sla_due_at);

-- 5. Déclarations Trimestrielles « Évènements Zéro » (ES-PV-02 — CNPM)
CREATE TABLE IF NOT EXISTS pv_zero_reports (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    report_year          INTEGER NOT NULL,
    report_quarter       INTEGER NOT NULL CHECK (report_quarter BETWEEN 1 AND 4),
    icsr_count_in_period INTEGER NOT NULL DEFAULT 0,
    reconciliation_notes TEXT NOT NULL DEFAULT '',
    status               TEXT NOT NULL DEFAULT 'soumis_cnpm',
    submitted_by         UUID REFERENCES users(id),
    submitted_by_name    TEXT NOT NULL DEFAULT '',
    submitted_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, report_year, report_quarter)
);
CREATE INDEX IF NOT EXISTS idx_pv_zero_reports_org ON pv_zero_reports(organization_id, report_year DESC, report_quarter DESC);
