-- =============================================================================
-- Migration 074 : Module Optionnel « Sanad eQMS » (Jalon 3.7)
-- Système de Management de la Qualité Électronique BPF (Décret exécutif 22-247)
-- Déviations, CAPA (+VOE), Change Control (+Passerelle Variations LD-DEPP07),
-- Audits internes/fournisseurs, Réclamations qualité & Formations SOP
-- =============================================================================

-- 1. Déviations & Non-Conformités BPF
CREATE TABLE IF NOT EXISTS eqms_deviations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    deviation_code VARCHAR(60) NOT NULL,
    title VARCHAR(255) NOT NULL,
    category VARCHAR(60) NOT NULL DEFAULT 'production', -- production | controle_qualite | chaine_froid | distribution_bpdg | utilites_cvc | autre
    severity VARCHAR(20) NOT NULL DEFAULT 'majeure' CHECK (severity IN ('mineure', 'majeure', 'critique')),
    status VARCHAR(30) NOT NULL DEFAULT 'ouverte' CHECK (status IN ('ouverte', 'investigation', 'plan_action', 'cloturee')),
    medicine_id UUID REFERENCES medicines(id) ON DELETE SET NULL,
    medical_device_id UUID REFERENCES medical_devices(id) ON DELETE SET NULL,
    manufacturing_site_id UUID REFERENCES manufacturing_sites(id) ON DELETE SET NULL,
    batch_number VARCHAR(100) NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    containment_action TEXT NOT NULL DEFAULT '',
    quarantine_applied BOOLEAN NOT NULL DEFAULT FALSE,
    root_cause_method VARCHAR(30) NOT NULL DEFAULT '5_whys', -- 5_whys | ishikawa_6m | autre
    root_cause_data JSONB NOT NULL DEFAULT '{}'::jsonb,
    impact_assessment TEXT NOT NULL DEFAULT '',
    ged_document_id UUID REFERENCES ged_documents(id) ON DELETE SET NULL,
    reported_by UUID REFERENCES users(id) ON DELETE SET NULL,
    assigned_to UUID REFERENCES users(id) ON DELETE SET NULL,
    closed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    closed_at TIMESTAMPTZ,
    seal_hash VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, deviation_code)
);

CREATE INDEX IF NOT EXISTS idx_eqms_deviations_org_status ON eqms_deviations(organization_id, status);

-- 2. CAPA (Actions Correctives et Préventives avec VOE bloquante)
CREATE TABLE IF NOT EXISTS eqms_capas (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    capa_code VARCHAR(60) NOT NULL,
    title VARCHAR(255) NOT NULL,
    capa_type VARCHAR(20) NOT NULL DEFAULT 'corrective' CHECK (capa_type IN ('corrective', 'preventive', 'mixte')),
    source_type VARCHAR(40) NOT NULL DEFAULT 'deviation', -- deviation | audit_finding | complaint | anpp_deficiency | manual
    source_id UUID,
    status VARCHAR(30) NOT NULL DEFAULT 'ouverte' CHECK (status IN ('ouverte', 'en_cours', 'voe_requise', 'voe_validee', 'cloturee')),
    description TEXT NOT NULL DEFAULT '',
    root_cause_summary TEXT NOT NULL DEFAULT '',
    target_due_date DATE,
    voe_plan TEXT NOT NULL DEFAULT '',
    voe_period_days INTEGER NOT NULL DEFAULT 90,
    voe_verified BOOLEAN NOT NULL DEFAULT FALSE,
    voe_result TEXT NOT NULL DEFAULT '',
    voe_evidence TEXT NOT NULL DEFAULT '',
    voe_verified_by UUID REFERENCES users(id) ON DELETE SET NULL,
    voe_verified_at TIMESTAMPTZ,
    owner_id UUID REFERENCES users(id) ON DELETE SET NULL,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    closed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    closed_at TIMESTAMPTZ,
    seal_hash VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, capa_code)
);

CREATE INDEX IF NOT EXISTS idx_eqms_capas_org_status ON eqms_capas(organization_id, status);

