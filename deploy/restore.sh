#!/bin/sh
# Restore a backup created by backup.sh.
#   deploy/restore.sh --verify <backup-dir>   check checksums only
#   deploy/restore.sh <backup-dir>            restore (REPLACES all current data)
set -eu
VERIFY=0
if [ "${1:-}" = "--verify" ]; then VERIFY=1; shift; fi
DIR="${1:?usage: restore.sh [--verify] <backup-dir>}"
( cd "$DIR" && sha256sum -c SHA256SUMS )
[ "$VERIFY" = 1 ] && { echo "Checksums OK"; exit 0; }
printf 'This replaces ALL current Sackgeld data with the backup in %s. Type RESTORE to continue: ' "$DIR"
read -r answer
[ "$answer" = "RESTORE" ] || { echo "Aborted."; exit 1; }
APP="$(docker compose ps -aq app)"
[ -n "$APP" ] || { echo "app container not found (run from the deploy directory)"; exit 1; }
docker compose stop app
docker compose exec -T db psql -U sackgeld -d postgres -v ON_ERROR_STOP=1 \
  -c "DROP DATABASE IF EXISTS sackgeld WITH (FORCE)" -c "CREATE DATABASE sackgeld OWNER sackgeld"
docker compose exec -T db pg_restore -U sackgeld -d sackgeld --no-owner --exit-on-error < "$DIR/db.dump"
docker run --rm --network none --volumes-from "$APP" -v "$(cd "$DIR" && pwd):/backup:ro" alpine:3 \
  sh -c 'find /data -mindepth 1 -delete && tar -C /data -xf /backup/data.tar && chown -R 65532:65532 /data'
docker compose start app
echo "Waiting for the app to become ready (migrations)..."
i=0
until docker compose exec -T app /usr/local/bin/sackgeld healthcheck >/dev/null 2>&1; do
  i=$((i + 1)); [ "$i" -lt 60 ] || { echo "app did not become ready"; exit 1; }
  sleep 2
done
docker compose exec -T app /usr/local/bin/sackgeld-admin verify-ledger
echo "Restore complete."
