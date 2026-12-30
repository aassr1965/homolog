-- ============================================================================
-- Migration 082 : Durcissement Audit P1 (GXP-03 Immutabilité TRUNCATE audit_logs)
-- ============================================================================

-- 1. Bloquer également TRUNCATE sur audit_logs (un trigger FOR EACH ROW ne bloque pas TRUNCATE en PostgreSQL)
CREATE OR REPLACE FUNCTION prevent_audit_logs_truncate()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'Conformité 21 CFR Part 11 / ALCOA+ : TRUNCATE est strictement interdit sur la table immuable audit_logs';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_audit_logs_no_truncate ON audit_logs;
CREATE TRIGGER trg_audit_logs_no_truncate
    BEFORE TRUNCATE ON audit_logs
    FOR EACH STATEMENT
    EXECUTE FUNCTION prevent_audit_logs_truncate();
