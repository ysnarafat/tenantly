# Attachment storage

Tenant, lease, property, building, unit, and payment transaction files use private S3-compatible object storage. PostgreSQL stores
metadata, record links, migration references, and durable cleanup work. Existing
database-backed files remain readable until migrated.

## Test uploads locally

Use RustFS for local development. These steps assume PostgreSQL and the API's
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
   `LOCAL_STORAGE_ACCESS_KEY` or `LOCAL_STORAGE_SECRET_KEY` when starting RustFS,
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
   the `tenantly-attachments` bucket in the RustFS console to inspect the stored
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
RustFS on ports 9000/9001.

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


## Document library

Open **Documents** to search filenames, descriptions, and tags, filter by category,
and inspect every record using a file. Upload selects an existing record first.
**Attach existing** links a stored file without uploading a second copy.
Removing an attachment from one record preserves other links; **Delete file** in
Documents removes it from every linked record after confirmation.

Property and building pages include an Attachments action. Unit cards and saved
unit dialogs also expose attachments. Payment transaction URLs remain compatible;
the shared migration copies existing receipts into the same storage lifecycle.

## Security scanning

Production (`ENVIRONMENT=production`) requires `ATTACHMENT_SCAN_ADDRESS=host:3310`.
Uploads fail closed when the scanner is unavailable or rejects a file. Scanner
configuration is independent of the storage provider. In development scanning is
optional; leaving the address empty skips antivirus scanning.

For a Compose API, enable the optional scanner:

```sh
docker compose -f docker-compose.yml -f docker-compose.attachment-security.yml up -d attachment-scanner api
```

