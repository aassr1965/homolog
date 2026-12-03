-- Migration 050 : Persistance du forfait, du cycle et des options demandées sur public_leads
ALTER TABLE public_leads ADD COLUMN IF NOT EXISTS requested_plan VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE public_leads ADD COLUMN IF NOT EXISTS requested_billing_cycle VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE public_leads ADD COLUMN IF NOT EXISTS requested_options JSONB NOT NULL DEFAULT '{}'::jsonb;
