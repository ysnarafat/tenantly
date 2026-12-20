-- Users created through the legacy admin path only had a primary organization.
-- Preserve that existing access before membership becomes authoritative.
INSERT INTO user_organization_roles(user_id, organization_id, role)
SELECT id, organization_id, role FROM users
WHERE organization_id IS NOT NULL AND role IN ('ORG_ADMIN','Admin','PropertyManager','Accountant')
ON CONFLICT (user_id, organization_id) DO NOTHING;

ALTER TABLE properties ADD CONSTRAINT properties_id_organization_unique UNIQUE (id, organization_id);
CREATE TABLE property_manager_assignments (
 property_id INTEGER NOT NULL,
 user_id INTEGER NOT NULL,
 organization_id INTEGER NOT NULL,
 assigned_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
 created_at TIMESTAMP NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC'),
 PRIMARY KEY (property_id, user_id),
 FOREIGN KEY (property_id, organization_id) REFERENCES properties(id, organization_id) ON DELETE CASCADE,
 FOREIGN KEY (user_id, organization_id) REFERENCES user_organization_roles(user_id, organization_id) ON DELETE CASCADE
);
CREATE INDEX property_manager_assignments_user_org ON property_manager_assignments(user_id, organization_id);
ALTER TABLE tenants ADD COLUMN created_by INTEGER REFERENCES users(id) ON DELETE SET NULL;
CREATE INDEX tenants_created_by ON tenants(created_by) WHERE created_by IS NOT NULL;

-- Previous reset tokens were never delivered and used timezone-dependent expiry.
UPDATE password_reset_tokens SET used = true WHERE used = false;
