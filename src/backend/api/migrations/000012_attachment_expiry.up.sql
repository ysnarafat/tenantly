-- A calendar date avoids shifting document validity when users change timezone.
ALTER TABLE attachments ADD COLUMN expires_on DATE;
CREATE INDEX attachments_org_expiry ON attachments (organization_id,expires_on,id)
 WHERE status='ready' AND expires_on IS NOT NULL;