-- 3. Actions Élémentaires CAPA par Département
CREATE TABLE IF NOT EXISTS eqms_capa_actions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    capa_id UUID NOT NULL REFERENCES eqms_capas(id) ON DELETE CASCADE,
    action_title VARCHAR(255) NOT NULL,
    department VARCHAR(50) NOT NULL DEFAULT 'AQ', -- AQ | CQ | Production | Maintenance | Affaires_Reglementaires
    assignee_name VARCHAR(150) NOT NULL DEFAULT '',
    due_date DATE,
    status VARCHAR(20) NOT NULL DEFAULT 'a_faire' CHECK (status IN ('a_faire', 'en_cours', 'terminee')),
    evidence_note TEXT NOT NULL DEFAULT '',
    completed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_eqms_capa_actions_capa ON eqms_capa_actions(capa_id);

-- 4. Change Control Interne BPF & Passerelle Variations ANPP (LD-DEPP07/V01)
CREATE TABLE IF NOT EXISTS eqms_change_controls (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    cc_code VARCHAR(60) NOT NULL,
    title VARCHAR(255) NOT NULL,
    change_domain VARCHAR(50) NOT NULL DEFAULT 'procede', -- SOP | equipement | procede | methode_analytique | matiere_premiere | fournisseur | locaux_utilites
    priority VARCHAR(20) NOT NULL DEFAULT 'majeur' CHECK (priority IN ('mineur', 'majeur', 'critique')),
    status VARCHAR(30) NOT NULL DEFAULT 'brouillon' CHECK (status IN ('brouillon', 'evaluation_risque', 'revue_multipoles', 'approuve_interne', 'variation_en_cours', 'cloture', 'rejete')),
    description TEXT NOT NULL DEFAULT '',
    current_state TEXT NOT NULL DEFAULT '',
    proposed_state TEXT NOT NULL DEFAULT '',
    justification TEXT NOT NULL DEFAULT '',
    ich_q9_risk_score VARCHAR(20) NOT NULL DEFAULT 'modere' CHECK (ich_q9_risk_score IN ('faible', 'modere', 'eleve')),
    ich_q9_assessment TEXT NOT NULL DEFAULT '',
    reviews JSONB NOT NULL DEFAULT '{}'::jsonb, -- {"AQ":{...}, "CQ":{...}, "Production":{...}, "AR":{...}}
    regulatory_impact BOOLEAN NOT NULL DEFAULT FALSE,
    regulatory_pathway VARCHAR(30) NOT NULL DEFAULT 'aucun', -- aucun | variation_anpp | modif_dm
    target_medicine_id UUID REFERENCES medicines(id) ON DELETE SET NULL,
    target_dm_id UUID REFERENCES medical_devices(id) ON DELETE SET NULL,
    variation_rubrique_code VARCHAR(30) NOT NULL DEFAULT '',
    variation_classification VARCHAR(15) NOT NULL DEFAULT '', -- Mmin | Mmod | Mmaj
    linked_variation_id UUID,
    block_closure_until_anpp BOOLEAN NOT NULL DEFAULT FALSE,
    anpp_approved BOOLEAN NOT NULL DEFAULT FALSE,
    anpp_approval_ref VARCHAR(120) NOT NULL DEFAULT '',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    approved_by UUID REFERENCES users(id) ON DELETE SET NULL,
    approved_at TIMESTAMPTZ,
    closed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    closed_at TIMESTAMPTZ,
    seal_hash VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, cc_code)
);

CREATE INDEX IF NOT EXISTS idx_eqms_cc_org_status ON eqms_change_controls(organization_id, status);

