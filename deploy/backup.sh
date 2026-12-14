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
docker run --rm --network none --user "$(id -u):$(id -g)" -v sackgeld_app-data:/data:ro -v "$(cd "$DIR" && pwd):/backup" alpine:3 tar -C /data -cf /backup/data.tar .
( cd "$DIR" && sha256sum db.dump data.tar > SHA256SUMS )
echo "Backup written to $DIR"
echo "Verify regularly with: deploy/restore.sh --verify $DIR"
