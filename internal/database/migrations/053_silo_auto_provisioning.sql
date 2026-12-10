-- Migration 053 : Stockage chiffré AES-256-GCM optionnel du jeton Silo pour automatisation 1-clic & sync sans ressaisie

ALTER TABLE organizations
    ADD COLUMN IF NOT EXISTS silo_control_token_enc TEXT;
