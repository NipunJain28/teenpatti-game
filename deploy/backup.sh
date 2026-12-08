#!/usr/bin/env bash
# Nightly Postgres dump to the R2 backups bucket; keeps 14 days. Run from cron as the teenpatti user.
set -euo pipefail

: "${BACKUP_REMOTE:?set BACKUP_REMOTE, e.g. r2:teenpatti-backups}"
stamp=$(date -u +%Y%m%d-%H%M)
file=/tmp/teenpatti-$stamp.sql.gz

pg_dump --no-owner teenpatti | gzip -9 > "$file"
rclone copyto "$file" "$BACKUP_REMOTE/db/teenpatti-$stamp.sql.gz"
rm -f "$file"

rclone delete --min-age 14d "$BACKUP_REMOTE/db"
