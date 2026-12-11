#!/bin/bash
# Nightly PostgreSQL backup to S3 (internet-map/backups/). Run by em-backup.timer.
# Restore test (do it once before launch, see docs/production-readiness.md):
#   createdb em_restore && pg_restore -d em_restore -j4 em-YYYYMMDD.dump
set -euo pipefail
set -a; . /etc/en-micro/controller.env; set +a
dir=/var/lib/en-micro/backups
mkdir -p "$dir"
f="$dir/em-$(date -u +%Y%m%d-%H%M).dump"
# Raw results are excluded: they are bulky, reproducible by re-scanning and
# pruned anyway; counters, inventory, datasets metadata and audit are kept.
pg_dump --format=custom --compress=6 --exclude-table-data=results -d "$EM_DATABASE_URL" -f "$f"
/opt/en-micro/bin/emctl backup-upload "$f"
# keep 3 local copies
ls -1t "$dir"/em-*.dump | tail -n +4 | xargs -r rm --
