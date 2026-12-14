# Installation and operation

This guide covers a self-hosted installation with Docker Compose using the files in `deploy/`. Architecture
background: [deployment architecture](../architecture/deployment.md). Related runbooks:
[backup and restore](backup-and-restore.md), [monitoring and troubleshooting](monitoring-and-troubleshooting.md),
[security incidents](security-incidents.md).

## Requirements

- A Linux host with Docker Engine and the Compose plugin.
- A **domain name** pointing at the host. Passkeys are bound to a domain: the application refuses to start if
  `SACKGELD_BASE_URL` uses an IP address, and in production it requires `https://` (only `http://localhost` is
  accepted without TLS).
- For the bundled Caddy proxy: ports 80 and 443 reachable from the internet so Caddy can obtain a Let's Encrypt
  certificate. Otherwise use your own reverse proxy with a valid certificate.
- Outbound HTTPS from the app container if you want Web Push (to the browser vendors' push services).

## What runs

`deploy/docker-compose.yml` (project name `sackgeld`) defines:

| Service | Image | Notes |
|---|---|---|
| `db` | `postgres:17-alpine` | volume `db-data`; only on the `internal` network (no outside access) |
| `app` | `${SACKGELD_IMAGE:-sackgeld:0.1.0-beta.1}`, built locally from the repository (`build: ..`) | volume `app-data` mounted at `/data` (attachments); read-only root filesystem, all capabilities dropped, `no-new-privileges`; published on `${SACKGELD_BIND:-127.0.0.1:8080}` |
| `caddy` | `caddy:2-alpine` | only with `--profile caddy`; ports 80/443 (incl. 443/udp); volumes `caddy-data`, `caddy-config` |

The image (`Dockerfile`) is a static Go build on `gcr.io/distroless/static-debian12:nonroot`, running as UID
65532. It contains `sackgeld` (server, default command `serve`) and `sackgeld-admin`. Migrations, templates,
locales and static assets are embedded. The container health check runs `sackgeld healthcheck`, which calls
`/healthz` on the local listener.

## Configuration

Copy the template and edit it:

```bash
cd deploy
cp .env.example .env
```

### Variables read by the application

All variables are read in `internal/platform/config/config.go`. Leading/trailing whitespace is trimmed; an empty
value means "use the default".

| Variable | Default (application) | Meaning |
|---|---|---|
| `SACKGELD_ENV` | `production` | `production` or `development`. Any other value is rejected. Production requires an `https` base URL (except `localhost`) and forbids demo mode. |
| `SACKGELD_LISTEN` | `:8080` | HTTP listen address inside the container. |
| `SACKGELD_BASE_URL` | `http://localhost:8080` | Public URL users open. Defines the WebAuthn relying party ID (host) and the allowed origin (scheme://host[:port]); used for invitation links and cookie security (`Secure` + `__Host-` prefix when `https`). Must be absolute http(s), must not be an IP address. Path, query and fragment are ignored. |
| `SACKGELD_DATABASE_URL` | – (required) | PostgreSQL connection URL. |
| `SACKGELD_DATABASE_URL_FILE` | – | Path to a file containing the database URL (Docker secret). Overrides `SACKGELD_DATABASE_URL` when set. |
| `SACKGELD_DATA_DIR` | `./data` (image: `/data`) | Data directory; attachments are stored in `<dir>/attachments` (created with mode 0700). |
| `SACKGELD_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error`. Unknown values fall back to `info`. |
| `SACKGELD_DEMO_MODE` | `false` | Enables `/demo` sign-in as the fictional demo family. Refused unless `SACKGELD_ENV=development`. |
| `SACKGELD_TRUST_PROXY` | `false` | When `true`, the client IP for rate limiting is taken from the **rightmost** `X-Forwarded-For` entry. Only enable behind a proxy that appends this header, and do not expose the app port directly. |
| `SACKGELD_MAX_UPLOAD_BYTES` | `5242880` (5 MiB) | Maximum upload size; allowed range 1 KiB – 50 MiB. Also bounds every non-GET request body. |
| `SACKGELD_ATTACHMENT_QUOTA_BYTES` | `524288000` (500 MiB) | Attachment storage limit per family. `0` disables the limit. |
| `SACKGELD_SCHEDULER_INTERVAL` | `30s` | Tick of the background loop (allowance scheduler, request expiry, outbox/push). Go duration, at least `1s`. |
| `SACKGELD_PUSH_HOSTS` | built-in list | Comma-separated push-service host suffixes that subscriptions may point to (SSRF protection). Default: `fcm.googleapis.com`, `updates.push.services.mozilla.com`, `push.services.mozilla.com`, `web.push.apple.com`, `push.apple.com`, `notify.windows.com`. Setting it **replaces** the list. |

The Compose file overrides some defaults: `SACKGELD_ENV=production`, `SACKGELD_TRUST_PROXY=true`,
`SACKGELD_LOG_LEVEL=info`, `SACKGELD_DEMO_MODE=false`, `SACKGELD_DATABASE_URL_FILE=/run/secrets/database_url`,
and it **requires** `SACKGELD_BASE_URL` in `.env`. The image sets `SACKGELD_LISTEN=:8080` and
`SACKGELD_DATA_DIR=/data`. `SACKGELD_MAX_UPLOAD_BYTES`, `SACKGELD_ATTACHMENT_QUOTA_BYTES`,
`SACKGELD_SCHEDULER_INTERVAL` and `SACKGELD_PUSH_HOSTS` are not passed through by the Compose file; add them to
the `app` service's `environment:` if you need non-default values.

### Variables used only by Compose / Caddy

| Variable | Default | Meaning |
|---|---|---|
| `SACKGELD_DOMAIN` | `localhost` | Site address in `deploy/Caddyfile` (certificate domain). Must match the host of `SACKGELD_BASE_URL`. |
| `SACKGELD_BIND` | `127.0.0.1:8080` | Host address the app port is published on. Keep it on loopback behind a proxy. |
| `SACKGELD_IMAGE` | `sackgeld:0.1.0-beta.1` | Name/tag of the locally built app image. There is no published image yet. |

## Create the secrets

Database credentials are files, not environment variables (from `deploy/.env.example`):

```bash
cd deploy
mkdir -p secrets && chmod 700 secrets
openssl rand -base64 32 | tr -d '\n' > secrets/db_password
printf 'postgres://sackgeld:%s@db:5432/sackgeld?sslmode=disable' "$(cat secrets/db_password)" > secrets/database_url
chmod 644 secrets/*
```

`docker compose` refuses to start if `secrets/db_password` or `secrets/database_url` is missing. The password is
applied only when the database volume is first initialised; changing the file later does not change the password
of an existing database. Never commit `.env` or `secrets/`.

`sslmode=disable` is used because the database is reachable only on the internal Docker network.

The secret files are mode 644 so the container user (UID 65532) can read them: Compose bind-mounts file
secrets with their host permissions. The `secrets/` directory itself stays at 700, which keeps other host
users out. This layout was verified in the local deployment drill.

## First start

There is no published image yet; build it from the repository first (the Compose file's `build:` section uses
the repository root as context, so keep the full checkout):

```bash
cd deploy
docker compose build app
# Option A: own reverse proxy in front of 127.0.0.1:8080
docker compose up -d
# Option B: bundled Caddy with automatic HTTPS (ports 80/443)
docker compose --profile caddy up -d

docker compose ps
docker compose logs -f app
```

On start the server connects to PostgreSQL, applies pending migrations (guarded by an advisory lock), loads the
locales and starts HTTP plus the background workers. A successful start logs a JSON line with
`"msg":"listening"`, the base URL, version and environment.

## Create the family (setup link)

```bash
docker compose exec app sackgeld-admin setup-link
```

This prints a one-time link `<origin>/setup?token=…`, valid for 24 hours. Treat it as a secret: whoever opens it
first creates a family and becomes its first parent. Open it on the parent's device, enter the family and display
name, create a passkey and store the recovery codes. Each link creates **one** family; run the command again for
each additional family hosted on the same instance.

## HTTPS and passkeys

- Browsers only allow WebAuthn in a secure context: `https://` or `http://localhost`.
- The passkey is bound to the host of `SACKGELD_BASE_URL` (the RP ID). Users must open exactly this host;
  passkeys created for one domain do not work on another. **Changing the domain later makes all existing
  passkeys unusable**; device-key cookies are host-bound as well. Parents can then sign in on the new domain with
  a recovery code and add a new passkey; children's devices need new QR codes.
- On state-changing requests the server compares the browser's `Origin` header (or, if absent,
  `Sec-Fetch-Site`) with the origin of `SACKGELD_BASE_URL`, so the URL users open must match it exactly
  (scheme, host and port). A mismatch results in "forbidden" responses.
- Over HTTPS the server sets `Strict-Transport-Security: max-age=63072000; includeSubDomains`.

## Reverse proxy notes

The included `deploy/Caddyfile`:

```
{$SACKGELD_DOMAIN} {
	encode zstd gzip
	reverse_proxy app:8080
	header -Server
	request_body {
		max_size 8MB
	}
}
```

When using your own proxy (nginx, Traefik, another Caddy):

- Terminate TLS with a valid certificate for the base URL host.
- Pass the original `Host` and `Origin` headers unchanged (Origin is checked on every POST).
- Append the client address to `X-Forwarded-For` and keep `SACKGELD_TRUST_PROXY=true`. The app uses the
  rightmost entry, so the proxy directly in front of the app must be the one that appends it. If the app is ever
  reachable without the proxy, set `SACKGELD_TRUST_PROXY=false`, otherwise clients could spoof their address and
  evade rate limits.
- `X-Forwarded-Proto` is not evaluated; the scheme comes from `SACKGELD_BASE_URL`.
- Allow request bodies of at least `SACKGELD_MAX_UPLOAD_BYTES` + 64 KiB. The Caddy example caps bodies at 8 MB;
  raise `max_size` if you raise the upload limit above roughly 7.9 MiB.
- Do not cache responses at the proxy. Authenticated pages send `Cache-Control: no-store`; the service worker
  (`/sw.js`) is sent with `no-cache`.
- Keep `/healthz` and `/readyz` reachable for your monitoring (they are public and return no user data).

## Updating / upgrading

1. Read the release notes (`CHANGELOG.md`).
2. Take a backup: `./backup.sh` (see [backup and restore](backup-and-restore.md)).
3. Update the checkout to the new release (e.g. `git pull` / `git checkout <tag>`), optionally set a new tag in
   `.env` (`SACKGELD_IMAGE=sackgeld:<version>`), then rebuild and restart:

   ```bash
   docker compose build app
   docker compose up -d             # add --profile caddy if you use it
   docker compose logs -f app       # look for "migration applied" and "listening"
   curl -fsS https://<your-domain>/readyz
   docker compose exec app sackgeld-admin verify-ledger
   ```

Migrations run automatically on start, each in its own transaction under an advisory lock. There are no down
migrations: a binary refuses to start against a database whose schema is newer than itself
(`database schema version N is newer than this application`). To roll back an upgrade, restore the backup taken
before it. The service worker cache is keyed by an asset hash, so clients pick up new static assets after an
upgrade.

Graceful shutdown: on SIGTERM the server stops accepting requests, drains HTTP for up to 20 seconds and stops the
background workers.

## Health endpoints

| Endpoint | Meaning | Response |
|---|---|---|
| `GET /healthz` | Liveness: the process answers HTTP. | `200 {"status":"ok"}` |
| `GET /readyz` | Readiness: database reachable (3 s timeout) **and** schema at the version this binary expects. | `200 {"status":"ready","version":"…"}` or `503 {"status":"unavailable"}` |

Scheduler health is not part of `/readyz`; use `sackgeld-admin scheduler-status`.

## `sackgeld-admin` commands

Run inside the app container (`docker compose exec app sackgeld-admin <command>`); it uses the same environment
as the server and logs to stderr.

| Command | Effect | Exit code |
|---|---|---|
| `migrate` | Apply pending migrations (the server also does this on start). | 0 ok, 1 error |
| `verify-ledger` | Read-only ledger integrity check; prints `ledger OK (N checks passed)` or one `FINDING <check>: <detail>` line per problem. | 0 ok, 1 findings or error |
| `setup-link` | Create a one-time family setup link (valid 24 hours). | 0 ok, 1 error |
| `scheduler-status` | Print `overdue occurrences` (active rules more than 10 minutes past due), `failed (retrying)` and, if any, `oldest overdue since`. | 0 healthy, 1 overdue or failed occurrences exist |
| `demo-seed` | Create a fictional demo family (Anna and Marco, parents; Lina and Noah, children). Only with `SACKGELD_ENV=development`. | 0 ok, 1 error |

Without a command or with an unknown command it prints usage and exits with 2.

The `sackgeld` binary itself accepts `serve` (default), `healthcheck` and `version`.

## Time and time zone

Families are created with time zone `Europe/Zurich` and currency CHF. Time zone data is embedded in the
binaries, so the container's `TZ` does not matter, but the **host clock must be correct** (use NTP): allowance due
times (06:00 local on payday), request expiry and session lifetimes depend on it.

## Demo / evaluation installation

For a local trial without TLS, use `SACKGELD_ENV=development`, `SACKGELD_BASE_URL=http://localhost:8080`, then
`sackgeld-admin demo-seed` and `SACKGELD_DEMO_MODE=true`; open `/demo`. Never enable demo mode on an instance with
real families.
