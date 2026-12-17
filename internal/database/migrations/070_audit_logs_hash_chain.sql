-- ============================================================================
-- Migration 070 : Chaînage cryptographique SHA-256 séquentiel (prev_hash) sur audit_logs
-- Conformité 21 CFR Part 11 §11.10(e) & ALCOA+ (Complete, Consistent, Enduring)
-- ============================================================================

ALTER TABLE audit_logs
    ADD COLUMN IF NOT EXISTS prev_hash VARCHAR(64) NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_audit_logs_org_id_desc
    ON audit_logs (organization_id, id DESC);
