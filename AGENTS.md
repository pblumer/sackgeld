# AGENTS.md — Rules for coding agents and contributors

These rules are **mandatory** for every human contributor and every coding agent working on Sackgeld.
The binding product mandate is [`docs/prompts/sackgeld-beta-master-prompt.md`](docs/prompts/sackgeld-beta-master-prompt.md);
accepted architecture decisions are in [`docs/adr/`](docs/adr/README.md).

## Non-negotiable rules

- **Financial integrity must never be compromised.**
- **No change may silently alter or delete committed monetary records.**
- **No financial operation may bypass authorization.**
- **No cross-family access is permitted.**
- **No dependency may be introduced without a clear purpose.**
- **No feature is complete without appropriate tests.**
- **Do not disable failing tests merely to obtain a successful build.**
- **Do not weaken security controls for convenience.**
- **Update AGENTS.md when accepted architectural decisions require it.**

## 1. Product mission

Sackgeld is a privacy-focused, family-managed pocket money and personal finance application for children
and teenagers ("Dein Geld. Deine Ziele. Deine Zukunft."). It records money that parents manage on behalf of
a child (pocket money account), physical cash (cash wallet) and savings pots. It never holds, transfers or
processes real money. Priorities, in order: financial integrity, security and privacy, child usability,
parent usability, maintainability, operational simplicity, visual quality, performance.

## 2. Architecture

- Go modular monolith (ADR-0002, ADR-0004). Binaries: `cmd/sackgeld` (HTTP server + background workers) and
  `cmd/sackgeld-admin` (migrate, verify-ledger, setup-link, demo-seed).
- PostgreSQL 16+ is the only supported database (ADR-0005). SQL is hand-written and parameterized (pgx v5).
  Schema changes only through new numbered files in `migrations/`; never edit an applied migration.
- Server-rendered `html/template` + HTMX + minimal JavaScript; installable PWA (ADR-0003, ADR-0018).
- JSON API under `/api/v1` uses the **same application services** as the web UI (ADR-0017). Business rules
  never live only in HTTP handlers, templates or JavaScript.
- Background work (allowance scheduler, outbox, request expiry, cleanup) is database-backed. No Redis, Kafka,
  RabbitMQ or in-memory-only scheduling state (ADR-0011, ADR-0012).

## 3. Domain boundaries

| Package | Responsibility |
|---|---|
| `internal/money` | Amounts as int64 minor units, parsing, formatting, overflow-safe arithmetic |
| `internal/ledger` | Accounts, balanced transactions, postings, reversals, refunds, balances, verification |
| `internal/allowance` | Recurring pocket money rules, calendar schedules, durable scheduler |
| `internal/cash` | Cash payouts/returns, cash expenses/income, wallet reconciliation |
| `internal/spending` | Deposits, gifts, rewards, opening balances, purchases, refunds, corrections |
| `internal/savings` | Goals, savings pots, contributions, automatic allocation, forecasts, calculator, wishes |
| `internal/requests` | Payout/purchase requests, approvals, reservations, execution, expiry |
| `internal/categories` | Default and family categories |
| `internal/family` | Families, members, child profiles, child access assignments, family deletion |
| `internal/identity` | Users, passkeys, device keys, sessions, invitations, recovery codes |
| `internal/authz` | Principal and authorization policy |
| `internal/notifications` | Outbox, in-app inbox, Web Push |
| `internal/attachments` | Receipt/goal images: validation, re-encoding, private storage |
| `internal/analytics`, `internal/exports` | Read models derived from the ledger, CSV/JSON export |
| `internal/audit` | Audit events |
| `internal/platform/*` | Config, DB, clock, ids, HTTP middleware, logging |
| `internal/web`, `internal/api` | HTTP adapters only |

Modules call each other through exported Go functions/services. Cross-module atomic operations share a
`pgx.Tx` passed explicitly. Do not add generic abstractions without a demonstrated need.

## 4. Financial invariants

1. Money is `money.Amount` (int64 minor units, Rappen). **Never** use floating point for money.
2. Every ledger transaction moves a positive amount from a source to a destination account and is stored as
   two postings that sum to zero; the database rejects unbalanced transactions at commit.
3. Ledger rows are immutable (database triggers). Corrections are compensating transactions
   (reversal, refund, reversal + replacement). Only the explicit, authorized whole-family purge may delete.
4. `accounts.balance` is a derived projection maintained by trigger; it must never be updated directly.
   Child asset accounts (pocket, cash, savings) can never become negative (DB CHECK + application check).
