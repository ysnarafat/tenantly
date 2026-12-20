#!/bin/sh
# Runs only on an empty volume. Existing clusters require the documented migration.
set -eu
psql -v ON_ERROR_STOP=1 --username postgres --dbname tenantly <<'SQL'
CREATE ROLE tenantly_migrator LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
CREATE ROLE tenantly_api LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
CREATE ROLE tenantly_notifications LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
CREATE ROLE tenantly_backup LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
\i /run/secrets/db_role_passwords
REVOKE ALL ON DATABASE tenantly FROM PUBLIC;
GRANT CONNECT ON DATABASE tenantly TO tenantly_migrator, tenantly_api, tenantly_notifications, tenantly_backup;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
ALTER SCHEMA public OWNER TO tenantly_migrator;
GRANT USAGE ON SCHEMA public TO tenantly_api, tenantly_notifications, tenantly_backup;
GRANT pg_read_all_data TO tenantly_backup;
ALTER DEFAULT PRIVILEGES FOR ROLE tenantly_migrator IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO tenantly_api;
ALTER DEFAULT PRIVILEGES FOR ROLE tenantly_migrator IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO tenantly_api;
ALTER DEFAULT PRIVILEGES FOR ROLE tenantly_migrator IN SCHEMA public REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC;
ALTER DEFAULT PRIVILEGES FOR ROLE tenantly_migrator IN SCHEMA public GRANT EXECUTE ON FUNCTIONS TO tenantly_api;
SQL
