-- Migration 049 : Ajout de la colonne status sur public_leads pour le suivi CRM Super-Admin
ALTER TABLE public_leads ADD COLUMN IF NOT EXISTS status VARCHAR(32) NOT NULL DEFAULT 'new';
CREATE INDEX IF NOT EXISTS idx_public_leads_status ON public_leads (status);
