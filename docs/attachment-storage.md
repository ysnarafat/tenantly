# Attachment storage

Tenant and lease files use private S3-compatible object storage. PostgreSQL stores
metadata, record links, migration references, and durable cleanup work. Existing
database-backed files remain readable until migrated.

## Test uploads locally

Use MinIO for local development. These steps assume PostgreSQL and the API's
existing database/auth configuration are available, and Go and frontend
dependencies are installed.

1. From the repository root, start local object storage.

   ```sh
   docker compose -f docker-compose.yml -f docker-compose.attachments.yml up -d attachment-storage
   ```

2. Open `http://localhost:9001` and sign in with the development defaults.

   - Username `tenantly-local`
   - Password `tenantly-local-development`

   Create a private bucket named `tenantly-attachments`. If you override
   `LOCAL_STORAGE_ACCESS_KEY` or `LOCAL_STORAGE_SECRET_KEY` when starting MinIO,
   use those credentials in the API configuration below as well.

3. Add or update these settings in `src/backend/api/.env` for an API running
   directly on your machine.

   ```dotenv
   ATTACHMENT_STORAGE_ACTIVE=local
   ATTACHMENT_STORAGE_LOCATIONS='{"local":{"endpoint":"http://localhost:9000","region":"us-east-1","bucket":"tenantly-attachments","access_key_env":"ATTACHMENT_S3_ACCESS_KEY","secret_key_env":"ATTACHMENT_S3_SECRET_KEY","path_style":true}}'
   ATTACHMENT_S3_ACCESS_KEY=tenantly-local
   ATTACHMENT_S3_SECRET_KEY=tenantly-local-development
   ```

   Choose the endpoint according to where the API runs.

   | API location | Storage endpoint |
   | --- | --- |
   | Directly on your machine | `http://localhost:9000` |
   | Inside the same Compose network | `http://attachment-storage:9000` |

   For a Compose-run API, supply these variables through the root `.env` or
   exported shell environment used by Compose, and recreate the API container
   after changing them. The host-run API reads `src/backend/api/.env`.

4. Start or restart the API. From the repository root, run

   ```sh
   cd src/backend/api
   go run cmd/server/main.go
   ```

   The API applies pending database migrations automatically on startup.

5. In another terminal, start the frontend from the repository root.

   ```sh
   cd src/frontend
   npm run start:local
   ```

6. Open `http://localhost:4200` and sign in as an Admin or PropertyManager.
   Save a tenant or lease, then open its action menu and select **Attachments**.
   Choose **Upload files** and select a PDF, JPEG, PNG, GIF, or WebP file. Each
   record supports up to ten files, with a maximum size of 10 MiB per file.

7. Reload the attachment list and verify preview, download, and removal. Open
   the `tenantly-attachments` bucket in the MinIO console to inspect the stored
   objects. Object keys use generated identifiers, while the application shows
   the original filenames. File objects persist in the
   `attachment_storage_data` Docker volume across container restarts.

   Removing the final link hides the file from the application immediately.
   Physical object cleanup has a one-hour grace period and runs while the API
   is active.

## Configuration

Set these environment variables on the API and migration command. Location names
are permanent identifiers for a particular account and bucket. Add a new name
when moving providers or buckets, and retain old entries until migration and
cleanup finish. Credentials are resolved from the named environment variables.

```sh
ATTACHMENT_STORAGE_ACTIVE=r2-primary
ATTACHMENT_STORAGE_LOCATIONS='{"r2-primary":{"endpoint":"https://ACCOUNT_ID.r2.cloudflarestorage.com","region":"auto","bucket":"tenantly-attachments","access_key_env":"ATTACHMENT_S3_ACCESS_KEY","secret_key_env":"ATTACHMENT_S3_SECRET_KEY","path_style":true}}'
ATTACHMENT_S3_ACCESS_KEY=...
ATTACHMENT_S3_SECRET_KEY=...
```

Create a private bucket and restrict API credentials to that bucket. Configure
provider billing alerts. The application streams authenticated downloads and
uploads through the API, so browser bucket CORS configuration is unnecessary.
Missing configuration leaves existing database files readable, while uploads
return a storage-unavailable error. Malformed configuration fails startup.

For AWS S3, omit `endpoint`, use the bucket's region, and set `path_style` to false.
The AWS default credential chain is used when credential environment names are
omitted. For B2, supply its S3 endpoint, region, bucket, and credential names.

The base Compose configuration forwards the active location, location JSON, and
`ATTACHMENT_S3_ACCESS_KEY` / `ATTACHMENT_S3_SECRET_KEY` environment variables.
For simultaneous providers using additional credential names, forward those names
in a deployment override as well. Follow the local walkthrough above to use
MinIO on ports 9000/9001.

## Slow uploads

The attachment panel shows upload progress while transferring a file, then
**Saving file…** while waiting for server confirmation. Upload and removal
controls stay disabled during this operation. The page remains responsive.

The API allows two minutes for saving a received file to storage. The bundled
Nginx configurations allow 180 seconds of inactivity while reading an upload or
communicating with the API, leaving headroom for that storage deadline. These
are idle timeouts between reads or writes. A continuously progressing upload can
run longer than 180 seconds. Apply equivalent limits to any external reverse
proxy used by your deployment, and reload or recreate proxies after updating
configuration. File size remains limited to 10 MiB.

## Retry and cancellation behavior

After a connection failure or server error, **Retry upload** resends the file
with its original `Idempotency-Key`. The API scopes that key to the organization
and uploader and checks the record, filename, and file checksum. If the first
request already saved the file, the retry returns its original attachment.
Concurrent retries share the same saved result. A reused key with different
content returns a conflict. A retry of a removed upload returns a gone response.
The server applies migration `000010_attachment_upload_requests` on startup.
Clients that omit the header retain the ordinary upload behavior.

Closing the attachment view or navigating away cancels its active browser
requests and stops queued uploads. Files saved before cancellation can appear
when the list is reopened. A selected retry is retained while the attachment
view stays open. Reopening the view reloads saved files from the server.

Session refresh is shared across waiting requests and ends on success, failure,
logout, or a 15-second timeout. A failed refresh returns an error and redirects
to login. Errors from the retried business request are returned to the caller.

## Migration

From `src/backend/api`, after applying database migrations, run

```sh
go run ./cmd/attachments -target r2-primary
```

The command copies files, checks size and SHA-256 using a destination read, then
switches each metadata row transactionally. It is safe to retry. Database and
object-storage sources are supported. The API can continue reading either
location during migration. Source objects are queued for deletion. Legacy bytes
are removed from both the shared table and legacy tables after verification.
Each file migration has a two-minute deadline.

The API retries cleanup every minute. Objects queued for deletion have a one-hour
grace period. Interrupted uploads older than one hour are reclaimed. Cleanup
runs safely across multiple API instances. Failed object deletions back off for
five minutes so other cleanup work can proceed. Keep the API running until queued
cleanup has finished before removing old credentials.

The schema rollback refuses to proceed while object-backed files exist. Restore
a pre-migration database and corresponding files when rolling back deployment.

## Backup and restore

Back up PostgreSQL and copy private bucket objects to a separate backup location.
Retain object copies long enough to cover the database backup retention window,
including the one-hour deletion grace period. A database snapshot alone cannot
restore an object-backed file.

Before production activation, restore a database backup to an isolated database,
restore its matching object copies to a private recovery bucket, configure the
saved location names for that recovery bucket, and verify representative tenant
and lease downloads against their SHA-256 values. Never run cleanup against
production buckets from a restored test database. Production provider credentials
and a completed restore drill are deployment prerequisites to verify separately.
