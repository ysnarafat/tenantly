ALTER TABLE tenants DROP COLUMN created_by;
DROP TABLE property_manager_assignments;
ALTER TABLE properties DROP CONSTRAINT properties_id_organization_unique;
