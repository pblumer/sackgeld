# Monitoring and troubleshooting

For installation details see [installation](installation.md).

## Logs

The server writes structured JSON logs (Go `log/slog`) to stdout:

```bash
docker compose logs -f app
docker compose logs app --since 1h | grep '"level":"ERROR"'
```

Each line has `time`, `level`, `msg` and attributes. Main messages:

| `msg` | Level | Meaning |
|---|---|---|
| `listening` | INFO | started; includes `addr`, `base_url`, `version`, `env`, `demo` |
| `migration applied` | INFO | a schema migration ran (`version`, `name`) |
| `http` | INFO | one line per request: `method`, `path`, `status`, `duration_ms`, `request_id` |
| `allowance scheduler` | INFO / ERROR | `executed` count, or the error of a scheduler run |
| `pocket money occurrence failed` | ERROR | one allowance payment failed (`rule` id, `date`, `error`); it is retried |
| `request expiry` | INFO / ERROR | expired requests count, or error |
| `outbox` / `notification event failed` | ERROR / WARN | notification processing problems |
| `push delivery failed` | WARN | a push service answered with an error (`status`) |
| `cleanup sessions` / `cleanup rate limits` / `cleanup attachments` | ERROR / INFO | hourly cleanup |
| `request failed`, `render`, `panic` | ERROR | internal errors; the user sees a generic error page |
| `shutting down`, `stopped` | INFO | graceful shutdown |

What is deliberately **not** logged: query strings (they can contain invitation or setup tokens), request bodies,
cookies, tokens, passkey data, amounts and names. UUIDs in paths are replaced by `:id`. Static asset requests are
only logged when they fail.

Every response carries an `X-Request-Id` header matching the `request_id` in the log line and the correlation id
in the audit log; ask users for it (browser developer tools) when investigating a specific error.

`sackgeld-admin` logs in plain text to stderr.

