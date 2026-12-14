# Architecture overview

Sackgeld is a Go modular monolith backed by PostgreSQL, delivering a server-rendered, installable PWA and a
versioned JSON API. Decisions: [ADR index](../adr/README.md).

## System context

```mermaid
flowchart LR
  child([Child<br/>smartphone PWA])
  parent([Parents<br/>phone / desktop])
  operator([Operator])
  subgraph host[Self-hosted server]
    proxy[Reverse proxy<br/>HTTPS, e.g. Caddy]
    app[Sackgeld application]
    pg[(PostgreSQL)]
    files[(Data volume<br/>attachments)]
  end
  push[Browser push services<br/>Apple / Google / Mozilla]
  child -- HTTPS --> proxy
  parent -- HTTPS --> proxy
  proxy --> app
  app --> pg
  app --> files
  app -. encrypted Web Push, optional .-> push
  operator -- sackgeld-admin, backups --> app
```

No other external systems are contacted: no banks, analytics, CDNs, AI or e-mail services.

## Containers

```mermaid
flowchart TB
  subgraph app[sackgeld process]
    http[HTTP server<br/>net/http + middleware]
    web[internal/web<br/>HTML + HTMX handlers]
    api[internal/api<br/>/api/v1 JSON]
    svc[Application services<br/>domain modules]
    workers[Background workers<br/>allowance scheduler, outbox,<br/>request expiry, cleanup]
  end
  admin[sackgeld-admin CLI]
  pg[(PostgreSQL 16+)]
  fs[(SACKGELD_DATA_DIR)]
  http --> web --> svc
  http --> api --> svc
  workers --> svc
  svc --> pg
  svc --> fs
  admin --> pg
```

## Components (domain modules)

```mermaid
flowchart LR
  web & api --> family & identity & cash & spending & savings & requests & allowance & analytics & exports & attachments & notifications & categories
  identity --> authz
  cash & spending & savings & requests & allowance --> ledger
  allowance --> savings
  requests --> savings
  cash & spending & savings & requests & allowance & family --> audit
  cash & spending & savings & requests & allowance --> notifications
  ledger --> money
  analytics & exports --> ledger
  subgraph platform
    db[platform/db] 
    clock[platform/clock]
    ids[platform/ids]
  end
```

| Module | Responsibility |
|---|---|
| `money` | int64 minor units, parse/format, overflow-safe arithmetic, percent (floor) |
| `ledger` | account provisioning, `Post` (locks, funds/reservation checks, idempotency), reversal, refund, balances, listing, verification |
| `allowance` | calendar schedules, rule CRUD with versions, durable scheduler, health |
| `cash` | payout, return, cash expense/income, reconciliation |
| `spending` | credits, opening balance, purchases, refunds, reversals, corrections |
| `savings` | goals and pots, contributions, auto allocations, forecast, simulator, wishes |
| `requests` | request state machine, reservations, execution, expiry |
| `family` | families, members, children, access assignments, preferences, purge |
| `identity` | principal loading, passkeys, device keys, sessions, invitations, recovery |
| `authz` | principal and policy table |
| `notifications` | outbox enqueue, worker, inbox, Web Push |
| `attachments` | image validation/re-encoding, private storage, authorized access |
| `analytics`, `exports` | ledger-derived read models, CSV/JSON |
| `audit` | audit event recording |
| `categories` | default and family categories |

Rules: modules communicate through exported functions; cross-module atomic operations share a `pgx.Tx`;
HTTP layers contain no business rules; time comes from an injected `clock.Clock`.

## Request flow (financial command)

```mermaid
sequenceDiagram
  participant B as Browser (HTMX form)
  participant H as Handler
  participant S as Service (e.g. cash.Expense)
  participant L as ledger.Post
  participant DB as PostgreSQL
  B->>H: POST + CSRF token + idempotency key
  H->>H: session -> Principal (loaded from DB)
  H->>S: Expense(principal, entry)
  S->>S: authz.Require(RecordCashOwn, child)
  S->>DB: BEGIN
  S->>L: Post(tx, request)
  L->>DB: SELECT accounts FOR UPDATE (ordered)
  L->>DB: idempotency lookup, funds + reservations check
  L->>DB: INSERT transaction + 2 postings (trigger updates balance projection)
  S->>DB: INSERT audit_event, outbox_event
  S->>DB: COMMIT (deferred balance check)
  H-->>B: updated partial / redirect
```

## Dependencies

| Dependency | Purpose |
|---|---|
| `github.com/jackc/pgx/v5` | PostgreSQL driver, pool, types |
| `github.com/go-webauthn/webauthn` | WebAuthn/passkey ceremonies |
| `rsc.io/qr` | QR code generation for device onboarding |
| `github.com/SherClockHolmes/webpush-go` | Web Push (VAPID, payload encryption) |
| `golang.org/x/crypto`, `golang.org/x/text` | transitive / helpers |
| HTMX (vendored JS, pinned version) | partial page updates |
| Playwright (dev only) | end-to-end tests |

## Scaling boundaries
Supported: one application instance with one PostgreSQL for a household or a small number of families.
Scheduler and outbox are safe with several instances (SKIP LOCKED), but horizontal scaling is not a beta goal.
No benchmark figures are claimed.
