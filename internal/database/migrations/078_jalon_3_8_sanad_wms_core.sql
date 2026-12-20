-- ============================================================================
-- Migration 078 : Jalon 3.8.1 — Option Commerciale « Sanad WMS/ERP Pharmaceutique GxP »
-- Socle SQL : Feature Flag stock_enabled, 69 wilayas, 10 tables WMS/ERP & RBAC
-- ============================================================================

-- 1. Feature Flag Commercial (désactivé par défaut)
ALTER TABLE subscriptions
    ADD COLUMN IF NOT EXISTS stock_enabled BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE organizations
    ADD COLUMN IF NOT EXISTS stock_override BOOLEAN;

-- 2. Référentiel officiel des 69 Wilayas d'Algérie (expéditions, traçabilité & Mock Recall)
CREATE TABLE IF NOT EXISTS dz_wilayas (
    code VARCHAR(2) PRIMARY KEY,
    name_fr VARCHAR(120) NOT NULL,
    name_ar VARCHAR(120) NOT NULL
);

INSERT INTO dz_wilayas (code, name_fr, name_ar) VALUES
    ('01', 'Adrar', 'أدرار'),
    ('02', 'Chlef', 'الشلف'),
    ('03', 'Laghouat', 'الأغواط'),
    ('04', 'Oum El Bouaghi', 'أم البواقي'),
    ('05', 'Batna', 'باتنة'),
    ('06', 'Béjaïa', 'بجاية'),
    ('07', 'Biskra', 'بسكرة'),
    ('08', 'Béchar', 'بشار'),
    ('09', 'Blida', 'البليدة'),
    ('10', 'Bouira', 'البويرة'),
    ('11', 'Tamanrasset', 'تمنراست'),
    ('12', 'Tébessa', 'تبسة'),
    ('13', 'Tlemcen', 'تلمسان'),
    ('14', 'Tiaret', 'تيارت'),
    ('15', 'Tizi Ouzou', 'تيزي وزو'),
    ('16', 'Alger', 'الجزائر'),
    ('17', 'Djelfa', 'الجلفة'),
    ('18', 'Jijel', 'جيجل'),
    ('19', 'Sétif', 'سطيف'),
    ('20', 'Saïda', 'سعيدة'),
    ('21', 'Skikda', 'سكيكدة'),
    ('22', 'Sidi Bel Abbès', 'سيدي بلعباس'),
    ('23', 'Annaba', 'عنابة'),
    ('24', 'Guelma', 'قالمة'),
    ('25', 'Constantine', 'قسنطينة'),
    ('26', 'Médéa', 'المدية'),
    ('27', 'Mostaganem', 'مستغانم'),
    ('28', 'M''Sila', 'المسيلة'),
    ('29', 'Mascara', 'معسكر'),
    ('30', 'Ouargla', 'ورقلة'),
    ('31', 'Oran', 'وهران'),
    ('32', 'El Bayadh', 'البيض'),
    ('33', 'Illizi', 'إليزي'),
    ('34', 'Bordj Bou Arréridj', 'برج بوعريريج'),
    ('35', 'Boumerdès', 'بومرداس'),
    ('36', 'El Tarf', 'الطارف'),
    ('37', 'Tindouf', 'تندوف'),
    ('38', 'Tissemsilt', 'تيسمسيلت'),
    ('39', 'El Oued', 'الوادي'),
    ('40', 'Khenchela', 'خنشلة'),
    ('41', 'Souk Ahras', 'سوق أهراس'),
    ('42', 'Tipaza', 'تيبازة'),
    ('43', 'Mila', 'ميلة'),
    ('44', 'Aïn Defla', 'عين الدفلى'),
    ('45', 'Naâma', 'النعامة'),
    ('46', 'Aïn Témouchent', 'عين تموشنت'),
    ('47', 'Ghardaïa', 'غرداية'),
    ('48', 'Relizane', 'غليزان'),
    ('49', 'Timimoun', 'تيميمون'),
    ('50', 'Bordj Badji Mokhtar', 'برج باجي مختار'),
    ('51', 'Ouled Djellal', 'أولاد جلال'),
    ('52', 'Béni Abbès', 'بني عباس'),
    ('53', 'In Salah', 'عين صالح'),
    ('54', 'In Guezzam', 'عين قزام'),
    ('55', 'Touggourt', 'تقرت'),
    ('56', 'Djanet', 'جانت'),
    ('57', 'El M''Ghair', 'المغير'),
    ('58', 'El Meniaa', 'المنيعة'),
    ('59', 'Aflou', 'أفلو'),
    ('60', 'Barika', 'بريكة'),
    ('61', 'Ksar Chellala', 'قصر الشلالة'),
    ('62', 'Messaad', 'مسعد'),
    ('63', 'Aïn Oussera', 'عين وسارة'),
    ('64', 'Boussaâda', 'بوسعادة'),
    ('65', 'El Abiodh Sidi Cheikh', 'الأبيض سيدي الشيخ'),
    ('66', 'El Kantara', 'القنطرة'),
    ('67', 'Bir El Ater', 'بئر العاتر'),
    ('68', 'Ksar El Boukhari', 'قصر البخاري'),
    ('69', 'El Aricha', 'العريشة')
