-- Migration: Add key_version column to tenant_pii for encryption key rotation
-- This enables tracking which encryption key version was used for each PII row

-- Add key_version column with default 1 (initial key version)
ALTER TABLE tenant_pii
    ADD COLUMN key_version SMALLINT NOT NULL DEFAULT 1;

-- Create index for querying by key version (useful during rotation)
CREATE INDEX idx_tenant_pii_key_version ON tenant_pii(key_version);

-- Add comment
COMMENT ON COLUMN tenant_pii.key_version IS
    'Encryption key version used for phone_encrypted, email_encrypted, nid_encrypted. '
    'Version 1 = initial key. Incremented on each key rotation.';