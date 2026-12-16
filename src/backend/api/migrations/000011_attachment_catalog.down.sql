DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM attachment_links WHERE entity_type IN ('property','building','unit','payment_transaction'))
 OR EXISTS (SELECT 1 FROM attachments WHERE operation_token IS NOT NULL) THEN
  RAISE EXCEPTION 'Export catalog attachments and finish storage operations before rollback';
 END IF;
END $$;
DROP TRIGGER payment_attachment_parent_removed ON payments;
DROP FUNCTION payment_attachment_parent_removed();
DROP TRIGGER payment_transaction_attachment_parent_removed ON payment_transactions;
-- Restore the preceding parent/legacy cleanup behavior before dropping columns.
CREATE OR REPLACE FUNCTION attachment_parent_removed() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE kind TEXT;
BEGIN
 kind:=CASE TG_TABLE_NAME WHEN 'tenants' THEN 'tenant' WHEN 'leases' THEN 'lease' WHEN 'properties' THEN 'property' WHEN 'buildings' THEN 'building' WHEN 'units' THEN 'unit' END;
 DELETE FROM attachment_links WHERE entity_type=kind AND entity_id=OLD.id AND organization_id=OLD.organization_id;
 RETURN OLD;
END $$;
CREATE OR REPLACE FUNCTION attachment_link_removed() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.legacy_route_id IS NOT NULL THEN
  IF OLD.entity_type='tenant' THEN DELETE FROM tenant_attachments WHERE id=OLD.legacy_route_id;
  ELSIF OLD.entity_type='lease' THEN DELETE FROM lease_attachments WHERE id=OLD.legacy_route_id; END IF;
 END IF;
 PERFORM 1 FROM attachments WHERE id=OLD.attachment_id FOR UPDATE;
 UPDATE attachments SET status='deleting',deleted_at=NOW() WHERE id=OLD.attachment_id
 AND NOT EXISTS (SELECT 1 FROM attachment_links WHERE attachment_id=OLD.attachment_id);
 RETURN OLD;
END $$;
DROP INDEX attachments_org_created;
ALTER TABLE attachments DROP COLUMN scanned_at,DROP COLUMN description,DROP COLUMN tags,DROP COLUMN attachment_type,DROP COLUMN operation_token,DROP COLUMN operation_expires_at;
ALTER TABLE attachment_cleanup DROP COLUMN lease_token;
