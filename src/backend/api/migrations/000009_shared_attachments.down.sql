-- Object-backed uploads cannot be reconstructed inside a SQL rollback.
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM attachments WHERE storage_location_id IS NOT NULL) OR EXISTS (SELECT 1 FROM attachment_cleanup) THEN
  RAISE EXCEPTION 'Export object-backed attachments and finish object cleanup before rolling back shared attachment storage';
 END IF;
END $$;
DROP TRIGGER tenant_attachment_parent_removed ON tenants;
DROP TRIGGER lease_attachment_parent_removed ON leases;
DROP TRIGGER property_attachment_parent_removed ON properties;
DROP TRIGGER building_attachment_parent_removed ON buildings;
DROP TRIGGER unit_attachment_parent_removed ON units;
DROP FUNCTION attachment_parent_removed();
DROP TABLE attachment_links;
DROP FUNCTION attachment_link_removed();
DROP TABLE attachments;
DROP FUNCTION attachment_object_removed();
DROP FUNCTION attachment_location_changed();
DROP TABLE attachment_cleanup;
