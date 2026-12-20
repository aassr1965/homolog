-- ============================================================================
-- Migration 079 : Jalon 3.8.3 — Contrôle Qualité (√n+1, CoA) & Atelier eBMR
-- ============================================================================

-- 1. Prélèvements & Analyses Contrôle Qualité (Échantillothèque CQ + CoA)
CREATE TABLE IF NOT EXISTS stock_qc_samples (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    lot_id UUID NOT NULL REFERENCES stock_lots(id) ON DELETE CASCADE,
    item_id UUID NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
    sample_code VARCHAR(60) NOT NULL,
    total_containers INT NOT NULL DEFAULT 1,
    containers_to_sample INT NOT NULL DEFAULT 1, -- Plan dynamique ceil(sqrt(n)) + 1
    sample_qty NUMERIC(18,4) NOT NULL DEFAULT 0,
    unit_of_measure VARCHAR(20) NOT NULL DEFAULT 'unite',
    status VARCHAR(30) NOT NULL DEFAULT 'PRELEVE', -- PRELEVE, ANALYSE_CQ, LIBERE_PDT, REJETE_PDT
    analytical_results JSONB NOT NULL DEFAULT '[]'::jsonb,
    cq_conclusion VARCHAR(30) DEFAULT '', -- CONFORME, NON_CONFORME
    cq_notes TEXT DEFAULT '',
    coa_number VARCHAR(60) DEFAULT '',
    coa_sha256 VARCHAR(64) DEFAULT '',
    sampled_by UUID REFERENCES users(id),
    sampled_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    analyzed_by UUID REFERENCES users(id),
    analyzed_at TIMESTAMPTZ,
    released_by UUID REFERENCES users(id),
    released_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, sample_code)
);
CREATE INDEX IF NOT EXISTS idx_stock_qc_samples_lot ON stock_qc_samples(organization_id, lot_id);

-- 2. Nomenclatures (BOM) versionnées
CREATE TABLE IF NOT EXISTS stock_bom_headers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    bom_code VARCHAR(60) NOT NULL,
    target_item_id UUID NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
    version VARCHAR(20) NOT NULL DEFAULT '1.0',
    batch_size NUMERIC(18,4) NOT NULL,
    unit_of_measure VARCHAR(20) NOT NULL DEFAULT 'boite',
    status VARCHAR(30) NOT NULL DEFAULT 'APPROUVEE', -- BROUILLON, APPROUVEE, OBSOLETE
    created_by UUID REFERENCES users(id),
    approved_by UUID REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, bom_code, version)
);
CREATE INDEX IF NOT EXISTS idx_stock_bom_org_item ON stock_bom_headers(organization_id, target_item_id);

CREATE TABLE IF NOT EXISTS stock_bom_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    bom_id UUID NOT NULL REFERENCES stock_bom_headers(id) ON DELETE CASCADE,
    component_item_id UUID NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
    theoretical_qty NUMERIC(18,4) NOT NULL,
    unit_of_measure VARCHAR(20) NOT NULL DEFAULT 'kg',
    tolerance_pct NUMERIC(6,2) NOT NULL DEFAULT 2.00, -- Tolérance de pesée +/- %
    apply_potency_correction BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_stock_bom_lines_bom ON stock_bom_lines(bom_id);

-- 3. Ordres de Fabrication (eBMR)
CREATE TABLE IF NOT EXISTS stock_production_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    order_code VARCHAR(60) NOT NULL,
    bom_id UUID NOT NULL REFERENCES stock_bom_headers(id) ON DELETE RESTRICT,
    target_item_id UUID NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
    target_lot_number VARCHAR(80) NOT NULL,
    produced_lot_id UUID REFERENCES stock_lots(id) ON DELETE SET NULL,
    planned_qty NUMERIC(18,4) NOT NULL,
    actual_yield_qty NUMERIC(18,4) NOT NULL DEFAULT 0,
    yield_pct NUMERIC(7,2) NOT NULL DEFAULT 0,
    total_cost_dzd NUMERIC(18,2) NOT NULL DEFAULT 0,
    status VARCHAR(30) NOT NULL DEFAULT 'PLANIFIE', -- PLANIFIE, VIDE_LIGNE_OK, EN_PESEE, CLOTURE
    created_by UUID REFERENCES users(id),
    completed_by UUID REFERENCES users(id),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, order_code)
);
CREATE INDEX IF NOT EXISTS idx_stock_prod_orders_org ON stock_production_orders(organization_id, status);

-- 4. Checklist signée de Vide de Ligne (Line Clearance)
CREATE TABLE IF NOT EXISTS stock_line_clearances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    production_order_id UUID NOT NULL REFERENCES stock_production_orders(id) ON DELETE CASCADE,
    line_name VARCHAR(120) NOT NULL,
    checklist_items JSONB NOT NULL DEFAULT '[]'::jsonb,
    all_passed BOOLEAN NOT NULL DEFAULT FALSE,
    verified_by UUID REFERENCES users(id),
    signed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sha256_seal VARCHAR(64) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_stock_line_clearance_po ON stock_line_clearances(production_order_id);

-- 5. Relevés Centrale de Pesée Logicielle (eBMR)
CREATE TABLE IF NOT EXISTS stock_weighing_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    production_order_id UUID NOT NULL REFERENCES stock_production_orders(id) ON DELETE CASCADE,
    bom_line_id UUID NOT NULL REFERENCES stock_bom_lines(id) ON DELETE RESTRICT,
    source_lot_id UUID NOT NULL REFERENCES stock_lots(id) ON DELETE RESTRICT,
    container_sscc VARCHAR(64) DEFAULT '',
    theoretical_qty NUMERIC(18,4) NOT NULL,
    corrected_target_qty NUMERIC(18,4) NOT NULL,
    gross_weight NUMERIC(18,4) NOT NULL DEFAULT 0,
    tare_weight NUMERIC(18,4) NOT NULL DEFAULT 0,
    net_weight NUMERIC(18,4) NOT NULL,
    within_tolerance BOOLEAN NOT NULL DEFAULT TRUE,
    unit_cost_dzd NUMERIC(18,2) NOT NULL DEFAULT 0,
    weighed_by UUID REFERENCES users(id),
    weighed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_stock_weighing_po ON stock_weighing_records(production_order_id);