The scanner port is private to the Compose network. Do not expose ClamD's
unauthenticated TCP port publicly. Its signature volume persists across restarts;
FreshClam refreshes signatures. Allow approximately 4 GiB RAM and startup time for
signature downloads. See the [ClamAV Docker documentation](https://docs.clamav.net/manual/Installing/Docker.html).
For a host-run API, use an independently secured ClamD listener accessible to the
host and set its address in `src/backend/api/.env`.

Existing files have no scan timestamp. With scanning enabled their downloads are
blocked until scanned. Before enabling production traffic, run the attachment
migration command with the scanner address and target storage configured; using
the current target scans files in place. A rejected file stops the command and
remains blocked; investigate/remove it, then rerun. Never disable production
scanning to work around a scan failure.

Uploads allowlisted MIME signatures and matching extensions are checked; images
are limited to 20 megapixels. Requests spool to temporary disk above 64 KiB, allow
8 concurrent uploads per API instance, bound transfer reads to two minutes and
the whole upload request to three minutes, and retain no SQL transaction during scans
or object transfers. Provision private temporary disk space for concurrent uploads
and migrations. Downloads require current active organization membership, use
private/no-store caching, and do not expose storage keys or public bucket URLs.

The local Compose storage image uses RustFS because the previous MinIO Docker Hub
image is unavailable. Its separate named volume does not convert or overwrite an
existing MinIO volume. Preserve any old volume and use the verified migration
command to move its files while the old service is available. The local service is
for development; production remains a private managed S3-compatible bucket.
RustFS setup follows its [Docker instructions](https://docs.rustfs.com/en/installation/container/docker).

## Expiry alerts

In Documents, edit details to set or clear an optional expiry date. Dashboard and
Documents show counts for expired files and files expiring in the next 30 days.
Click a count to open the matching list. A file remains valid on its expiry date;
it becomes overdue the following day. Calendar comparisons use UTC consistently
across API instances. Alerts are calculated from current metadata, so updating a
date or deleting a file immediately affects the next load. This version sends no
email or SMS and does not create persistent notification queue entries.

## Reproducible local storage and restore drill

The opt-in test `TestSharedAttachmentLiveStorageAndRestore` creates unique buckets
and database schemas, uploads a PDF through the real storage adapter, copies the
object to a separate recovery bucket, dumps/restores the test schema using
`pg_dump` inside a local PostgreSQL container, deletes the source object, and
verifies recovered bytes and SHA-256 metadata. It removes its buckets and schemas
on completion. Run against dedicated local test services only:

```sh
# Start an ephemeral, loopback-only server. These are test-only credentials.
docker run --rm -d --name tenantly-attachment-storage-test \
  -p 127.0.0.1:19000:9000 --tmpfs /data:rw,size=256m,mode=1777 \
  -e RUSTFS_ACCESS_KEY=tenantly-test \
  -e RUSTFS_SECRET_KEY=tenantly-isolated-test-secret \
  rustfs/rustfs@sha256:69bd3c4d8d79b74723bfd68c9fbd9085155d4d4b44a5a136d87502f3075cc68c /data

cd src/backend/api
ATTACHMENT_TEST_S3_ENDPOINT=http://127.0.0.1:19000 \
ATTACHMENT_TEST_POSTGRES_CONTAINER=local-postgres \
TZ=UTC go test ./internal/services -run TestSharedAttachmentLiveStorageAndRestore -count=1 -v

docker stop tenantly-attachment-storage-test
```

The PostgreSQL container must host the dedicated test database selected by the
usual test configuration and allow `pg_dump` for that user. This drill verifies
local recovery mechanics; repeat a recovery drill with production's actual
provider, credentials, encryption, and backup retention before deployment.

## Suggested feature sequence

1. **Shared document library** (implemented): find a file once and reuse it across
   tenant, lease, property, building, unit, and payment transaction records.
2. **Expiry attention list** (implemented): see expired and upcoming documents in
   the dashboard, then open the matching document list to act on them.
3. **Organization-defined paperwork checklists** (implemented): show missing items such
   as tenant identity evidence or a signed lease. Requirements should start empty
   and be chosen by each organization; a file upload alone should not imply that
   its contents have been reviewed or verified.
4. **Version history and review** (later): keep a traceable replacement history,
   identify the current signed copy, and record a reviewer's decision separately
   from antivirus results.
5. **Time-limited external requests** (later): allow a tenant to submit requested
   paperwork through a scoped, expiring upload link with revocation and limits.

Version history/review and time-limited external requests are planned functionality.
See the [next implementation sequence](attachment-roadmap.md) for dependencies,
security requirements, and acceptance checks.


## Tenant and lease paperwork checklists

1. As an Admin or organization administrator, open **Documents → Paperwork checklists**.
2. Select **Tenant** or **Lease** and add the requirements your organization needs,
   for example “Identity evidence” or “Signed agreement.” Names are limited to
   100 characters; each record type supports up to 20 requirements. No default
   requirements are imposed. Changes apply to all of the organization's records
   of that type. Renaming a requirement preserves existing file assignments.
3. Open a saved tenant or lease's **Attachments** view. Upload a file or use
   **Attach existing**, then select that linked file beside the relevant checklist
   item. A file can meet several items only when explicitly selected for each.
4. Inspect the count and status: **Not provided**, **Expired**, **Security scan
   required**, or **Provided**. Expiry uses the same UTC calendar boundary as
   document alerts; a file is current through its expiry date. With antivirus
   scanning enabled, an unscanned file does not count as provided. Uploading a
   file alone does not automatically complete an item.
5. Select **Not provided** to clear an assignment. This preserves the file.
   Removing a file's link clears its assignments for that record. Other records
   that use the same file retain their assignments. Deleting a file from Documents
   clears all of its assignments. Removing a requirement removes its assignments
   across that record type and preserves uploaded files.

Checklist completion reports paperwork supplied; it does not certify the file's
identity, legal validity, signature, contents, or human review. It does not block
saving tenants or leases. With no configured requirements the UI shows an
unconfigured state rather than asserting that paperwork is complete.

Definition changes are restricted to Admin/ORG_ADMIN/SUPER_ADMIN members. Assigning
or clearing files follows the existing Admin/PropertyManager attachment-write
policy; Accountants have read-only access. Active membership is revalidated on
requests, and composite database foreign keys enforce organization, record type,
and record ownership for assignments. Definition and assignment changes use the
audit service. Storage providers and object keys do not participate in checklist
configuration, so switching providers preserves requirements and assignments.

Migration `000013_attachment_checklists` introduces `attachment_requirements` and
`attachment_requirement_assignments`. The first holds organization-owned labels;
the second connects a requirement and record to an existing attachment link. No
file bytes are duplicated. Rolling this migration back removes checklist settings
and assignments while preserving attachment metadata, links, and stored files.
