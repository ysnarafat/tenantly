-- Executed as the schema owner after each successful migration.
GRANT SELECT ON public.tenants, public.units, public.payments TO tenantly_notifications;
GRANT SELECT (tenant_id, phone_number, email) ON public.tenant_pii TO tenantly_notifications;
GRANT SELECT, INSERT, UPDATE ON public.notification_queue TO tenantly_notifications;
GRANT USAGE, SELECT ON SEQUENCE public.notification_queue_id_seq TO tenantly_notifications;
-- schema_migrations belongs exclusively to the migration tool, not the application.
REVOKE ALL ON public.schema_migrations FROM tenantly_api;
-- Existing audit records are append-only for the running application.
REVOKE UPDATE, DELETE ON public.audit_log FROM tenantly_api;
