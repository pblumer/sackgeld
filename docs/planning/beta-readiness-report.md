# Beta readiness report — Sackgeld `v0.1.0-beta.1`

Date: 2026-12-14 · Branch: `feat/beta-1` · Status: draft for maintainer review (no tag or release has been published)

## Recommendation: **CONDITIONAL GO**

No known issue in financial correctness or authorization is unresolved. Core deployment, backup and restore
were verified. A real household should use the beta only after the **release conditions** below are met.
If condition 1 cannot be met, the recommendation becomes **NO GO**.

### Release conditions

1. **HTTPS deployment on a real host.**
   - Run the Compose stack with its default networks and the Caddy profile (or an existing TLS proxy) on a
     real domain.
   - Confirm `/readyz`, a passkey setup and the backup drill there.
   - This was not possible on the verification machine because Docker bridge networking is unavailable.
2. **Physical-device smoke test.** Run the [outstanding manual tests](#outstanding-manual-tests) for passkeys,
   PWA installation and Web Push on at least one current iPhone (Safari) and one Android phone (Chrome).
3. **Green CI on the pull request** — *met (PR #1, commit `8f03f02`).* CI on GitHub (lint, staticcheck, govulncheck, tests on PostgreSQL 16
   and 17, backup round trip, Playwright, image build) must pass.
4. **Maintainer review and merge** of the pull request, then the tag `v0.1.0-beta.1`. Both need the
   maintainer's authorization.

## Product scope

Sackgeld is a self-hosted, privacy-focused pocket money and personal finance app for families. It records
money; it never holds or moves real money. Each child has three money places:

- the **pocket money account**, managed by the parents;
- the **cash wallet**;
- **savings pots**, one per goal.

Total wealth is the sum of all three. "Free" money is the pocket account plus cash, minus reservations.
The beta scope is defined in [`docs/product/beta-scope.md`](../product/beta-scope.md).

## Implemented features

| Area | Implemented |
|---|---|
| Families & identity | One-time setup link, passkeys, recovery codes, parent invitations, child profiles, QR/link device onboarding with passkey or device-key fallback, device/session revocation, per-child parent access |
| Ledger | Balanced double-entry postings in Rappen (int64), immutable rows, reversals, (partial) refunds, corrections, opening balances, idempotency keys, row-lock concurrency, `verify-ledger` |
| Pocket money | Weekly, biweekly and monthly rules (month-end safe), multiple parents, durable scheduler with catch-up, pause/modify/end, auto-saving |
| Cash & spending | Payouts, returns, child cash expenses/income, parent purchases, gifts, rewards, deposits, categories, receipt photos, wallet counting (reconciliation) |
| Savings | Goals, contributions and withdrawals, auto-allocation, forecasts, calculator, wish list, goal purchase, archive |
| Requests | Payout, purchase and goal-purchase requests; approve (reserve), reject, cancel, revise, execute, expiry |
| Notifications | In-app inbox; Web Push with generic payloads (no amounts or names) |
| Insights | Child dashboard, parent overview, filters/search, category/income/spending/savings analytics, balance history, CSV/JSON export |
| UX | Mobile-first PWA, offline fallback (read-only, saving blocked), light/dark, de-CH/en, accessibility measures |
| Operations | Distroless image, Compose with secrets, Caddy profile, health endpoints, migrations on start, backup/restore scripts, `sackgeld-admin` |
| API | `/api/v1` JSON API on the same services as the UI, documented in [`api/openapi.yaml`](../../api/openapi.yaml) |

## Architecture overview

Sackgeld is a Go modular monolith: the `sackgeld` server runs the background workers, and `sackgeld-admin`
is the CLI. It uses PostgreSQL only. The UI is server-rendered (`html/template` + HTMX) with a strict CSP:
no inline scripts or styles.

- Business rules live in domain services (`internal/*`), which the web UI and the JSON API share.
- Background work is database-backed: the allowance scheduler, the outbox, request expiry and cleanup.

Details are in the [architecture overview](../architecture/overview.md) and the 19 [ADRs](../adr/README.md).

## Development phase status

| Phase | Status |
|---|---|
| SG0 Product foundation | Done |
| SG1 Family & identity | Done with limitations (physical passkey devices untested) |
| SG2 Financial core | Done |
| SG3 Pocket money automation | Done |
| SG4 Cash & spending | Done |
| SG5 Savings | Done |
| SG6 Family interaction | Done with limitations (real Web Push delivery untested) |
| SG7 Financial insights | Done |
| SG8 Mobile experience | Done with limitations (no physical device / screen reader tests) |
| SG9 Production readiness | Done with limitations (HTTPS/Caddy on a real host unverified) |
| SG10 Beta release | Open — conditions above |

Evidence per phase: [development program](development-program.md).

## Test results (executed 2026-12-14)

| Suite | Result |
|---|---|
| `gofmt`, `go vet`, `staticcheck` 2026.2.2 | clean |
| `govulncheck` | 0 vulnerabilities in called code. One advisory exists in a required module (`golang.org/x/crypto/openpgp`, GO-2026-5932), but that package is not imported. |
| Go unit + integration tests (race detector, real PostgreSQL 18) | **67 passed, 0 failed, 0 skipped** |
| Playwright (Chromium; Pixel 7 + Desktop Chrome projects) | **13 passed**, 1 skipped by design (the single-use setup journey runs on one project only) |
| Backup/restore round trip (`scripts/backup-roundtrip.sh`) | passed (identical per-account balance hash, `verify-ledger` OK) |
| Docker image build + run | passed (53.9 MB, uid 65532, healthcheck exit 0) |

These are automated tests only. Manual and physical-device tests are listed separately below and have
**not** been executed.

Defects the new tests found and fixed during this phase:

- **Invalid money-input `pattern`.** Browsers ignored the input's `pattern` because it was not a valid
  v-flag regex (found by the Playwright console check).
- **Mixed outbox time sources.** The outbox compared a database `now()` default with the injected clock.
  Production was unaffected, but this is now consistent (found by `TestNotificationRecipients`).
- **Session cleanup SQL type error.** It is now covered by `TestBackgroundJobsRun`.
- **IP-address base URLs.** These broke passkeys and are now rejected by config validation.
- **Mobile layout overflow** of the balance split at 390 px.
- **Backup could not read attachments.** The archive step ran as the host user, but attachments are private
  to the app user (found in the drill; the archive is now created as root in a network-less helper and handed
  to the invoking user). Backup and restore scripts no longer hard-code the volume name, and restore waits for
  the app before `verify-ledger`.
- **Input border contrast** was about 1.4:1. It is now ≥ 3:1 in light and dark mode (WCAG 1.4.11).
- **Parents had no permanent link** to the insights page.

## Financial integrity verification

- **Database-enforced invariants:**
  - Balanced transactions are checked at commit.
  - Ledger rows are immutable (triggers).
  - Child asset accounts cannot go negative (CHECK).
  - Account balances are a trigger-maintained projection.
  - Foreign keys are tenant-scoped.
- **Application checks:** amounts must be positive; reservations are respected; idempotency keys are
  required on every financial command (forms and API).
- **Tests:**
  - The reference scenario is checked in the service layer and through HTTP.
  - Concurrent spending never overdraws.
  - Concurrent approval and execution by two parents each succeed exactly once.
  - Idempotent retries (form re-submit ×3 and API `Idempotency-Key`) create no duplicate money.
  - Reversals, refunds and corrections never delete or alter records.
  - The allowance scheduler is idempotent across restarts and DST.
  - Analytics reconcile with the ledger and exclude internal transfers.
  - Savings allocation never creates money (property test).
- **`sackgeld-admin verify-ledger`** (read-only, 14 checks) passed on:
  - the demo database;
  - the database after the e2e run;
  - the restored database in the backup drill;
  - CI runs it on every build.

## Security verification

- **Authorization:**
  - Checked in the application services with a principal loaded per request.
  - HTTP tests cover cross-family access (UI, API, exports, files, HTMX).
  - Sibling and child-vs-parent permissions are tested.
  - Foreign objects return 404, with no data leaking in the response.
- **CSRF and Origin:** invalid, empty or cross-origin requests are rejected, and no money moves. The API
  without a CSRF header is rejected.
- **Authentication:**
  - Passkeys use go-webauthn; there is no custom cryptography.
  - Tokens, device keys and recovery codes are stored hashed only.
  - Recovery codes are single-use and rate-limited.
  - Used and expired invitations are refused.
  - Revoked devices are signed out immediately.
- **Headers:**
  - Strict CSP (`default-src 'self'`, no inline code), `frame-ancestors 'none'`, `nosniff`.
  - Cookies are HttpOnly and SameSite=Lax; in production they use the `__Host-` prefix and are Secure.
- **Uploads:** size-limited, content-sniffed, decoded and re-encoded, metadata stripped, stored privately.
  Other families cannot read them.
- **No SSRF surface.** The server never fetches user URLs, and push endpoints are allow-listed (tested
  against metadata, localhost, IP addresses and suffix tricks).
- **Privacy:** no third-party assets, tracking or CDNs. Children's data is minimal. Push payloads are generic.
- **Not done:** an independent external security review or penetration test. This is recommended before
  wider distribution, but it is not a beta condition.

## Deployment verification

Verified locally on 2026-12-14 with Docker 29.10:

- **Image:** builds and runs as non-root; `sackgeld healthcheck` and `sackgeld version` work.
- **Compose** (`SACKGELD_ENV=production`): Docker secrets are read and the database becomes healthy. The app
  starts with a read-only root filesystem and `cap_drop: ALL`, migrates and becomes healthy. `/readyz`
  responds, security headers are present and `setup-link` works.
- **Backup and restore drill:**
  1. Seed data, then run `deploy/backup.sh` (`pg_dump` custom format, attachments tar, SHA-256 sums).
  2. Run `restore.sh --verify`.
  3. Drop the database to simulate loss, then run `restore.sh`.
  4. Result: per-account balance hash identical, `verify-ledger` OK, app ready.
- **Attachment restore:** a test receipt file was written as the app user, backed up and deleted. After the
  restore it came back with the same content and owner (uid 65532).
- **Limitation:** the verification host cannot create Docker bridge networks. The drill used a host-network
  override that changed only networking. The default network layout and the Caddy/HTTPS profile are
  **not verified** (release condition 1).

## Remaining limitations

- CHF only; one currency per family.
- One application instance is the supported setup (the scheduler and outbox are multi-instance safe, but this
  is not tested at scale). No performance benchmarks are claimed.
- Web Push needs HTTPS and a browser push service. iOS supports it only for installed PWAs (iOS 16.4+).
- The child device-key fallback is weaker than a passkey. It is bound to the browser profile, and a parent
  can revoke it.
- The audit log page shows raw action codes, not translated sentences.
- No admin UI for multiple families on one instance; families are independent tenants created via setup
  links.
- The JSON API deviates from ADR-0017 in some places:
  - `/requests` and `/notifications` return fixed-size lists without `has_more` pagination.
  - Non-financial creations (goals, wishes, rules, requests) take no idempotency key; all money movements do.
  - There is no automated spec-vs-route check in CI yet (it was checked manually: 43 operations match).
  - Financial actions such as `execute` and `close` return the updated object rather than the transaction.

## Outstanding manual tests

These have **not** been executed:

1. Passkey setup and sign-in on iPhone (Safari, iCloud Keychain) and Android (Chrome, Google Password
   Manager); cross-device sign-in via the passkey QR (hybrid).
2. PWA installation on iOS (Add to Home Screen) and Android (install prompt). Check the icons, the maskable
   icon and the standalone display.
3. Web Push on an installed iOS PWA and on Android Chrome. Delivery, generic content and notification click
   navigation.
4. Scanning the child's device QR with a phone camera, and the camera upload of receipt photos.
5. Screen reader pass (VoiceOver iOS, TalkBack Android) and keyboard-only pass on desktop; zoom to 200 %.
6. Offline behaviour on a real phone in airplane mode.
7. Restoring a backup that contains real receipt photos taken on a phone.
8. Deployment on a public host with Caddy and Let's Encrypt.

## Known risks

| Risk | Mitigation |
|---|---|
| Lost devices and lost recovery codes lock a single parent out | Encourage a second parent; recovery codes are shown at setup and can be regenerated; the operator can issue a new setup link only for a new family (documented) |
| Operator misconfiguration (HTTP, wrong base URL) | Config validation refuses non-HTTPS production URLs and IP addresses; docs explain |
| Backups not taken or not tested | Scripts with checksums and a `--verify` mode; the operations guide recommends regular restore drills |
| Browser WebAuthn differences | Established library, virtual-authenticator e2e test; physical tests are release condition 2 |
| Data loss through family deletion | Explicit confirmation flow; export offered first; deletion is the only purge path |

## Release artifacts

| Artifact | Location |
|---|---|
| Source code | repository, branch `feat/beta-1` |
| Version metadata | `internal/web.Version` = `0.1.0-beta.1`, Dockerfile `VERSION` build arg and OCI labels |
| Docker build | `Dockerfile` |
| Compose deployment | `deploy/docker-compose.yml`, `deploy/Caddyfile` |
| Config template | `deploy/.env.example` |
| Migrations | `migrations/` |
| OpenAPI | `api/openapi.yaml` |
| Installation guide | `docs/operations/installation.md` |
| User guide | `docs/user-guide/de/erste-schritte.md`, `docs/user-guide/en/getting-started.md` |
| Security documentation | `SECURITY.md`, `docs/architecture/security-model.md`, `docs/operations/security-incidents.md` |
| Backup & restore guide | `docs/operations/backup-and-restore.md` |
| Release notes | `CHANGELOG.md` |
| Known limitations / acceptance report | this document |

## Beta release checklist

- [x] Mandatory features implemented with automated tests
- [x] Financial invariants enforced in the database and verified
- [x] Authorization and tenant isolation tested over HTTP
- [x] Lint, static analysis and vulnerability scan clean
- [x] Image build, Compose start and backup/restore drill verified locally
- [x] Documentation: architecture, ADRs, operations, user guides (de/en), OpenAPI
- [x] CI green on GitHub (condition 3) — PR #1, commit `8f03f02`: lint, tests on PostgreSQL 16 and 17, backup round trip, Playwright and image build all passed
- [ ] HTTPS deployment on a real host (condition 1)
- [ ] Physical-device smoke tests (condition 2)
- [ ] Maintainer review, merge and tag `v0.1.0-beta.1` (condition 4)
