CREATE TABLE attachment_requirements (
 id BIGSERIAL PRIMARY KEY,
 organization_id INTEGER NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
 entity_type TEXT NOT NULL CHECK (entity_type IN ('tenant','lease')),
 name TEXT NOT NULL CHECK (name=btrim(name) AND char_length(name) BETWEEN 1 AND 100),
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 UNIQUE (id,organization_id,entity_type)
);
CREATE UNIQUE INDEX attachment_requirements_name ON attachment_requirements (organization_id,entity_type,lower(name));
-- Composite foreign keys prevent assigning a file from another organization,
-- another record, or another record type, even outside the API.
ALTER TABLE attachment_links ADD CONSTRAINT attachment_links_checklist_target UNIQUE (id,organization_id,entity_type,entity_id);
CREATE TABLE attachment_requirement_assignments (
 requirement_id BIGINT NOT NULL,
 organization_id INTEGER NOT NULL,
 entity_type TEXT NOT NULL,
 entity_id INTEGER NOT NULL,
 link_id BIGINT NOT NULL,
 PRIMARY KEY (requirement_id,entity_id),
 FOREIGN KEY (requirement_id,organization_id,entity_type) REFERENCES attachment_requirements(id,organization_id,entity_type) ON DELETE CASCADE,
 FOREIGN KEY (link_id,organization_id,entity_type,entity_id) REFERENCES attachment_links(id,organization_id,entity_type,entity_id) ON DELETE CASCADE
);
CREATE INDEX attachment_requirement_assignments_link ON attachment_requirement_assignments (link_id);
