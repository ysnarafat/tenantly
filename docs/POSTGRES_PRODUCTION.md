# PostgreSQL production security and nightly encrypted backups

**Integration status: reference templates only.** The current
`docker-compose.prod.yml` does not mount these PostgreSQL configuration/secret files
or define the `db-migrate` and `db-backup` services. The API still runs migrations
on startup. Compose wiring, separate runtime credentials and migration startup
coordination must be implemented before using this deployment design. The systemd
unit cannot run until its backup service exists. Instructions below describe the
intended setup after that integration; they do not describe the current deployment.

These changes prepare the repository; they do not change a running production server,
create an S3 bucket, install a timer, or replace existing database volumes.
No container configuration can guarantee that a breach is impossible. A compromised
API can still exercise its legitimate tenant-data permissions. Protect the host,
application authorization, secrets, and backups as well as PostgreSQL.

## Intended protections after integration

- No published PostgreSQL port. A dedicated internal Docker network connects only
  PostgreSQL, the API, notifications, migration jobs and backup jobs. Web containers
  cannot join it. Host/Docker administrators remain trusted.
- All TCP connections require TLS and SCRAM authentication. Clients use
  `verify-full` / `VerifyFull`, checking both CA and the `postgres` DNS identity.
  Superuser, replication, other database names, and plaintext TCP logins are rejected.
- Separate logins: `tenantly_migrator` owns the public schema; `tenantly_api` has
  application CRUD and sequence/function access; `tenantly_notifications` reads
  tenants/units/payments, selects only contact ID/phone/email from `tenant_pii`, and
  reads/inserts/updates the notification queue;
  `tenantly_backup` has `pg_read_all_data`. None is a superuser or can create roles,
  create databases, replicate, or bypass row-level security. Existing audit records are append-only for the API. Runtime API cannot
  change the schema, truncate tables, or read the migration control table.
- Production migrations run in a separate short-lived container before application
  startup. Production removes the API's host migration bind mount so a runtime
  compromise cannot rewrite migration sources. Local development retains automatic migrations. New table/sequence/function
  privileges are applied through the migration owner's default privileges.
- Database passwords live in per-service secret files, outside connection strings and
  container environment variables. Compose file secrets are host bind mounts, **not
  an encrypted secret store**; their host ownership and permissions must be protected.
- PostgreSQL runs as UID/GID 70 with a read-only root filesystem, no Linux capabilities,
  no privilege escalation, bounded processes and rotating container logs. The database
  volume remains writable. SQL/bind-value logging is disabled to reduce PII leakage.
- PostgreSQL 18 data mounts at `/var/lib/postgresql`, with explicit PGDATA
  `/var/lib/postgresql/18/docker`. The production volume must already exist; Compose
  cannot silently create an empty replacement under a misspelled name.

