-- Migration 071 : Jalon 2.5 — Espace Sécurisé Consultants Externes, Extranet Fournisseur API (ASMF 3.2.S Black-Box) & Accords Techniques Qualité (QTA)

-- 1. Extension de la table dossier_consultants (créée en migration 006) pour le cloisonnement étanche et la révocation traçable
ALTER TABLE dossier_consultants
    ADD COLUMN IF NOT EXISTS access_scope VARCHAR(30) NOT NULL DEFAULT 'consultant_cro',
    ADD COLUMN IF NOT EXISTS allowed_modules TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS revoked_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS revoked_by UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS created_by UUID REFERENCES users(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_dossier_consultants_active
    ON dossier_consultants(dossier_id, user_id)
    WHERE revoked_at IS NULL;

-- 2. Table des dépôts sécurisés Partie Fermée ASMF / DMF 3.2.S (Boîte Noire bidirectionnelle)
CREATE TABLE IF NOT EXISTS asmf_restricted_deposits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    dossier_id UUID NOT NULL REFERENCES dossiers(id) ON DELETE CASCADE,
    checklist_item_id UUID REFERENCES dossier_checklist_items(id) ON DELETE SET NULL,
    deposited_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    supplier_name VARCHAR(255) NOT NULL,
    substance_name VARCHAR(255) NOT NULL,
    asmf_reference VARCHAR(120) NOT NULL,
    section_code VARCHAR(32) NOT NULL DEFAULT '3.2.S',
    version_label VARCHAR(40) NOT NULL DEFAULT 'v1.0',
    original_filename VARCHAR(255) NOT NULL,
    mime_type VARCHAR(120) NOT NULL DEFAULT 'application/pdf',
    file_size_bytes BIGINT NOT NULL DEFAULT 0,
    file_sha256 VARCHAR(64) NOT NULL,
    storage_path TEXT NOT NULL,
    encryption_status VARCHAR(32) NOT NULL DEFAULT 'AES-256-GCM',
    seal_hash VARCHAR(64) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'depose_scelle',
    notes TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_asmf_deposits_org_dossier
    ON asmf_restricted_deposits(organization_id, dossier_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_asmf_deposits_depositor
    ON asmf_restricted_deposits(deposited_by, created_at DESC);

-- 3. Table des Accords Techniques Qualité (QTA - Quality Technical Agreements) avec suivi d'expiration J-90 / J-30
CREATE TABLE IF NOT EXISTS quality_technical_agreements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    qta_reference VARCHAR(100) NOT NULL,
    partner_name VARCHAR(255) NOT NULL,
    partner_type VARCHAR(40) NOT NULL DEFAULT 'api_supplier',
    partner_country VARCHAR(80) NOT NULL DEFAULT '',
    substance_or_scope VARCHAR(255) NOT NULL DEFAULT '',
    linked_dossier_id UUID REFERENCES dossiers(id) ON DELETE SET NULL,
    linked_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    signed_at DATE,
    expires_at DATE NOT NULL,
    status VARCHAR(30) NOT NULL DEFAULT 'actif',
    ged_document_id UUID REFERENCES ged_documents(id) ON DELETE SET NULL,
    owner_name VARCHAR(150) NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, qta_reference)
);

CREATE INDEX IF NOT EXISTS idx_qta_org_expires
    ON quality_technical_agreements(organization_id, expires_at ASC);
CREATE INDEX IF NOT EXISTS idx_qta_org_status
    ON quality_technical_agreements(organization_id, status);
