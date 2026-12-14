#!/bin/sh
# Starts a fresh Sackgeld instance for the end-to-end tests:
# recreates the e2e database, migrates, seeds the demo family and serves on :8095.
set -eu
cd "$(dirname "$0")/../.."
: "${SACKGELD_E2E_DATABASE_URL:?set SACKGELD_E2E_DATABASE_URL (database is dropped and recreated)}"
DB_URL="$(echo "$SACKGELD_E2E_DATABASE_URL" | sed 's#/[^/?]*?#/sackgeld_e2e?#')"
ADMIN_URL="$(echo "$SACKGELD_E2E_DATABASE_URL" | sed 's#/[^/?]*?#/postgres?#')"
psql -q -d "$ADMIN_URL" -c "DROP DATABASE IF EXISTS sackgeld_e2e WITH (FORCE)" -c "CREATE DATABASE sackgeld_e2e" 2>/dev/null
export SACKGELD_ENV=development SACKGELD_DATABASE_URL="$DB_URL" SACKGELD_BASE_URL=http://localhost:8095 \
  SACKGELD_LISTEN=127.0.0.1:8095 SACKGELD_DEMO_MODE=true SACKGELD_DATA_DIR="$(mktemp -d)" SACKGELD_SCHEDULER_INTERVAL=2s
./bin/sackgeld-admin migrate >/dev/null
./bin/sackgeld-admin demo-seed >/dev/null
./bin/sackgeld-admin setup-link | tail -1 > tests/e2e/.setup-link
exec ./bin/sackgeld serve
