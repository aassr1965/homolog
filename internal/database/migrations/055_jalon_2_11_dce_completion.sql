-- Migration 055 : Clôture Jalon 2.11 — Checklist 1er lot vs Routine, Référentiel LCQ, Échantillonnage Fr-DCE02-F/V01 & Chaîne du Froid LNCPP (ES-REG-05)

ALTER TABLE organizations
    ADD COLUMN IF NOT EXISTS lcq_validation_number VARCHAR(120),
    ADD COLUMN IF NOT EXISTS lcq_validation_date DATE;

ALTER TABLE import_lot_releases
    ADD COLUMN IF NOT EXISTS is_first_marketed_lot BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS lcq_validation_number VARCHAR(120),
    ADD COLUMN IF NOT EXISTS lcq_validation_date DATE,
    ADD COLUMN IF NOT EXISTS galenic_route VARCHAR(40),
    ADD COLUMN IF NOT EXISTS lot_size INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS calculated_samples_summary TEXT,
    ADD COLUMN IF NOT EXISTS cold_chain_required BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS seal_number VARCHAR(120),
    ADD COLUMN IF NOT EXISTS datalogger_ref VARCHAR(120),
    ADD COLUMN IF NOT EXISTS temp_min_c DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS temp_max_c DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS temp_excursion BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS lncpp_receipt_ref VARCHAR(120),
    ADD COLUMN IF NOT EXISTS lncpp_received_at TIMESTAMPTZ;
