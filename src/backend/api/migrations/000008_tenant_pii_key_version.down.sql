-- Migration rollback: Remove key_version column from tenant_pii

DROP INDEX IF EXISTS idx_tenant_pii_key_version;
ALTER TABLE tenant_pii DROP COLUMN IF EXISTS key_version;