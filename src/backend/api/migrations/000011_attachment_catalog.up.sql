ALTER TABLE attachments
 ADD COLUMN scanned_at TIMESTAMPTZ,
 ADD COLUMN description TEXT NOT NULL DEFAULT '',
 ADD COLUMN tags TEXT NOT NULL DEFAULT '',
 ADD COLUMN attachment_type TEXT NOT NULL DEFAULT 'DOCUMENT'
   CHECK (attachment_type IN ('CONTRACT','RECEIPT','INVOICE','PHOTO','DOCUMENT','OTHER')),
 ADD COLUMN operation_token TEXT,
 ADD COLUMN operation_expires_at TIMESTAMPTZ;
ALTER TABLE attachment_cleanup ADD COLUMN lease_token TEXT;
CREATE INDEX attachments_org_created ON attachments (organization_id, created_at DESC, id DESC) WHERE status='ready';

-- Preserve existing payment download identifiers while moving their bytes to
-- the shared legacy read path. Object migration uses the same verified command.
DO $$
DECLARE item RECORD; file_id BIGINT;
BEGIN
 FOR item IN SELECT a.*, p.organization_id FROM payment_transaction_attachments a
 JOIN payment_transactions t ON t.id=a.payment_transaction_id JOIN payments p ON p.id=t.payment_id
 LOOP
  INSERT INTO attachments (organization_id,original_filename,content_type,file_size,legacy_blob,status,uploaded_by,created_at,attachment_type)
  VALUES (item.organization_id,item.file_name,item.content_type,item.file_size,item.file_data,'ready',item.uploaded_by,item.created_at,'RECEIPT') RETURNING id INTO file_id;
  INSERT INTO attachment_links (attachment_id,organization_id,entity_type,entity_id,original_filename,legacy_route_id)
  VALUES (file_id,item.organization_id,'payment_transaction',item.payment_transaction_id,item.file_name,item.id);
 END LOOP;
 PERFORM setval(pg_get_serial_sequence('attachment_links','id'), GREATEST(
  COALESCE((SELECT MAX(id) FROM attachment_links),0),
  COALESCE((SELECT MAX(legacy_route_id) FROM attachment_links),0),
  (SELECT last_value FROM attachment_links_id_seq))+1,false);
END $$;

CREATE OR REPLACE FUNCTION attachment_link_removed() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.legacy_route_id IS NOT NULL THEN
  CASE OLD.entity_type
   WHEN 'tenant' THEN DELETE FROM tenant_attachments WHERE id=OLD.legacy_route_id;
   WHEN 'lease' THEN DELETE FROM lease_attachments WHERE id=OLD.legacy_route_id;
   WHEN 'payment_transaction' THEN DELETE FROM payment_transaction_attachments WHERE id=OLD.legacy_route_id;
   ELSE NULL;
  END CASE;
 END IF;
 PERFORM 1 FROM attachments WHERE id=OLD.attachment_id FOR UPDATE;
 UPDATE attachments SET status='deleting',deleted_at=NOW()
 WHERE id=OLD.attachment_id AND NOT EXISTS (SELECT 1 FROM attachment_links WHERE attachment_id=OLD.attachment_id);
 RETURN OLD;
END $$;

CREATE OR REPLACE FUNCTION attachment_parent_removed() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE kind TEXT; owner_id INTEGER;
BEGIN
 kind:=CASE TG_TABLE_NAME WHEN 'tenants' THEN 'tenant' WHEN 'leases' THEN 'lease'
  WHEN 'properties' THEN 'property' WHEN 'buildings' THEN 'building' WHEN 'units' THEN 'unit'
  WHEN 'payment_transactions' THEN 'payment_transaction' END;
 IF TG_TABLE_NAME='payment_transactions' THEN
  SELECT organization_id INTO owner_id FROM payments WHERE id=OLD.payment_id;
 ELSE owner_id:=OLD.organization_id;
 END IF;
 PERFORM a.id FROM attachments a JOIN attachment_links l ON l.attachment_id=a.id
 WHERE l.entity_type=kind AND l.entity_id=OLD.id AND l.organization_id=owner_id ORDER BY a.id FOR UPDATE OF a;
 DELETE FROM attachment_links WHERE entity_type=kind AND entity_id=OLD.id AND organization_id=owner_id;
 RETURN OLD;
END $$;
CREATE TRIGGER payment_transaction_attachment_parent_removed BEFORE DELETE ON payment_transactions
 FOR EACH ROW EXECUTE FUNCTION attachment_parent_removed();
CREATE FUNCTION payment_attachment_parent_removed() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
 PERFORM a.id FROM attachments a JOIN attachment_links l ON l.attachment_id=a.id
 JOIN payment_transactions t ON t.id=l.entity_id
 WHERE l.entity_type='payment_transaction' AND t.payment_id=OLD.id AND l.organization_id=OLD.organization_id
 ORDER BY a.id FOR UPDATE OF a;
 DELETE FROM attachment_links WHERE entity_type='payment_transaction' AND organization_id=OLD.organization_id
 AND entity_id IN (SELECT id FROM payment_transactions WHERE payment_id=OLD.id);
 RETURN OLD;
END $$;
CREATE TRIGGER payment_attachment_parent_removed BEFORE DELETE ON payments
 FOR EACH ROW EXECUTE FUNCTION payment_attachment_parent_removed();
