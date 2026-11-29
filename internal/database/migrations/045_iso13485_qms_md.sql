-- Migration 045 : Extension SMQ Dispositifs Médicaux ISO 13485:2016 (Jalon 2.6bis)
-- Clauses 4.2.3 (MDF), 7.3.8 (DHF), 8.2.2 (Réclamations), 8.2.3 (Matériovigilance), 8.3 & 8.5 (NC & CAPA avec VOE)

-- 1. Dossier du Dispositif Médical (Medical Device File - MDF / DMR / DHF)
CREATE TABLE IF NOT EXISTS dm_medical_device_files (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    medical_device_id UUID NOT NULL REFERENCES medical_devices(id) ON DELETE CASCADE,
    mdf_code VARCHAR(64) NOT NULL,
    version VARCHAR(20) NOT NULL DEFAULT 'v1.0',
    status VARCHAR(32) NOT NULL DEFAULT 'brouillon', -- brouillon, en_revue, en_vigueur, revise
    intended_use TEXT NOT NULL DEFAULT '',
    technical_specs_summary TEXT NOT NULL DEFAULT '',
    manufacturing_sterilization_specs TEXT NOT NULL DEFAULT '', -- Ex: ISO 11135 ETO / ISO 11137 Gamma / ISO 11607
    storage_distribution_specs TEXT NOT NULL DEFAULT '',
    qc_release_criteria TEXT NOT NULL DEFAULT '',
    dhf_reference VARCHAR(120) NOT NULL DEFAULT '', -- Référence Design History File (Clause 7.3.8)
    iso_14971_risk_file_ref VARCHAR(120) NOT NULL DEFAULT '',
    ged_document_id UUID REFERENCES ged_documents(id) ON DELETE SET NULL,
    pdt_signed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    pdt_signed_at TIMESTAMPTZ,
    seal_hash VARCHAR(64) NOT NULL DEFAULT '',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(organization_id, mdf_code)
);

CREATE INDEX IF NOT EXISTS idx_dm_mdf_org_device ON dm_medical_device_files(organization_id, medical_device_id);

-- 2. Registre Matériovigilance & Signalements d'Urgence ANPP / CNPM (Clause 8.2.3 & Décret 20-324)
CREATE TABLE IF NOT EXISTS dm_materiovigilance_incidents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    medical_device_id UUID NOT NULL REFERENCES medical_devices(id) ON DELETE CASCADE,
    incident_code VARCHAR(64) NOT NULL,
    lot_number VARCHAR(100) NOT NULL DEFAULT '',
    udi_code VARCHAR(120) NOT NULL DEFAULT '',
    reporter_name VARCHAR(200) NOT NULL DEFAULT '',
    reporter_facility VARCHAR(255) NOT NULL DEFAULT '',
    incident_date TIMESTAMPTZ NOT NULL,
    detected_date TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    severity VARCHAR(48) NOT NULL DEFAULT 'autre_incident_30j', -- menace_grave_48h, deces_deterioration_10j, autre_incident_30j
    legal_deadline_at TIMESTAMPTZ NOT NULL,
    description TEXT NOT NULL,
    patient_outcome TEXT NOT NULL DEFAULT '',
    fsca_required BOOLEAN NOT NULL DEFAULT FALSE,
    fsca_reference VARCHAR(100) NOT NULL DEFAULT '',
    fsn_summary TEXT NOT NULL DEFAULT '',
    status VARCHAR(40) NOT NULL DEFAULT 'ouvert', -- ouvert, en_investigation, notifie_anpp_cnpm, fsca_en_cours, cloture
    notified_at TIMESTAMPTZ,
    anpp_cnpm_ref VARCHAR(120) NOT NULL DEFAULT '',
    pdt_signed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    pdt_signed_at TIMESTAMPTZ,
    seal_hash VARCHAR(64) NOT NULL DEFAULT '',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(organization_id, incident_code)
);

