-- =============================================================================
-- Migration 075 : Inclusion optionnelle Sanad eQMS dans la Salle d'Inspection
-- Virtuelle ANPP & Pack d'Inspection 1-Clic ZIP (Jalon 2.14 + Jalon 3.7)
-- =============================================================================

ALTER TABLE inspection_room_sessions
    ADD COLUMN IF NOT EXISTS include_eqms BOOLEAN NOT NULL DEFAULT TRUE;
