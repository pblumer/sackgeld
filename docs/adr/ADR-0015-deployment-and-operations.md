# ADR-0015: Deployment and operations

- Status: Accepted
- Date: 2026-12-14

## Context
Operators are individuals self-hosting on a small server or NAS.

## Decision
- Multi-stage Dockerfile; runtime on a distroless `nonroot` image containing `sackgeld` and
  `sackgeld-admin`. Health check via `sackgeld healthcheck`.
- `docker compose` with `postgres:16`, the app and optionally Caddy for automatic HTTPS. Persistent volumes
  for the database and the data directory (attachments).
- Configuration via environment: `SACKGELD_DATABASE_URL`, `SACKGELD_BASE_URL`, `SACKGELD_DATA_DIR`,
  `SACKGELD_LISTEN`, `SACKGELD_ENV` (`production`/`development`), `SACKGELD_DEMO_MODE`,
  `SACKGELD_LOG_LEVEL`, `SACKGELD_MAX_UPLOAD_BYTES`. Secrets via env files / Docker secrets, never in git.
- Migrations run automatically at startup (advisory lock) or explicitly via `sackgeld-admin migrate`.
- `/healthz` (liveness) and `/readyz` (database reachable, schema current) without sensitive details.
- Structured JSON logs (`log/slog`); graceful shutdown (HTTP drain, workers stop between jobs).
- Backup: `deploy/backup.sh` (pg_dump custom format + data directory tar); restore: `deploy/restore.sh`
  into a fresh deployment. Demo mode is refused when `SACKGELD_ENV=production`.

## Considered alternatives
- Kubernetes/Helm (not mandatory; may be contributed later), bare-metal packages.

## Rationale
Docker Compose is the lowest common denominator for self-hosting.

## Consequences
HTTPS termination is the operator's responsibility (Caddy example provided).

## Risks
Unprotected backups leak data; backup guide requires encryption and access control.

## Related decisions
ADR-0005, ADR-0010.
