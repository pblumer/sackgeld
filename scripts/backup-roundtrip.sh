#!/bin/sh
# Backup/restore round trip used in CI: dump the database that holds the demo
# data, restore it into a fresh database and verify the ledger there.
# Requires: SACKGELD_TEST_DATABASE_URL (source), SACKGELD_DATABASE_URL (target),
# pg_dump/pg_restore/psql on PATH and built binaries in ./bin.
# PG_EXEC optionally prefixes the PostgreSQL tools, e.g. "docker exec -i <container>", so that
# client and server versions match (a newer pg_dump writes settings older servers reject).
set -eu
SRC="$SACKGELD_TEST_DATABASE_URL"
DST="$SACKGELD_DATABASE_URL"
ADMIN_URL="$(echo "$DST" | sed 's#/[^/?]*?#/postgres?#')"
DB_NAME="$(echo "$DST" | sed 's#.*/\([^/?]*\)?.*#\1#')"
TMP="$(mktemp -d)"
trap 'rm -f "$TMP/db.dump"; rmdir "$TMP"' EXIT
PGX="${PG_EXEC:-}"
$PGX pg_dump --format=custom --no-owner -d "$SRC" > "$TMP/db.dump"
$PGX psql -q -d "$ADMIN_URL" -c "DROP DATABASE IF EXISTS $DB_NAME" -c "CREATE DATABASE $DB_NAME"
$PGX pg_restore --no-owner --exit-on-error -d "$DST" < "$TMP/db.dump"
./bin/sackgeld-admin verify-ledger
src_sum="$($PGX psql -tA -d "$SRC" -c "SELECT count(*) || ':' || md5(string_agg(id::text || '=' || balance, ',' ORDER BY id)) FROM accounts")"
dst_sum="$($PGX psql -tA -d "$DST" -c "SELECT count(*) || ':' || md5(string_agg(id::text || '=' || balance, ',' ORDER BY id)) FROM accounts")"
[ "$src_sum" = "$dst_sum" ] || { echo "balances differ after restore: $src_sum vs $dst_sum"; exit 1; }
echo "backup/restore round trip OK ($dst_sum)"
