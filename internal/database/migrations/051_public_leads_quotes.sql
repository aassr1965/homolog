-- Migration 051 : Gestion des Devis / Proforma DZD sur public_leads avant activation Super-Admin
ALTER TABLE public_leads ADD COLUMN IF NOT EXISTS quote_number VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE public_leads ADD COLUMN IF NOT EXISTS quote_amount_dzd BIGINT NOT NULL DEFAULT 0;
ALTER TABLE public_leads ADD COLUMN IF NOT EXISTS quote_valid_days INTEGER NOT NULL DEFAULT 30;
ALTER TABLE public_leads ADD COLUMN IF NOT EXISTS quote_notes TEXT NOT NULL DEFAULT '';
ALTER TABLE public_leads ADD COLUMN IF NOT EXISTS quote_sent_at TIMESTAMPTZ;
ALTER TABLE public_leads ADD COLUMN IF NOT EXISTS quote_accepted_at TIMESTAMPTZ;
