# Sackgeld development program (SG0–SG10)

Canonical status of the beta program for `v0.1.0-beta.1`. Each phase lists objective, deliverables,
dependencies, acceptance criteria, status, **evidence** and known limitations.

Status values: **Done** (implemented, tested, documented) · **Done with limitations** (acceptance met;
limitations listed) · **Open**.

Evidence was recorded on 2026-12-14 on branch `feat/beta-1` with Go 1.27.5 and PostgreSQL 18
(CI runs PostgreSQL 16 and 17). Commands:

```sh
make check                                   # gofmt, go vet, staticcheck
SACKGELD_TEST_DATABASE_URL=… make test-integration   # unit + integration, race detector
make e2e                                     # Playwright (Chromium, mobile + desktop)
scripts/backup-roundtrip.sh                  # dump → restore → verify-ledger → compare balances
```

Results of that run: **67 Go tests passed, 0 failed, 0 skipped** (race detector on, real PostgreSQL);
**13 Playwright tests passed**, 1 intentionally skipped (the single-use setup journey runs on desktop only);
`staticcheck` clean; `govulncheck`: 0 vulnerabilities reachable from Sackgeld code;
`sackgeld-admin verify-ledger`: `ledger OK (14 checks passed)` on the demo database, the e2e database
after the Playwright run, and the restored database.

