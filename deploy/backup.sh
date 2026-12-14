#!/bin/sh
# Consistent backup of the Sackgeld database and attachments.
# Usage: deploy/backup.sh [target-dir]   (run from the deploy/ directory)
set -eu
TARGET="${1:-./backups}"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
DIR="$TARGET/sackgeld-$STAMP"
mkdir -p "$DIR"
chmod 700 "$TARGET" "$DIR"
echo "Dumping database..."
docker compose exec -T db pg_dump -U sackgeld -d sackgeld --format=custom --no-owner > "$DIR/db.dump"
echo "Archiving attachments..."
APP="$(docker compose ps -aq app)"
[ -n "$APP" ] || { echo "app container not found (run from the deploy directory)"; exit 1; }
# --volumes-from uses the volumes of this Compose project, whatever its name.
# Attachments are private to the app user (uid 65532): archive as root in a throwaway
# container without network, then hand the archive to the invoking user.
docker run --rm --network none --volumes-from "$APP:ro" -v "$(cd "$DIR" && pwd):/backup" alpine:3 \
  sh -c "tar -C /data -cf /backup/data.tar . && chown $(id -u):$(id -g) /backup/data.tar && chmod 600 /backup/data.tar"
( cd "$DIR" && sha256sum db.dump data.tar > SHA256SUMS )
echo "Backup written to $DIR"
echo "Verify regularly with: deploy/restore.sh --verify $DIR"
