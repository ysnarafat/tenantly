#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
: "${BACKUP_S3_URI:?Set BACKUP_S3_URI to s3://bucket/prefix}"
[[ "$BACKUP_S3_URI" == s3://?* && "$BACKUP_S3_URI" != *$'\n'* ]] || { echo 'Invalid S3 destination' >&2; exit 2; }
backup_dir=${BACKUP_DIR:-/backups}
recipients=${BACKUP_RECIPIENTS_FILE:-/run/secrets/backup_recipients}
[[ -r "$recipients" ]] || { echo 'Missing age public recipients file' >&2; exit 2; }
[[ -d "$backup_dir" && -w "$backup_dir" ]] || { echo 'Backup directory is not writable' >&2; exit 2; }
exec 9>"$backup_dir/.backup.lock"
flock -n 9 || { echo 'Another backup is running' >&2; exit 1; }
stamp=$(date -u +%Y%m%dT%H%M%SZ)
# A random suffix avoids overwriting an earlier backup during repeated/manual runs.
partial=$(mktemp "$backup_dir/.partial-tenantly-${stamp}-XXXXXX")
filename=${partial##*/}
complete="$backup_dir/${filename#.partial-}.dump.age"
trap 'rm -f -- "$partial"' EXIT
# pipefail prevents publishing a successful encryption of an incomplete/failed dump.
pg_dump --format=custom --no-owner --no-acl --dbname=tenantly | age --encrypt --recipients-file "$recipients" > "$partial"
[[ -s "$partial" ]] || { echo 'Empty encrypted backup' >&2; exit 1; }
mv -- "$partial" "$complete"
# Upload only ciphertext. IAM should allow PutObject only; never DeleteObject.
aws s3 cp "$complete" "${BACKUP_S3_URI%/}/$(basename "$complete")" --only-show-errors
# Freshness means the off-host upload succeeded, not just the local dump.
date -u +%FT%TZ > "$backup_dir/.last-success.tmp"
mv "$backup_dir/.last-success.tmp" "$backup_dir/last-success"
# Delete only old encrypted local files, and only after a successful off-host copy.
find "$backup_dir" -maxdepth 1 -type f -name 'tenantly-*.dump.age' -mtime +14 -delete
printf 'Encrypted database backup uploaded: %s\n' "$(basename "$complete")"