ON CONFLICT (code) DO NOTHING;

-- 3. Rôles dédiés & Permissions unitaires WMS/ERP
INSERT INTO roles (id, name_fr, name_ar, description, is_system) VALUES
    ('magasinier_gmp', 'Magasinier Pharmaceutique BPF', 'أمين مخزن صيدلاني BPF', 'Réception, rangement, préparation FEFO et expéditions sous contrôle BPF.', TRUE),
    ('analyste_cq', 'Analyste Contrôle Qualité (CQ)', 'محلل مراقبة الجودة', 'Prélèvements échantillothèque √n+1, saisie analytique et préparation des CoA (sans libération finale PDT).', TRUE)
ON CONFLICT (id) DO NOTHING;

INSERT INTO permissions (id, name_fr, description, category) VALUES
    ('STOCK_VIEW', 'Consulter les Stocks & eBMR', 'Accès lecture aux entrepôts, articles, lots, mouvements et relevés T°C', 'STOCK'),
    ('STOCK_OPERATE', 'Opérer les Mouvements de Stock', 'Réceptions en quarantaine, rangement put-away, transferts, expéditions FEFO et retours', 'STOCK'),
    ('STOCK_CQ', 'Effectuer les Contrôles Qualité Stock', 'Échantillonnage √n+1, saisie résultats analytiques et préparation CoA', 'STOCK'),
    ('STOCK_DISPENSE', 'Exécuter la Pesée & Fabrication eBMR', 'Pesée MP/AC, consommation BOM, vide de ligne et enregistrement de fabrication', 'STOCK'),
    ('STOCK_RELEASE_PDT', 'Libérer Lots, Lever Excursions & Viser Psychotropes', 'Visa légal 21 CFR Part 11 PDT : libération CQ, levée BLOQUÉ_EXCURSION et psychotropes Décret 19-379', 'STOCK')
ON CONFLICT (id) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id) VALUES
    -- Super-Admin & Admin Système : gouvernance complète
    ('super_admin_editeur', 'STOCK_VIEW'), ('super_admin_editeur', 'STOCK_OPERATE'), ('super_admin_editeur', 'STOCK_CQ'), ('super_admin_editeur', 'STOCK_DISPENSE'), ('super_admin_editeur', 'STOCK_RELEASE_PDT'),
    ('admin_systeme_local', 'STOCK_VIEW'), ('admin_systeme_local', 'STOCK_OPERATE'), ('admin_systeme_local', 'STOCK_CQ'), ('admin_systeme_local', 'STOCK_DISPENSE'),
    -- PDT : consultation + visa légal suprême (SoD respectée)
    ('directeur_technique', 'STOCK_VIEW'), ('directeur_technique', 'STOCK_CQ'), ('directeur_technique', 'STOCK_RELEASE_PDT'),
    -- Pharmacien Assistant : consultation + CQ (libération uniquement sous intérim actif)
    ('pharmacien_assistant', 'STOCK_VIEW'), ('pharmacien_assistant', 'STOCK_CQ'),
    -- Assurance Qualité BPF : consultation + CQ
    ('contributeur_qualite_bpf', 'STOCK_VIEW'), ('contributeur_qualite_bpf', 'STOCK_CQ'),
    -- Production / R&D : consultation + pesée/eBMR
    ('contributeur_rd_production', 'STOCK_VIEW'), ('contributeur_rd_production', 'STOCK_DISPENSE'),
    -- Magasinier BPF : consultation + opérations entrepôt
    ('magasinier_gmp', 'STOCK_VIEW'), ('magasinier_gmp', 'STOCK_OPERATE'),
    -- Analyste CQ : consultation + prélèvements/analyses CQ
    ('analyste_cq', 'STOCK_VIEW'), ('analyste_cq', 'STOCK_CQ')
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- 4. Tables cœur WMS/ERP Pharmaceutique GxP (10 tables multi-tenant)

CREATE TABLE IF NOT EXISTS stock_warehouses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    code VARCHAR(40) NOT NULL,
    name_fr VARCHAR(180) NOT NULL,
    name_ar VARCHAR(180) DEFAULT '',
    wilaya_code VARCHAR(2) REFERENCES dz_wilayas(code),
    address TEXT DEFAULT '',
    warehouse_type VARCHAR(40) NOT NULL DEFAULT 'principal', -- principal, usine, distribution, froid
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, code)
);
CREATE INDEX IF NOT EXISTS idx_stock_warehouses_org ON stock_warehouses(organization_id);