References: [PostgreSQL authentication rules](https://www.postgresql.org/docs/18/auth-pg-hba-conf.html),
[official image storage layout](https://hub.docker.com/_/postgres),
[Compose secrets](https://docs.docker.com/compose/how-tos/use-secrets/),
[PostgreSQL predefined roles](https://www.postgresql.org/docs/18/predefined-roles.html).

## Intended installation after integration on a Linux production host

Use Docker Compose 2.24.4 or newer. Commands below assume `/opt/tenantly`, Docker without
user-namespace remapping, and the Alpine image's postgres UID 70, API UID 1000 and
notification UID 1001. Adjust host ownership if using rootless Docker, remapping, or
images with different UIDs. Keep credentials on a native Linux filesystem supporting
Unix ownership/modes. Never use `chmod 777` as a workaround.

1. Merge [production.env.example](../deploy/postgres/production.env.example) into the
   server's `.env`, preserving the application's required JWT/NID/SMTP/origin settings.
   Set the real bucket/prefix. Do not put database passwords in `.env`.
2. Provision unique database credentials and the files required by your deployment
   through your secret-management process. Keep passwords out of source control.

3. Issue a server certificate from your private CA with `subjectAltName=DNS:postgres`,
   server-auth usage, and an expiry that you monitor. Place `server.crt`, `server.key`
   and the CA's public `ca.crt` into `deploy/secrets`. Include intermediates in
   `server.crt` when needed. Keep the CA private key off this server.

   ```sh
   sudo chown 70:70 deploy/secrets/server.key
   sudo chmod 600 deploy/secrets/server.key
   sudo chmod 644 deploy/secrets/server.crt deploy/secrets/ca.crt
   ```

4. Generate an [age](https://age-encryption.org/) identity on a separate trusted
   machine, store the identity in your offline recovery vault, and copy only its
   public recipient to the production server as `deploy/secrets/backup-recipients.txt`:

   ```sh
   # On the recovery machine, not production:
   umask 077
   age-keygen -o tenantly-backup-identity.txt
   age-keygen -y tenantly-backup-identity.txt > backup-recipients.txt
   ```

   Keep at least two independently recoverable copies of the private identity.
   An organization recovery recipient can be added as another line in the recipients
   file. Losing every matching identity makes the backups unrecoverable.

5. **Only for a brand-new deployment**, create the explicitly named empty volume and
   give PostgreSQL ownership. Do not run this as a migration recipe for existing data:

   ```sh
   docker volume create tenantly-postgres18-production
   docker run --rm --user 0 --entrypoint sh \
     -v tenantly-postgres18-production:/data postgres:18-alpine \
     -c 'chown 70:70 /data && chmod 700 /data'
   sudo install -d -o 70 -g 70 -m 700 /opt/tenantly/backups
   ```

6. Configure S3 credentials. Prefer a narrowly scoped instance IAM role. On EC2,
   enforce IMDSv2; container access may need the instance metadata hop limit of 2.
   Create an empty `aws-credentials` file for the instance-role case, owned by UID 70 with mode 0600.
   If instance roles are unavailable, write a dedicated `[default]` AWS credentials
   profile into that file, keeping owner 70 and mode 0600. Never reuse an administrator
   key or bake credentials into an image. Keep the bucket private, require HTTPS,
   enable versioning, and use Object Lock with a separately administered retention
   policy (for example, 35 days). Configure bucket lifecycle and retention independently
   of the production machine. Backup IAM should allow `s3:PutObject` and
   `s3:AbortMultipartUpload` only on the backup prefix; it does not need GetObject,
   ListBucket or DeleteObject. Additional KMS permissions are needed if the bucket
   requires SSE-KMS.

7. Run `sh scripts/deploy-compose.sh prod`. It builds the API/migration and backup
   images, runs migrations, and starts the services. For a reproducible release,
   set `POSTGRES_IMAGE` to a tested PostgreSQL **18 Alpine** image digest and use
   that image for the volume-preparation command too. Pull/test minor security updates
   regularly; changing the major version requires a planned database upgrade.

8. Test one backup before enabling the schedule:

   ```sh
   docker compose -f docker-compose.yml -f docker-compose.prod.yml \
     --profile backup run --rm --no-deps db-backup
   ```

   Confirm the encrypted object exists in the remote bucket using a separate recovery
   account and perform the restore drill below. The backup process deliberately cannot
   read or delete the off-host objects.

## Existing production data: migration is required

**Do not run `down -v`, prune volumes, reinitialize, or switch mount paths blindly.**
The old configuration used a PostgreSQL 18 image with an older volume target. Actual
PGDATA may be in an anonymous Docker volume rather than the named `postgres_data`.
Inspect the running container's `Mounts`, `SHOW data_directory`, and `SHOW server_version`
before changing anything. Keep a tested backup and the old volume intact.

Use a maintenance window and this sequence:

1. Produce an encrypted dump from the existing cluster with its current working
   credentials. Verify decryption and restore it into a separate disposable database.
2. Pause the API, notification workers and other writers. Take a final consistent dump.
3. Initialize a **new, distinctly named** production volume with the hardened configuration
   and generated roles. Start just postgres; do not start the API yet.
4. Decrypt the final dump on a trusted machine/host with encrypted scratch storage.
   Restore into the new empty `tenantly` database **as `tenantly_migrator`**, using
   `pg_restore --no-owner --no-acl --exit-on-error --single-transaction` and a temporary
   TLS-verified client on `db-network`. Mount the migrator passfile and public CA only.
   This ensures restored objects are owned by the migration role. Keep the new
   database owned by postgres and the public schema owned by the migrator.
5. Run the migration job. Its final grants restrict runtime access to
   `schema_migrations` and apply notification permissions. Check ownership, login
   permissions and application flows before switching traffic. Disable the known legacy
   demonstration users introduced by old migrations and provision real administrators
   as described in DEPLOYMENT_READINESS.md.
6. Take and restore a backup from the new system before retiring any old storage.

The init script only runs for an empty cluster. Editing it does not rotate passwords
or change permissions on an existing cluster. Credential rotation requires changing
both the database role password and its corresponding passfile, then restarting its
connection pools. Rotate the migration/bootstrap SQL copy consistently too, or remove
that bootstrap secret from the deployment after a separately reviewed provisioning
process. Never log or paste password-bearing SQL into tickets.

## Nightly schedule: 02:00 Bangladesh time

The timer adds up to five minutes of jitter and catches up after host downtime.
The unit assumes `/opt/tenantly`; edit `WorkingDirectory` for a different checkout
(the current GitHub deployment workflow uses `/home/DEPLOY_USER/tenantly`).
The nightly command uses already built images and never rebuilds or restarts PostgreSQL.

```sh
sudo install -m 644 deploy/systemd/tenantly-db-backup.service /etc/systemd/system/
sudo install -m 644 deploy/systemd/tenantly-db-backup.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now tenantly-db-backup.timer
systemctl list-timers tenantly-db-backup.timer
# Manual scheduled-path test and logs:
sudo systemctl start tenantly-db-backup.service
journalctl -u tenantly-db-backup.service --since today
```

The job streams `pg_dump --format=custom` directly through age encryption and writes
only ciphertext to the backup directory. A failed dump/encryption never publishes a
completed archive. Upload failure retains the encrypted local copy and fails the job;
`last-success` changes only after a successful remote upload. The job takes an exclusive
lock and prunes encrypted local copies older than approximately 15 days only after a
successful upload. Remote retention is controlled by the bucket, not this script.

Set an **external** alert on a missing remote backup or `last-success` older than 26
hours, plus systemd job failure. A stopped server cannot alert reliably about itself.
S3 object-created monitoring and your existing operations monitor are suitable. Review
backup size trends as well as exit status. Local copies are useful for recovery speed
but are not independent backups if the host is lost.

Nightly dumps imply up to roughly 24 hours of data loss between successful runs (longer
if failures go unnoticed). If that is unacceptable, add established WAL archiving/PITR
with pgBackRest or managed PostgreSQL and a separately tested recovery policy.
A dump covers one database, not cluster roles, filesystem uploads or external object
storage. Keep deployment configuration, migration code and separate document backups.

## Restore drill (monthly and before deployment changes)

Use a separate trusted recovery host with the private age identity and a disposable
PostgreSQL database. Download ciphertext using a separate read-authorized recovery
account. Do not mount the age identity on production. Use encrypted scratch storage,
mode 0700 directories, and mode 0600 files for decrypted recovery data.

```bash
set -euo pipefail
umask 077
# /secure-restore must be on an encrypted volume, not a shared /tmp directory.
mkdir -p /secure-restore
chmod 700 /secure-restore
age --decrypt -i /recovery/tenantly-backup-identity.txt \
  -o /secure-restore/tenantly.dump tenantly-TIMESTAMP.dump.age
# Continue only after age has successfully authenticated the complete archive.
pg_restore --list /secure-restore/tenantly.dump > /secure-restore/archive-list.txt
# RECOVERY_DATABASE_URL must select a dedicated EMPTY recovery DB, never production.
pg_restore --dbname="$RECOVERY_DATABASE_URL" --no-owner --no-acl \
  --exit-on-error --single-transaction /secure-restore/tenantly.dump
```

Verify organization/user/property/lease/payment counts and representative application
flows, including decrypting a tenant NID with the recovered application key. Keep the
NID encryption key, hash pepper, and any previous key versions in a separate recovery
vault: the database dump alone cannot recover encrypted NIDs. Record restore time and
results. Remove decrypted files when finished and dispose of the encrypted scratch
volume according to your storage policy; deleting a file does not securely erase SSD
blocks. Reapply the provisioned role permissions when restoring for actual deployment.

## Host protections that remain essential

Use encrypted host/cloud volumes (database, Docker storage, swap and backup staging),
restricted SSH, prompt host/Docker/PostgreSQL updates, a firewall allowing only required
HTTPS/administration traffic, and restricted access to the Docker socket/group. Docker
access is effectively host administrator access. Monitor disk capacity, authentication
failures, certificate expiry and backup freshness. Keep secrets out of source control
and support bundles. Do not expose database administration tools to the public internet.

## Verification

With production environment values configured, validate the deployment files and
application build before starting the stack:

```sh
bash -n deploy/backup/backup.sh
sh -n deploy/postgres/init.sh scripts/deploy-compose.sh
docker compose -f docker-compose.yml -f docker-compose.prod.yml --profile backup config --quiet
cd src/backend/api
GOTOOLCHAIN=auto go build ./...
```

On the target deployment, verify database login restrictions and TLS, run one real
backup, and complete the restore drill above. Check S3 IAM, retention, timer execution,
volume layout and certificates against the actual server configuration.
