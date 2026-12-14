-- Preserve successful upload receipts after unlinking, so a delayed retry cannot
-- recreate a file the user has removed. Failed/pending attempts can be retried.
CREATE TABLE attachment_upload_requests (
 organization_id INTEGER NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 request_key VARCHAR(128) NOT NULL,
 entity_type TEXT NOT NULL,
 entity_id INTEGER NOT NULL,
 filename VARCHAR(255) NOT NULL,
 sha256 TEXT NOT NULL,
 attachment_id BIGINT REFERENCES attachments(id) ON DELETE SET NULL,
 link_id BIGINT REFERENCES attachment_links(id) ON DELETE SET NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 PRIMARY KEY (organization_id, user_id, request_key)
);
CREATE INDEX attachment_upload_requests_file ON attachment_upload_requests (attachment_id);
CREATE FUNCTION attachment_upload_aborted() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
 DELETE FROM attachment_upload_requests WHERE attachment_id=OLD.id;
 RETURN OLD;
END $$;
CREATE TRIGGER attachment_upload_aborted BEFORE DELETE ON attachments
 FOR EACH ROW WHEN (OLD.status='pending') EXECUTE FUNCTION attachment_upload_aborted();
