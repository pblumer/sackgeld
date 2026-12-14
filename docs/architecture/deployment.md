# Deployment architecture

```mermaid
flowchart LR
  internet((Internet / LAN)) --> caddy[caddy<br/>:443 TLS]
  caddy --> app[sackgeld<br/>:8080 nonroot]
  app --> db[(postgres:17-alpine<br/>volume db-data)]
  app --> data[(volume app-data<br/>attachments)]
```

- **Image**: multi-stage build (Go builder → distroless `static:nonroot`), contains `sackgeld` and
  `sackgeld-admin`, embedded migrations, templates, locales and static assets. Health check:
  `sackgeld healthcheck` (calls `/healthz`).
- **Compose**: `deploy/docker-compose.yml` with services `db`, `app`, optional `caddy` (profile). Volumes for
  database and data directory.
- **Configuration** (environment): `SACKGELD_BASE_URL` (public https URL with a domain name; defines the
  WebAuthn RP ID and origin), `SACKGELD_DATABASE_URL` or `SACKGELD_DATABASE_URL_FILE`, `SACKGELD_DATA_DIR`,
  `SACKGELD_LISTEN`, `SACKGELD_ENV`, `SACKGELD_DEMO_MODE`, `SACKGELD_TRUST_PROXY`, `SACKGELD_LOG_LEVEL`,
  `SACKGELD_MAX_UPLOAD_BYTES`, `SACKGELD_ATTACHMENT_QUOTA_BYTES`, `SACKGELD_SCHEDULER_INTERVAL`,
  `SACKGELD_PUSH_HOSTS`. The full table is in [installation](../operations/installation.md). Compose passes
  the database URL and password as Docker secret files (`deploy/secrets/`), never through `.env`.
- **Startup**: connect DB → migrate (advisory lock) → ensure VAPID keys → start HTTP + workers.
- **Health**: `/healthz` liveness (process up), `/readyz` readiness (DB reachable, schema up to date).
- **Shutdown**: SIGTERM → stop accepting, drain HTTP (timeout), stop workers, close pool.
- **HTTPS** is required in production (passkeys, Secure cookies). The Caddy example obtains certificates
  automatically; any reverse proxy that preserves `Host` works. With `SACKGELD_TRUST_PROXY=true` the client IP for rate limits is
  taken from `X-Forwarded-For`; state-changing requests are checked against the origin of `SACKGELD_BASE_URL`.
- **Demo mode** requires `SACKGELD_DEMO_MODE=true` and is refused when `SACKGELD_ENV=production`.

Operational procedures: `docs/operations/`.
