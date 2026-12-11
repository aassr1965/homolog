-- Migration 057 : Module Pharmacovigilance Complète — Lot 2 (BPPV v2.0 — Arrêté du 10/09/2025)
-- PGR (7 Parties / 3 Modèles CNPM), MMR / PPG, Triangle Noir (▼), PBRER / PSUR (ES-PV-04) & DSUR,
-- Signaux (<= 45j), PSE/ESI (<= 5j ouvrables), DHPC bilingue AR+FR (ES-PV-05), PASS & Audits PV.

-- 1. Plans de Gestion des Risques (PGR), MMR, PPG & Triangle Noir (▼)
CREATE TABLE IF NOT EXISTS pv_rmp_records (
    id                           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    rmp_code                     TEXT NOT NULL,
    product_name                 TEXT NOT NULL,
    inn_dci                      TEXT NOT NULL DEFAULT '',
    de_number                    TEXT NOT NULL DEFAULT '',
    version_label                TEXT NOT NULL DEFAULT '1.0',
    cnpm_model_type              TEXT NOT NULL DEFAULT 'PRESENTATION_ALGERIENNE', -- PRESENTATION_ALGERIENNE | FORMAT_INTEGRE | GENERIQUE_ABREGE | JUSTIFICATION_ABSENCE
    submission_circuit           TEXT NOT NULL DEFAULT 'DOUBLE_ANPP_CNPM',        -- ANPP | CNPM | DOUBLE_ANPP_CNPM
    parts_json                   JSONB NOT NULL DEFAULT '{}'::jsonb,              -- 7 Parties PGR (dont Partie II SI-SVIII ICH-E2E)
    has_mmrs                     BOOLEAN NOT NULL DEFAULT FALSE,
    mmr_bilingual_ar_fr          BOOLEAN NOT NULL DEFAULT TRUE,
    mmr_cnpm_deposit_date        DATE,                                            -- Dépôt CNPM >= 60 jours avant diffusion
    mmr_planned_diff_date        DATE,
    has_patient_card             BOOLEAN NOT NULL DEFAULT FALSE,
    has_controlled_access        BOOLEAN NOT NULL DEFAULT FALSE,
    has_ppg                      BOOLEAN NOT NULL DEFAULT FALSE,                  -- Programme de Prévention de la Grossesse
    ppg_max_prescription_days    INTEGER NOT NULL DEFAULT 30,                     -- <= 30 jours BPPV v2.0
    ppg_pregnancy_followup_m     INTEGER NOT NULL DEFAULT 3,                      -- +3 mois post-traitement
    is_black_triangle            BOOLEAN NOT NULL DEFAULT FALSE,                  -- Triangle noir inversé ▼ (seuil 01/07/2025, 5 ans)
    black_triangle_start_date    DATE,
    black_triangle_end_date      DATE,
    rcp_notice_mention_verified  BOOLEAN NOT NULL DEFAULT FALSE,
    status                       TEXT NOT NULL DEFAULT 'brouillon',               -- brouillon | soumis_anpp | soumis_cnpm | approuve
    created_by                   UUID REFERENCES users(id),
    created_at                   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_pv_rmp_org ON pv_rmp_records(organization_id, created_at DESC);

-- 2. Rapports Périodiques PBRER / PSUR (ICH-E2C(R2)) & DSUR (ICH-E2F) — ES-PV-04
CREATE TABLE IF NOT EXISTS pv_psur_records (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id         UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    report_kind             TEXT NOT NULL DEFAULT 'PBRER_PSUR',    -- PBRER_PSUR | DSUR_MIPH
    product_name            TEXT NOT NULL,
    inn_dci                 TEXT NOT NULL DEFAULT '',
    de_number               TEXT NOT NULL DEFAULT '',
    periodicity_rule        TEXT NOT NULL DEFAULT 'SEMESTRIEL_2ANS', -- SEMESTRIEL_2ANS | ANNUEL_2ANS | TRIENNAL | SUR_DEMANDE_ANPP | DSUR_ANNUEL
    interval_months         INTEGER NOT NULL DEFAULT 6,
    dlp_date                DATE NOT NULL,                          -- Data Lock Point
    submission_due_date     DATE NOT NULL,                          -- DLP + 70j (<=12m) ou DLP + 90j (>12m) ; DSUR +60j
    eu_aligned_date         DATE,
    algeria_annex_completed BOOLEAN NOT NULL DEFAULT FALSE,         -- Annexe nationale Algérie (7 annexes + 20 sections)
    sections_completed_cnt  INTEGER NOT NULL DEFAULT 0,             -- Sur 20 sections ICH-E2C(R2)
    summary_conclusions     TEXT NOT NULL DEFAULT '',
    status                  TEXT NOT NULL DEFAULT 'planifie',       -- planifie | en_redaction | soumis
    submitted_at            TIMESTAMPTZ,
    authority_ack_ref       TEXT NOT NULL DEFAULT '',
    created_by              UUID REFERENCES users(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_pv_psur_org ON pv_psur_records(organization_id, submission_due_date ASC);

-- 3. Signaux (<= 45j), PSE/ESI (<= 5j ouvrables), DHPC Bilingue AR+FR (ES-PV-05), PASS & Audits PV
CREATE TABLE IF NOT EXISTS pv_signals_pse_dhpc (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id          UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    record_type              TEXT NOT NULL,                         -- SIGNAL | PSE_ESI | DHPC | PASS_STUDY | PV_AUDIT
    ref_code                 TEXT NOT NULL,
    product_name             TEXT NOT NULL,
    title                    TEXT NOT NULL,
    description              TEXT NOT NULL DEFAULT '',
    detection_method         TEXT NOT NULL DEFAULT '',              -- QUALITATIVE | IC | ROR | PRR | ADS_SDR
    event_date               DATE NOT NULL DEFAULT CURRENT_DATE,
    due_date                 DATE,                                  -- Signal +45j cal | PSE +5j ouvrables | PASS +12m
    ser_required             BOOLEAN NOT NULL DEFAULT FALSE,
    dhpc_text_fr             TEXT NOT NULL DEFAULT '',
    dhpc_text_ar             TEXT NOT NULL DEFAULT '',
    cnpm_validated           BOOLEAN NOT NULL DEFAULT FALSE,
    pass_protocol_13pts_ok   BOOLEAN NOT NULL DEFAULT FALSE,
    audit_horizon            TEXT NOT NULL DEFAULT '',              -- STRATEGIQUE_2_5ANS | TACTIQUE_1AN | OPERATIONNEL
    finding_severity         TEXT NOT NULL DEFAULT '',              -- CRITIQUE | MAJEUR | MINEUR
    status                   TEXT NOT NULL DEFAULT 'ouvert',        -- ouvert | en_cours | soumis_cnpm | cloture
    submitted_at             TIMESTAMPTZ,
    cnpm_ack_ref             TEXT NOT NULL DEFAULT '',
    created_by               UUID REFERENCES users(id),
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_pv_signals_org ON pv_signals_pse_dhpc(organization_id, record_type, due_date ASC);
