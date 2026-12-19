CREATE TABLE portfolio_attachments (
 id BIGSERIAL PRIMARY KEY,
 property_id INTEGER REFERENCES properties(id) ON DELETE CASCADE,
 building_id INTEGER REFERENCES buildings(id) ON DELETE CASCADE,
 file_name TEXT NOT NULL,
 content_type TEXT NOT NULL,
 file_size BIGINT NOT NULL CHECK (file_size > 0 AND file_size <= 10485760),
 blob BYTEA NOT NULL,
 uploaded_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
 uploaded_at TIMESTAMP NOT NULL DEFAULT (NOW() AT TIME ZONE 'UTC'),
 CHECK (num_nonnulls(property_id, building_id) = 1)
);
CREATE INDEX portfolio_attachments_property ON portfolio_attachments(property_id) WHERE property_id IS NOT NULL;
CREATE INDEX portfolio_attachments_building ON portfolio_attachments(building_id) WHERE building_id IS NOT NULL;