CREATE TABLE IF NOT EXISTS stock_locations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    warehouse_id UUID NOT NULL REFERENCES stock_warehouses(id) ON DELETE CASCADE,
    code VARCHAR(60) NOT NULL,
    name_fr VARCHAR(180) NOT NULL,
    name_ar VARCHAR(180) DEFAULT '',
    zone_type VARCHAR(40) NOT NULL, -- ambient_15_25, cold_2_8, quarantine, rejected, qc_sample, psychotropic_vault
    min_temp_c NUMERIC(6,2),
    max_temp_c NUMERIC(6,2),
    is_restricted BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, warehouse_id, code)
);
CREATE INDEX IF NOT EXISTS idx_stock_locations_org_wh ON stock_locations(organization_id, warehouse_id);

CREATE TABLE IF NOT EXISTS stock_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    item_code VARCHAR(60) NOT NULL,
    name_fr VARCHAR(255) NOT NULL,
    name_ar VARCHAR(255) DEFAULT '',
    category VARCHAR(30) NOT NULL, -- MP_API, MP_EXCIPIENT, AC_PRIMAIRE, AC_SECONDAIRE, SF_VRAC, PF, DM, CQ_REACTIF
    medicine_id UUID REFERENCES medicines(id) ON DELETE SET NULL,
    medical_device_id UUID REFERENCES medical_devices(id) ON DELETE SET NULL,
    gtin VARCHAR(32) DEFAULT '',
    unit_of_measure VARCHAR(20) NOT NULL DEFAULT 'unite', -- boite, unite, kg, g, mg, L, mL
    cump_dzd NUMERIC(18,2) NOT NULL DEFAULT 0,
    min_temp_c NUMERIC(6,2) DEFAULT 15.00,
    max_temp_c NUMERIC(6,2) DEFAULT 25.00,
    is_psychotropic BOOLEAN NOT NULL DEFAULT FALSE,
    requires_sscc BOOLEAN NOT NULL DEFAULT FALSE,
    requires_serialization BOOLEAN NOT NULL DEFAULT FALSE,
    shelf_life_days INT DEFAULT 0,
    min_client_shelf_life_days INT DEFAULT 180,
    retest_period_days INT DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, item_code)
);
CREATE INDEX IF NOT EXISTS idx_stock_items_org_cat ON stock_items(organization_id, category);
CREATE INDEX IF NOT EXISTS idx_stock_items_gtin ON stock_items(organization_id, gtin) WHERE gtin <> '';

CREATE TABLE IF NOT EXISTS stock_lots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    item_id UUID NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
    location_id UUID REFERENCES stock_locations(id) ON DELETE SET NULL,
    lot_number VARCHAR(80) NOT NULL,
    supplier_lot_number VARCHAR(80) DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'QUARANTAINE', -- QUARANTAINE, LIBERE, BLOQUE_EXCURSION, BLOQUE_RAPPEL, QUARANTAINE_RETOUR, REJETE, EXPIRE
    quantity_on_hand NUMERIC(18,4) NOT NULL DEFAULT 0,
    quantity_reserved NUMERIC(18,4) NOT NULL DEFAULT 0,
    unit_cost_dzd NUMERIC(18,2) NOT NULL DEFAULT 0,
    currency VARCHAR(8) NOT NULL DEFAULT 'DZD',
    manufacture_date DATE,
    expiry_date DATE,
    retest_date DATE,
    potency_pct NUMERIC(7,4) DEFAULT 100.0000,
    moisture_pct NUMERIC(7,4) DEFAULT 0.0000,
    lot_release_id UUID, -- Lien optionnel vers lot_releases (DCE)
    released_by UUID REFERENCES users(id),
    released_at TIMESTAMPTZ,
    block_reason TEXT DEFAULT '',
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, item_id, lot_number)
);
CREATE INDEX IF NOT EXISTS idx_stock_lots_org_status ON stock_lots(organization_id, status);
CREATE INDEX IF NOT EXISTS idx_stock_lots_fefo ON stock_lots(organization_id, item_id, status, expiry_date ASC);

CREATE TABLE IF NOT EXISTS stock_containers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    lot_id UUID NOT NULL REFERENCES stock_lots(id) ON DELETE CASCADE,
    location_id UUID REFERENCES stock_locations(id) ON DELETE SET NULL,
    sscc VARCHAR(64) NOT NULL,
    container_type VARCHAR(30) NOT NULL DEFAULT 'colis', -- fut, carton, colis, palette, flacon
    gross_weight_kg NUMERIC(14,4) DEFAULT 0,
    tare_weight_kg NUMERIC(14,4) DEFAULT 0,
    net_quantity NUMERIC(18,4) NOT NULL DEFAULT 0,
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIF', -- ACTIF, PRELEVE_CQ, EPUISE, REJETE
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, sscc)
);
CREATE INDEX IF NOT EXISTS idx_stock_containers_lot ON stock_containers(organization_id, lot_id);

