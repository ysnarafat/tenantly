CREATE TABLE attachments (
 id BIGSERIAL PRIMARY KEY,
 organization_id INTEGER NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
 original_filename VARCHAR(255) NOT NULL,
 content_type VARCHAR(100) NOT NULL,
 file_size BIGINT NOT NULL CHECK (file_size > 0 AND file_size <= 10485760),
 sha256 TEXT,
 storage_location_id TEXT,
 object_key TEXT,
 legacy_blob BYTEA,
 status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready', 'deleting')),
 uploaded_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 deleted_at TIMESTAMPTZ,
 UNIQUE (id, organization_id),
 UNIQUE (storage_location_id, object_key),
 CHECK ((storage_location_id IS NULL) = (object_key IS NULL)),
 CHECK (status <> 'ready' OR legacy_blob IS NOT NULL OR storage_location_id IS NOT NULL)
);
CREATE TABLE attachment_links (
 id BIGSERIAL PRIMARY KEY,
 attachment_id BIGINT NOT NULL,
 organization_id INTEGER NOT NULL,
 entity_type TEXT NOT NULL,
 entity_id INTEGER NOT NULL,
 original_filename VARCHAR(255) NOT NULL,
 legacy_route_id BIGINT,
 linked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 FOREIGN KEY (attachment_id, organization_id) REFERENCES attachments(id, organization_id) ON DELETE CASCADE,
 UNIQUE (attachment_id, entity_type, entity_id),
 UNIQUE (organization_id, entity_type, entity_id, original_filename)
);
CREATE INDEX attachment_links_parent ON attachment_links (organization_id, entity_type, entity_id);
CREATE UNIQUE INDEX attachment_links_legacy ON attachment_links (entity_type, legacy_route_id) WHERE legacy_route_id IS NOT NULL;
CREATE INDEX attachments_cleanup ON attachments (status, created_at) WHERE status <> 'ready';
CREATE TABLE attachment_cleanup (
 id BIGSERIAL PRIMARY KEY,
 storage_location_id TEXT NOT NULL,
 object_key TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 available_at TIMESTAMPTZ NOT NULL DEFAULT NOW() + INTERVAL '1 hour',
 attempts INTEGER NOT NULL DEFAULT 0,
 UNIQUE (storage_location_id, object_key)
);

CREATE INDEX attachment_cleanup_available ON attachment_cleanup (available_at, id);

-- Copy legacy files once, preserving entity-specific public IDs. The old tables
-- remain available for rollback until all files have been verified in object storage.
DO $$
DECLARE item RECORD; new_id BIGINT;
BEGIN
 FOR item IN
  SELECT a.*, t.organization_id, 'tenant' AS kind, a.tenant_id AS parent_id FROM tenant_attachments a JOIN tenants t ON t.id = a.tenant_id
 LOOP
  INSERT INTO attachments (organization_id, original_filename, content_type, file_size, legacy_blob, status, created_at)
  VALUES (item.organization_id, item.file_name, item.content_type, item.file_size, item.blob, 'ready', item.uploaded_at) RETURNING id INTO new_id;
  INSERT INTO attachment_links (attachment_id, organization_id, entity_type, entity_id, original_filename, legacy_route_id)
  VALUES (new_id, item.organization_id, item.kind, item.parent_id, item.file_name, item.id);
 END LOOP;
 FOR item IN
  SELECT a.*, l.organization_id, 'lease' AS kind, a.lease_id AS parent_id FROM lease_attachments a JOIN leases l ON l.id = a.lease_id
 LOOP
  INSERT INTO attachments (organization_id, original_filename, content_type, file_size, legacy_blob, status, created_at)
  VALUES (item.organization_id, item.file_name, item.content_type, item.file_size, item.blob, 'ready', item.uploaded_at) RETURNING id INTO new_id;
  INSERT INTO attachment_links (attachment_id, organization_id, entity_type, entity_id, original_filename, legacy_route_id)
  VALUES (new_id, item.organization_id, item.kind, item.parent_id, item.file_name, item.id);
 END LOOP;
 PERFORM setval(pg_get_serial_sequence('attachment_links', 'id'), GREATEST(
  COALESCE((SELECT MAX(id) FROM attachment_links), 0),
  COALESCE((SELECT MAX(legacy_route_id) FROM attachment_links), 0)) + 1, false);