5. Reserved money (approved requests) must not be used by unrelated operations.
6. Every financial command carries an idempotency key; retries must not duplicate money movements.
7. Every transaction records currency, effective date, creation time, actor or system origin.
8. Total wealth = pocket + cash + savings. Internal transfers (cash payouts, savings contributions) are never
   income or expense. Reconciliation adjustments are shown separately.
9. Concurrency is handled with database row locks inside transactions — never with process-local mutexes,
   frontend validation or caches.
10. `sackgeld-admin verify-ledger` must stay read-only and must pass on every test database.

## 5. Security requirements

- Authorization is checked **server-side in the application service** using an `authz.Principal` loaded from
  the database per request. Every query is scoped by the principal's family (and child where applicable);
  never trust a client-supplied family id. Unauthorized access to foreign objects returns "not found".
- Passkeys (WebAuthn) via an established library; no custom cryptography. Secrets (session tokens,
  invitation tokens, device keys, recovery codes) are high-entropy random values stored only as hashes.
- Cookies: HttpOnly, Secure (HTTPS), SameSite=Lax, `__Host-` prefix in production. CSRF tokens on every
  state-changing request plus Origin checks. Rate limits on authentication endpoints.
- Security headers incl. a strict Content Security Policy (no inline scripts, no external origins).
- Never log secrets, tokens, full request bodies or unnecessary child data. Never expose internal errors.
- Uploads: size-limited, content sniffed, decoded and re-encoded, stored privately with random names.
- The server never fetches user-supplied URLs (no SSRF surface).

## 6. Privacy requirements

- Data minimization: no email, phone, birth date, address, school or legal name for children.
- No third-party tracking, analytics, advertising, external AI or CDNs. All assets are self-hosted.
- Push payloads carry no amounts or names. Notifications are never the source of financial truth.
- Export (CSV/JSON) and full family deletion must keep working.

## 7. Coding standards

- `gofmt`, `go vet` and `staticcheck` clean. Idiomatic Go: small packages, explicit errors, context
  propagation, no global mutable state, bounded goroutines and queries, graceful shutdown.
- Inject `clock.Clock` for anything time dependent.
- All user-visible strings go through the i18n catalogue (`web/locales/de-CH.json`, `web/locales/en.json`).
  German: Swiss conventions (ä/ö/ü, never ß, `’` as thousands separator).
- Templates rely on `html/template` auto-escaping; never construct HTML with string concatenation.
- Accessibility: WCAG 2.2 AA target, labels for every input, text alongside icons, no colour-only meaning.

## 8. Dependency policy

Prefer the standard library. Each direct dependency must be documented with its purpose in
`docs/architecture/overview.md#dependencies`, be actively maintained, have a compatible license and be pinned
in `go.mod`/`go.sum` (or `package-lock.json` for test tooling). Run `govulncheck` before adding one.

## 9. Testing requirements

- Unit tests for domain logic (table-driven; property/fuzz tests where useful).
- Integration tests against a **real PostgreSQL** (`SACKGELD_TEST_DATABASE_URL`) for anything financial,
  authorization- or concurrency-related. Mocked persistence is never sufficient for financial correctness.
- Security tests for every new endpoint: cross-family, sibling, child-vs-parent permissions, CSRF.
- End-to-end tests (Playwright) for user journeys, including mobile viewports.
- Record actual results; never fabricate them.

## 10. Documentation requirements

Documentation is part of the product. Update the relevant files in `docs/` with every change:
product requirements, architecture, operations, user guide (German and English) and the development program
(`docs/planning/development-program.md`) with evidence. Diagrams must match the implementation.

## 11. ADR policy

Architecturally significant decisions are recorded as ADRs in `docs/adr/` (`ADR-NNNN-title.md`, see the
template in `docs/adr/README.md`). Accepted ADRs are binding until superseded by a new ADR. Do not change
architectural direction silently.

## 12. Git workflow

- `main` is protected; work on feature branches (`feat/…`, `fix/…`, `docs/…`) and open pull requests.
- Never rewrite published history, never force-push, never merge without authorization.
- Commits are small and descriptive; CI must be green before review. Do not commit secrets or `.env` files.

## 13. Definition of Done

A feature is done only when: the requirement is implemented; domain behaviour is correct; authorization is
enforced; financial invariants are preserved; error handling is appropriate; automated tests exist and pass;
the UI is integrated; localization (de-CH, en) exists; documentation is updated; ADRs are respected; no
security regression is introduced; and acceptance evidence is recorded in the development program.
A compiling build, a mockup, a placeholder or documentation of unimplemented functionality is **not** done.