CREATE TABLE IF NOT EXISTS stock_serial_units (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    lot_id UUID NOT NULL REFERENCES stock_lots(id) ON DELETE CASCADE,
    container_id UUID REFERENCES stock_containers(id) ON DELETE SET NULL,
    gtin VARCHAR(32) NOT NULL,
    serial_number VARCHAR(64) NOT NULL, -- GS1 AI (21)
    status VARCHAR(30) NOT NULL DEFAULT 'EN_STOCK', -- EN_STOCK, EXPEDIE, RETOURNE, DETRUIT, RAPPELE
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (organization_id, gtin, serial_number)
);
CREATE INDEX IF NOT EXISTS idx_stock_serial_lot ON stock_serial_units(organization_id, lot_id);

CREATE TABLE IF NOT EXISTS lot_genealogy (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    parent_lot_id UUID NOT NULL REFERENCES stock_lots(id) ON DELETE RESTRICT,
    child_lot_id UUID NOT NULL REFERENCES stock_lots(id) ON DELETE RESTRICT,
    quantity_consumed NUMERIC(18,4) NOT NULL,
    unit_of_measure VARCHAR(20) NOT NULL DEFAULT 'kg',
    production_order_ref VARCHAR(80) DEFAULT '',
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_lot_genealogy_parent ON lot_genealogy(organization_id, parent_lot_id);
CREATE INDEX IF NOT EXISTS idx_lot_genealogy_child ON lot_genealogy(organization_id, child_lot_id);

CREATE TABLE IF NOT EXISTS stock_movements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    lot_id UUID NOT NULL REFERENCES stock_lots(id) ON DELETE RESTRICT,
    item_id UUID NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
    movement_type VARCHAR(40) NOT NULL, -- RECEPTION, PUTAWAY, EXPEDITION, RETOUR, PRELEVEMENT_CQ, CONSOMMATION_EBMR, PRODUCTION_PF, DESTRUCTION, AJUSTEMENT
    status VARCHAR(40) NOT NULL DEFAULT 'VALIDE', -- VALIDE, EN_ATTENTE_VISA_PSYCHOTROPE, REJETE
    from_location_id UUID REFERENCES stock_locations(id),
    to_location_id UUID REFERENCES stock_locations(id),
    qty_delta NUMERIC(18,4) NOT NULL,
    unit_cost_dzd NUMERIC(18,2) NOT NULL DEFAULT 0,
    wilaya_code VARCHAR(2) REFERENCES dz_wilayas(code),
    reference_doc VARCHAR(120) DEFAULT '',
    reason TEXT DEFAULT '',
    performed_by UUID REFERENCES users(id),
    approved_by UUID REFERENCES users(id),
    approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_stock_movements_org_created ON stock_movements(organization_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_stock_movements_lot ON stock_movements(organization_id, lot_id);

CREATE TABLE IF NOT EXISTS stock_temperature_logs (
    id BIGSERIAL PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    location_id UUID NOT NULL REFERENCES stock_locations(id) ON DELETE CASCADE,
    sensor_id VARCHAR(80) DEFAULT 'MANUEL',
    temperature_c NUMERIC(6,2) NOT NULL,
    humidity_pct NUMERIC(5,2),
    source VARCHAR(20) NOT NULL DEFAULT 'manual', -- manual, csv, json, webhook
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    recorded_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_stock_temp_logs_loc ON stock_temperature_logs(organization_id, location_id, recorded_at DESC);

CREATE TABLE IF NOT EXISTS stock_temp_excursions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    location_id UUID NOT NULL REFERENCES stock_locations(id) ON DELETE CASCADE,
    min_observed_c NUMERIC(6,2),
    max_observed_c NUMERIC(6,2),
    allowed_min_c NUMERIC(6,2),
    allowed_max_c NUMERIC(6,2),
    affected_lots_count INT NOT NULL DEFAULT 0,
    eqms_deviation_id UUID, -- Lien automatique vers eqms_deviations si eqms_enabled
    status VARCHAR(30) NOT NULL DEFAULT 'OUVERTE', -- OUVERTE, RESOLUE_PDT
    resolution_notes TEXT DEFAULT '',
    resolved_by UUID REFERENCES users(id),
    resolved_at TIMESTAMPTZ,
    detected_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_stock_temp_excursions_org ON stock_temp_excursions(organization_id, status);