-- 5. Audits Internes, Fournisseurs & Sous-Traitants (BPF / BPDG / ISO 13485)
CREATE TABLE IF NOT EXISTS eqms_audits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    audit_code VARCHAR(60) NOT NULL,
    title VARCHAR(255) NOT NULL,
    audit_type VARCHAR(40) NOT NULL DEFAULT 'interne_bpf', -- interne_bpf | interne_bpdg | fournisseur_api | faconnier | labo_controle | iso_13485
    manufacturing_site_id UUID REFERENCES manufacturing_sites(id) ON DELETE SET NULL,
    scope_description TEXT NOT NULL DEFAULT '',
    planned_date DATE,
    conducted_date DATE,
    lead_auditor VARCHAR(150) NOT NULL DEFAULT '',
    status VARCHAR(30) NOT NULL DEFAULT 'planifie' CHECK (status IN ('planifie', 'en_cours', 'rapport_emis', 'cloture')),
    overall_conclusion VARCHAR(40) NOT NULL DEFAULT 'en_attente', -- en_attente | conforme | conforme_avec_reserves | non_conforme
    ged_report_doc_id UUID REFERENCES ged_documents(id) ON DELETE SET NULL,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, audit_code)
);

CREATE INDEX IF NOT EXISTS idx_eqms_audits_org_status ON eqms_audits(organization_id, status);

-- 6. Constats d'Audit (Findings -> CAPA)
CREATE TABLE IF NOT EXISTS eqms_audit_findings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    audit_id UUID NOT NULL REFERENCES eqms_audits(id) ON DELETE CASCADE,
    finding_code VARCHAR(60) NOT NULL,
    severity VARCHAR(20) NOT NULL DEFAULT 'majeure' CHECK (severity IN ('critique', 'majeure', 'autre')),
    reference_clause VARCHAR(120) NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    status VARCHAR(25) NOT NULL DEFAULT 'ouvert' CHECK (status IN ('ouvert', 'capa_ouverte', 'cloture')),
    linked_capa_id UUID REFERENCES eqms_capas(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_eqms_audit_findings_audit ON eqms_audit_findings(audit_id);

-- 7. Réclamations Qualité BPF (Escalade Déviation / CAPA / Vigilance)
CREATE TABLE IF NOT EXISTS eqms_complaints (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    complaint_code VARCHAR(60) NOT NULL,
    source_channel VARCHAR(30) NOT NULL DEFAULT 'officine', -- officine | hopital_pch | distributeur | patient | anpp
    reporter_name VARCHAR(180) NOT NULL DEFAULT '',
    medicine_id UUID REFERENCES medicines(id) ON DELETE SET NULL,
    medical_device_id UUID REFERENCES medical_devices(id) ON DELETE SET NULL,
    batch_number VARCHAR(100) NOT NULL DEFAULT '',
    severity VARCHAR(20) NOT NULL DEFAULT 'majeure' CHECK (severity IN ('mineure', 'majeure', 'critique')),
    description TEXT NOT NULL DEFAULT '',
    status VARCHAR(25) NOT NULL DEFAULT 'recue' CHECK (status IN ('recue', 'triage', 'investigation', 'escaladee', 'cloturee')),
    escalation_type VARCHAR(30) NOT NULL DEFAULT 'aucune', -- aucune | deviation | capa | pharmacovigilance | materiovigilance
    escalation_ref_id UUID,
    investigation_summary TEXT NOT NULL DEFAULT '',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    closed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    closed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, complaint_code)
);

CREATE INDEX IF NOT EXISTS idx_eqms_complaints_org_status ON eqms_complaints(organization_id, status);

-- 8. Habilitations & Formations sur SOP (Training Management)
CREATE TABLE IF NOT EXISTS eqms_training_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    ged_document_id UUID REFERENCES ged_documents(id) ON DELETE SET NULL,
    document_code VARCHAR(80) NOT NULL DEFAULT '',
    document_title VARCHAR(255) NOT NULL,
    document_version VARCHAR(30) NOT NULL DEFAULT 'v1.0',
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    user_name VARCHAR(180) NOT NULL DEFAULT '',
    department VARCHAR(80) NOT NULL DEFAULT 'Assurance Qualité',
    status VARCHAR(20) NOT NULL DEFAULT 'a_lire' CHECK (status IN ('a_lire', 'lu_atteste', 'expire')),
    due_date DATE,
    completed_at TIMESTAMPTZ,
    quiz_score INTEGER NOT NULL DEFAULT 100,
    attestation_hash VARCHAR(128) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, ged_document_id, document_version, user_id)
);

CREATE INDEX IF NOT EXISTS idx_eqms_training_org_user ON eqms_training_records(organization_id, user_id, status);