CREATE INDEX IF NOT EXISTS idx_dm_mv_org_deadline ON dm_materiovigilance_incidents(organization_id, legal_deadline_at);
CREATE INDEX IF NOT EXISTS idx_dm_mv_device ON dm_materiovigilance_incidents(medical_device_id);

-- 3. Traitement des Réclamations Spécifiques DM (Complaint Handling - Clause 8.2.2)
CREATE TABLE IF NOT EXISTS dm_complaints (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    medical_device_id UUID NOT NULL REFERENCES medical_devices(id) ON DELETE CASCADE,
    complaint_code VARCHAR(64) NOT NULL,
    lot_number VARCHAR(100) NOT NULL DEFAULT '',
    udi_code VARCHAR(120) NOT NULL DEFAULT '',
    complainant_type VARCHAR(48) NOT NULL DEFAULT 'hopital_pch', -- hopital_pch, officine, grossiste, praticien, patient
    complainant_name VARCHAR(255) NOT NULL,
    received_date TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    description TEXT NOT NULL,
    requires_materiovigilance BOOLEAN NOT NULL DEFAULT FALSE,
    linked_incident_id UUID REFERENCES dm_materiovigilance_incidents(id) ON DELETE SET NULL,
    root_cause_analysis TEXT NOT NULL DEFAULT '',
    investigation_conclusion TEXT NOT NULL DEFAULT '',
    status VARCHAR(40) NOT NULL DEFAULT 'recue', -- recue, en_evaluation, bascule_materiovigilance, investigation_nc, cloturee
    reviewed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at TIMESTAMPTZ,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(organization_id, complaint_code)
);

CREATE INDEX IF NOT EXISTS idx_dm_complaints_org ON dm_complaints(organization_id, status);

-- 4. Maîtrise des Non-Conformités & CAPA DM avec Vérification d'Efficacité VOE (Clauses 8.3 & 8.5)
CREATE TABLE IF NOT EXISTS dm_nc_capas (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    medical_device_id UUID NOT NULL REFERENCES medical_devices(id) ON DELETE CASCADE,
    capa_code VARCHAR(64) NOT NULL,
    source_type VARCHAR(48) NOT NULL DEFAULT 'non_conformite_prod', -- non_conformite_prod, reclamation, materiovigilance, audit_iso13485
    source_reference VARCHAR(100) NOT NULL DEFAULT '',
    lot_number VARCHAR(100) NOT NULL DEFAULT '',
    nc_description TEXT NOT NULL,
    quarantine_decision VARCHAR(48) NOT NULL DEFAULT 'quarantaine', -- quarantaine, rebut, reprise_validee, derogation_dt
    root_cause_method VARCHAR(48) NOT NULL DEFAULT '5_pourquoi', -- 5_pourquoi, ishikawa, fmea
    root_cause_summary TEXT NOT NULL DEFAULT '',
    action_plan TEXT NOT NULL DEFAULT '',
    responsible_name VARCHAR(200) NOT NULL DEFAULT '',
    target_date DATE,
    voe_required BOOLEAN NOT NULL DEFAULT TRUE,
    voe_observation_period VARCHAR(120) NOT NULL DEFAULT '3 mois / 3 lots consécutifs',
    voe_result VARCHAR(40) NOT NULL DEFAULT 'en_attente', -- en_attente, efficace, non_efficace_reouverture
    voe_notes TEXT NOT NULL DEFAULT '',
    voe_verified_by UUID REFERENCES users(id) ON DELETE SET NULL,
    voe_verified_at TIMESTAMPTZ,
    status VARCHAR(40) NOT NULL DEFAULT 'ouvert', -- ouvert, analyse_causes, actions_en_cours, attente_voe, cloture_validee
    pdt_signed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    pdt_signed_at TIMESTAMPTZ,
    seal_hash VARCHAR(64) NOT NULL DEFAULT '',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(organization_id, capa_code)
);

CREATE INDEX IF NOT EXISTS idx_dm_nc_capas_org ON dm_nc_capas(organization_id, status);