END $$;

CREATE FUNCTION attachment_link_removed() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.legacy_route_id IS NOT NULL THEN
  IF OLD.entity_type = 'tenant' THEN DELETE FROM tenant_attachments WHERE id = OLD.legacy_route_id;
  ELSIF OLD.entity_type = 'lease' THEN DELETE FROM lease_attachments WHERE id = OLD.legacy_route_id;
  END IF;
 END IF;
 -- Serialize the last-link decision against uploads, migration and cleanup.
 PERFORM 1 FROM attachments WHERE id = OLD.attachment_id FOR UPDATE;
 UPDATE attachments SET status = 'deleting', deleted_at = NOW()
 WHERE id = OLD.attachment_id AND NOT EXISTS (SELECT 1 FROM attachment_links WHERE attachment_id = OLD.attachment_id);
 RETURN OLD;
END $$;
CREATE TRIGGER attachment_link_removed AFTER DELETE ON attachment_links FOR EACH ROW EXECUTE FUNCTION attachment_link_removed();

CREATE FUNCTION attachment_object_removed() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.storage_location_id IS NOT NULL THEN
  INSERT INTO attachment_cleanup (storage_location_id, object_key) VALUES (OLD.storage_location_id, OLD.object_key) ON CONFLICT DO NOTHING;
 END IF;
 RETURN OLD;
END $$;
CREATE TRIGGER attachment_object_removed AFTER DELETE ON attachments FOR EACH ROW EXECUTE FUNCTION attachment_object_removed();

CREATE FUNCTION attachment_parent_removed() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE kind TEXT;
BEGIN
 kind := CASE TG_TABLE_NAME WHEN 'tenants' THEN 'tenant' WHEN 'leases' THEN 'lease' WHEN 'properties' THEN 'property' WHEN 'buildings' THEN 'building' WHEN 'units' THEN 'unit' END;
 DELETE FROM attachment_links WHERE entity_type = kind AND entity_id = OLD.id AND organization_id = OLD.organization_id;
 RETURN OLD;
END $$;
CREATE TRIGGER tenant_attachment_parent_removed BEFORE DELETE ON tenants FOR EACH ROW EXECUTE FUNCTION attachment_parent_removed();
CREATE TRIGGER lease_attachment_parent_removed BEFORE DELETE ON leases FOR EACH ROW EXECUTE FUNCTION attachment_parent_removed();
CREATE TRIGGER property_attachment_parent_removed BEFORE DELETE ON properties FOR EACH ROW EXECUTE FUNCTION attachment_parent_removed();
CREATE TRIGGER building_attachment_parent_removed BEFORE DELETE ON buildings FOR EACH ROW EXECUTE FUNCTION attachment_parent_removed();
CREATE TRIGGER unit_attachment_parent_removed BEFORE DELETE ON units FOR EACH ROW EXECUTE FUNCTION attachment_parent_removed();

CREATE FUNCTION attachment_location_changed() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.storage_location_id IS NOT NULL AND (OLD.storage_location_id, OLD.object_key) IS DISTINCT FROM (NEW.storage_location_id, NEW.object_key) THEN
  INSERT INTO attachment_cleanup (storage_location_id,object_key) VALUES (OLD.storage_location_id,OLD.object_key) ON CONFLICT DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER attachment_location_changed AFTER UPDATE OF storage_location_id,object_key ON attachments FOR EACH ROW EXECUTE FUNCTION attachment_location_changed();