Tests on **physical devices have not been executed** (see [beta readiness report](beta-readiness-report.md#outstanding-manual-tests)).

---

## SG0 – Product Foundation · Done

- **Objective:** guidance for consistent implementation.
- **Deliverables:** README (en/de), product docs (`docs/product/`), architecture baseline
  (`docs/architecture/`), 19 ADRs (`docs/adr/`), `AGENTS.md`, this program, CI (`.github/workflows/ci.yml`),
  design system (`web/static/css/app.css`, `docs/design/`).
- **Dependencies:** none.
- **Acceptance:** repository provides sufficient guidance — met.
- **Evidence:** files above; CI workflow with pinned action SHAs.
- **Limitations:** CI has not yet run on GitHub at the time of writing (first run happens on the pull request).

## SG1 – Family and Identity · Done with limitations

- **Objective:** a parent creates a family, registers a child, invites another parent and accesses the app
  securely from several devices.
- **Deliverables:** one-time setup link (`sackgeld-admin setup-link`), passkeys (go-webauthn), recovery codes
  (single use, hashed), parent invitations, child profiles, child device onboarding by QR/link with passkey or
  device-key fallback, device and session management and revocation, `authz` policy, family-scoped queries.
- **Dependencies:** SG0.
- **Acceptance:** met in automated tests.
- **Evidence:**
  - `tests/e2e/specs/onboarding.spec.mjs` covers the full journey with a virtual CTAP2 authenticator: setup
    with a passkey, recovery codes shown, the setup link refused on reuse, adding a child, creating the device
    QR, the child joining on a mobile context via the device key, sign-out, passkey sign-in, and recovery-code
    sign-in.
  - `TestWebCrossFamilyIsolation`, `TestWebSiblingAndChildPermissions`, `TestWebCSRFAndOrigin`,
    `TestWebDeviceRevocationAndInvitationReplay`, `TestWebRecoveryCodesAndRateLimit` (`tests/integration/web_test.go`).
  - `TestPolicies` (`internal/authz`).
- **Limitations:**
  - Passkeys have not been tested on physical iOS or Android devices, or with cross-device (hybrid) QR sign-in.
  - Second-parent onboarding has unit and integration coverage but no Playwright journey.

## SG2 – Financial Core · Done

- **Objective:** a correct, auditable double-entry ledger.
- **Deliverables:** accounts, balanced transactions (two postings, DB-enforced), integer minor units,
  opening balances, deposits, reversals, refunds, corrections (reversal + replacement), immutability triggers,
  idempotency keys, row-lock concurrency control, `sackgeld-admin verify-ledger` (read-only, 14 checks).
- **Acceptance:** reference scenarios pass; concurrent transactions cannot produce wrong or negative balances.
- **Evidence:**
  - `TestReferenceScenario`, `TestConcurrentSpendingNeverOverdraws`, `TestIdempotency`,
    `TestLedgerImmutableAndBalanced`, `TestReversalRefundCorrection` and `TestChildCannotOverdraw`
    (`tests/integration/ledger_test.go`).
  - `TestWebEndToEndMoneyFlow` repeats the reference scenario through HTTP forms.
  - `FuzzParse` and `TestArithmeticOverflow` (`internal/money`).
- **Limitations:** CHF only (multi-currency is out of beta scope).

## SG3 – Pocket Money Automation · Done

- **Deliverables:** weekly, biweekly and monthly rules (including month-end), several contributing parents,
  a durable database-backed scheduler (SKIP LOCKED, idempotent occurrences), catch-up after downtime, rule
  history (pause, modify, end), next-payment calculation, auto-savings on allowance.
- **Acceptance:** credited without an active session; restarts and retries do not duplicate payments.
- **Evidence:**
  - `TestAllowanceRecoveryAndIdempotency`, `TestAllowanceTwoParents`, `TestAllowancePauseModifyEnd`,
    `TestAllowanceAutoSavings` and `TestAllowanceDSTWeek` (integration).
  - Schedule property and DST unit tests (`internal/allowance`).
  - Demo seed catches up three weeks of missed payments, and `sackgeld-admin scheduler-status` reports
    0 overdue.

## SG4 – Cash and Spending · Done

- **Deliverables:** cash wallet, payouts and returns, cash expenses and income, parent purchases, gifts,
  refunds, categories (default and family), receipt attachments (sniffed, re-encoded, metadata stripped,
  private storage), wallet reconciliation with a separate adjustment account, history with filters.
- **Acceptance:** pocket money → cash → purchase lifecycle works — met.
- **Evidence:**
  - `TestCashReconciliation`, `TestReferenceScenario` and `TestWebEndToEndMoneyFlow`.
  - `TestWebAttachmentsValidationAndIsolation` (invalid file rejected, foreign family gets 404).
  - `internal/attachments` sanitisation tests.
  - Playwright: a cash expense lowers total wealth by exactly the amount, and overspending is refused.

## SG5 – Savings · Done

- **Deliverables:** goals and savings pots, manual contributions and withdrawals, automatic allocation
  (allowance), forecasts, savings calculator (HTMX live), wish list (convert to goal), goal purchase,
  pause, resume and archive.
- **Acceptance:** allocations preserve total wealth; several goals per child — met.
- **Evidence:** `TestSavingsGoalLifecycle`, `TestAllowanceAutoSavings`, `TestComputeAllocationsProperty`
  (allocations never create money), `TestForecast`, `TestSimulate`, `TestGoalPurchaseRequest`.

## SG6 – Family Interaction · Done with limitations

- **Deliverables:** payout, purchase and goal-purchase requests; approval with reservation; reject, cancel,
  revise, execute; expiry; in-app inbox; Web Push (VAPID, generic payload without amounts or names, endpoint
  allow-list against SSRF).
- **Acceptance:** several parents act on the same request without duplicate execution — met.
- **Evidence:**
  - `TestRequestLifecycleAndReservation` (concurrent approval and execution by two parents each succeed exactly once),
    `TestRequestRejectCancelExpireRevise` and `TestNotificationRecipients` (assigned parents only, never the
    actor or another family, outbox reprocessing does not duplicate).
  - `TestValidEndpointPreventsSSRF`.
  - Playwright: child request → parent approves → executes.
- **Limitations:** Web Push delivery to real browser push services has not been verified (needs physical
  devices and HTTPS).

## SG7 – Financial Insights · Done

- **Deliverables:** child dashboard, parent overview, transaction search and filters, categories, income,
  spending and savings analytics, balance history (server-rendered SVG), CSV and JSON export.
- **Acceptance:** analytics reconcile with the ledger; internal transfers are never income or expense — met.
- **Evidence:** `TestAnalyticsReconcile`, `TestResolvePeriod`, export cross-family test in
  `TestWebCrossFamilyIsolation`, page render checks in `TestWebEndToEndMoneyFlow`.

## SG8 – Mobile Experience · Done with limitations

- **Deliverables:** mobile-first layouts (bottom navigation, side rail ≥ 960 px), manifest, service worker
  (precache static assets and the offline page only; never caches financial data and never intercepts
  POST), icons including maskable, install guidance, light and dark mode, de-CH and en (747 keys, no ß),
  accessibility measures (labels, skip link, focus styles, forced colours, text next to icons).
- **Acceptance:** usable in mobile browsers and installable as a PWA.
- **Evidence:**
  - Playwright runs every navigation page on a Pixel 7 profile without console errors, CSP violations or
    horizontal overflow, and checks the offline banner, disabled saving and offline page.
  - `TestLocalesAreComplete` and `TestTemplateKeysExist`.
  - Screenshots reviewed (390 px light and dark, 1280 px desktop).
  - The e2e suite found and fixed an invalid input `pattern` (v-flag regex).
- **Limitations:**
  - PWA installation has not been tested on physical iOS or Android devices.
  - No screen-reader or automated axe audit has been run yet.

## SG9 – Production Readiness · Done with limitations

- **Deliverables:**
  - Distroless non-root image with healthcheck.
  - Compose deployment with Docker secrets, read-only root filesystem, `cap_drop: ALL` and an optional Caddy
    profile.
  - Config validation (production refuses demo mode, IP base URLs and non-HTTPS URLs).
  - Migrations on start; `/healthz` and `/readyz`.
  - JSON logging without secrets.
  - Backup and restore scripts with checksums.
  - Security and dependency review (govulncheck).
  - Operational documentation (`docs/operations/`).
- **Acceptance:** fresh installation deployable with the docs; backup and restore verified.
- **Evidence (2026-12-14, local Docker 29.10):**
  - Image builds (53.9 MB) and runs as uid 65532.
  - `docker compose up` with `SACKGELD_ENV=production`: the database becomes healthy, the app becomes healthy
    via `sackgeld healthcheck`, `/readyz` responds, CSP and frame headers are present, and `setup-link` works.
  - Backup drill:
    1. Seed data, then run `backup.sh` (database dump plus attachments tarball, SHA-256).
    2. Run `restore.sh --verify`.
    3. Drop the database (simulated loss), then run `restore.sh`.
    4. Per-account balance hash identical to before, `verify-ledger` OK, app ready.
  - A test attachment was restored with its content and owner intact.
  - The drill found and fixed an attachment-permission bug in `backup.sh`.
  - CI repeats a dump/restore round trip on every run.
- **Limitations:**
  - On the verification host bridge networking is unavailable, so the drill used a host-network override
    (only networking differed). The default Compose networks and the Caddy/HTTPS profile have not been
    verified on a real server.

## SG10 – Beta Release · Open (release conditions pending)

- **Deliverables:**
  - Regression run (above).
  - [Beta readiness report](beta-readiness-report.md) including known limitations.
  - Release notes (`CHANGELOG.md`); version metadata (`0.1.0-beta.1` in the binary and image labels).
  - Deployment and user docs; release artifacts (source, Dockerfile, Compose, `.env.example`, migrations,
    `api/openapi.yaml`).
- **Acceptance:** all mandatory requirements fulfilled or explicitly listed as blockers. See the readiness
  report: **CONDITIONAL GO** with named release conditions. No tag or release has been published; that
  requires the maintainer's authorization.
