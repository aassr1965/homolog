-- Migration 077 : Engagements publics Feldman VSS (P-384) pour la Clé Fragmentée Vérifiable 2-sur-3
ALTER TABLE organizations
    ADD COLUMN IF NOT EXISTS vss_commitments JSONB;