Log retention is up to the operator (Docker's logging driver). Configure rotation, e.g. in
`/etc/docker/daemon.json`: `"log-driver": "local"` or `json-file` with `max-size`/`max-file`.

## Health checks

| Check | Command | Healthy |
|---|---|---|
| Liveness | `curl -fsS https://<domain>/healthz` | HTTP 200 |
| Readiness | `curl -fsS https://<domain>/readyz` | HTTP 200, `"status":"ready"` and the expected `version` |
| Container | `docker compose ps` | `app` and `db` are `healthy` |
| Scheduler | `docker compose exec app sackgeld-admin scheduler-status` | exit 0, `overdue occurrences: 0`, `failed (retrying): 0` |
| Ledger | `docker compose exec app sackgeld-admin verify-ledger` | exit 0, `ledger OK (N checks passed)` |

`/readyz` returns 503 when the database is unreachable or the schema version does not match the binary.

`scheduler-status` reports allowance rules that are more than 10 minutes past due and failed occurrences waiting
for retry. Failed payments are retried with growing backoff (2, 4, 8 … minutes, capped at 6 hours); after the
third failure the responsible parents get a notification.

Suggested routine: an external uptime check on `/readyz` every few minutes; a daily cron job running
`scheduler-status` and `verify-ledger` that alerts on a non-zero exit code; a check on free disk space.

```cron
0 7 * * * cd /opt/sackgeld/deploy && docker compose exec -T app sackgeld-admin verify-ledger >/dev/null || echo "Sackgeld ledger check failed" | mail -s sackgeld root
```

## `verify-ledger`

Read-only: it only runs `SELECT` queries and never repairs anything. Checks: `unbalanced_transactions`,
`orphaned_postings`, `invalid_account_references`, `cross_family_postings`, `cross_child_postings`,
`currency_mismatch`, `negative_asset_balances`, `balance_projection_mismatch`,
`duplicate_allowance_occurrences`, `allowance_occurrence_mismatch`, `invalid_reversals`, `excessive_refunds`,
`invalid_reservations`, `over_reserved_accounts`.

Exit code 0 means all checks passed; exit code 1 means findings (one `FINDING <check>: <detail>` line each, the
detail contains internal ids only) or an error. Run it after every upgrade and restore. For findings see
[security incidents › ledger verification failure](security-incidents.md#ledger-verification-failure).

## Common problems

### The app does not start

Check `docker compose logs app`. Configuration errors are printed as `sackgeld: <message>`:

| Message | Fix |
|---|---|
| `SACKGELD_BASE_URL must use a domain name, not an IP address …` | Use a DNS name (or `localhost` for local tests). |
| `production requires an https SACKGELD_BASE_URL …` | Use `https://…`, or `SACKGELD_ENV=development` for local tests. |
| `SACKGELD_DEMO_MODE must not be enabled in production …` | Set `SACKGELD_DEMO_MODE=false`. |
| `SACKGELD_DATABASE_URL is required` / `read SACKGELD_DATABASE_URL_FILE: …` | Create `deploy/secrets/database_url`; make it readable for the container user (UID 65532). |
| `database schema version N is newer than this application …` | An older image runs against a newer database. Use the newer image, or restore the pre-upgrade backup. |
| `migration … failed: …` | Do not edit the database by hand. Keep the logs, restore the pre-upgrade backup if needed and report the issue. |

### Passkey creation or sign-in fails

- **Opened via IP address or plain http**: browsers only allow passkeys on `https://<domain>` or
  `http://localhost`. The server refuses to start with an IP base URL; if users open the site via an IP or
  another hostname anyway, WebAuthn fails.
- **URL differs from `SACKGELD_BASE_URL`** (other host, `www.` prefix, port, http vs https): the passkey is
  bound to the base URL host and POST requests are rejected when the `Origin` does not match. Make users open
  exactly the base URL; redirect other names at the proxy.
- **Domain was changed**: existing passkeys no longer work. Parents sign in with a recovery code and add a new
  passkey; children need a new QR code.
- **JavaScript disabled** or a very old browser: the page shows that JavaScript or passkey support is missing.
- **"Too many attempts"** (HTTP 429): rate limits apply per client IP – setup and invitation pages 30 per minute,
  recovery-code sign-in 5 per 15 minutes. Behind a proxy without `SACKGELD_TRUST_PROXY=true` all users share the
  proxy's IP and hit the limit together.
- **Expired link**: setup links last 24 hours, parent invitations 72 hours, device QR codes 15 minutes; each
  works once. Create a new one.

### Wrong times or allowance not paid at the expected time

- Allowance is due at 06:00 in the family's time zone (`Europe/Zurich`) on payday and is picked up at the next
  scheduler tick (`SACKGELD_SCHEDULER_INTERVAL`, default 30 s). Time zone data is embedded; the container `TZ` is
  irrelevant.
- The **host clock** must be correct. Check with `timedatectl` and enable NTP. A wrong clock shifts allowance,
  request expiry (14 days) and session expiry.
- If the server was down, missed payments are made on the next start with the original date; nothing is paid
  twice.
- Run `sackgeld-admin scheduler-status`. Failed occurrences appear in the log as
  `pocket money occurrence failed` with the reason. Paused or ended rules do not pay; resuming does not pay the
  paused period.
- Log timestamps are normally UTC (the container has no local time zone configured); the UI shows Swiss time.

### Push notifications do not arrive

- The user must enable push **per device** under **Profile › Push notifications**. If it says the browser does
  not support push: on iPhone/iPad Sackgeld must be installed to the home screen and opened from there.
- The browser/OS must allow notifications for the site (and focus/do-not-disturb modes may hide them).
- The app container needs outbound HTTPS to the push services (`fcm.googleapis.com`, `*.push.services.mozilla.com`,
  `*.push.apple.com`, `*.notify.windows.com`). Firewalls or egress proxies can block this. If you set
  `SACKGELD_PUSH_HOSTS`, it replaces the built-in list.
- Look for `push delivery failed` in the logs. Subscriptions that return 404/410 are removed immediately, others
  after 10 failed deliveries; the user then has to enable push again.
- The VAPID key pair is stored in the database. After restoring a database from another instance, existing
  subscriptions stop working; users re-enable push.
- Push is only a hint (no amounts or names); the in-app **Notifications** list is always filled, independent of
  push.

### Uploads fail / disk full

- "The file is too large": the upload exceeds `SACKGELD_MAX_UPLOAD_BYTES` (default 5 MiB) or the proxy's body
  limit (Caddy example: 8 MB).
- "Only JPEG and PNG images are allowed": other formats (HEIC, WebP, PDF) are rejected. Images larger than 40
  megapixels are rejected as well.
- "The family's storage is full": the family reached `SACKGELD_ATTACHMENT_QUOTA_BYTES` (default 500 MiB).
  Delete old receipts or raise the quota.
- **Host disk full**: uploads and also database writes fail with generic errors. Check with
  `df -h` and `docker system df -v` (volumes `sackgeld_db-data`, `sackgeld_app-data`), and the size of
  container logs and local backups. Free space, then check `/readyz` and run `verify-ledger`. Orphaned files
  (uploads not linked to an entry for more than 24 hours) are removed by the hourly cleanup.

### "Forbidden" on every form submission

The `Origin` of the browser does not match `SACKGELD_BASE_URL` (see passkeys above), or the session's CSRF token
is stale (reload the page). Rejected CSRF tokens are recorded as `security.csrf_rejected` in the family's
activity log.
