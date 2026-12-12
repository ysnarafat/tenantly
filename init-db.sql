-- PostgreSQL has no CREATE DATABASE IF NOT EXISTS; psql executes the CREATE
-- only when the database is absent. CREATE DATABASE must run outside a transaction.
SELECT 'CREATE DATABASE tenantly'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'tenantly')\gexec

-- Connect to the application database
\c tenantly;

-- Create extensions if needed
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- Set timezone
SET timezone = 'Asia/Dhaka';