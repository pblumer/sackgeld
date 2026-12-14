# Database model

PostgreSQL 16+, migrations in `migrations/NNNN_name.sql`, applied by `internal/platform/db.Migrate`
(advisory lock `0x5ac6e1d`, one transaction per migration, `schema_migrations` table, refuses newer schemas).

```mermaid
erDiagram
  families ||--o{ users : has
  families ||--o{ accounts : owns
  families ||--o{ categories : defines
  users ||--o{ child_access : "child / parent"
  users ||--o{ devices : registers
  devices ||--o{ webauthn_credentials : holds
  users ||--o{ sessions : opens
  users ||--o{ recovery_codes : has
  families ||--o{ invitations : issues
  users ||--o{ savings_goals : "child"
  savings_goals ||--|| accounts : "savings pot"
  savings_goals ||--o{ savings_allocation_rules : funds
  users ||--o{ allowance_rules : "child / owner"
  allowance_rules ||--o{ allowance_rule_versions : history
  allowance_rules ||--o{ allowance_occurrences : executes
  ledger_transactions ||--|{ ledger_postings : contains
  accounts ||--o{ ledger_postings : receives
  ledger_transactions }o--o| ledger_transactions : "original_id"
  payment_requests ||--o| reservations : reserves
  accounts ||--o{ reservations : on
  users ||--o{ wishes : wants
  families ||--o{ attachments : stores
  users ||--o{ notifications : receives
  users ||--o{ push_subscriptions : subscribes
  families ||--o{ outbox_events : emits
```

## Tables
| Table | Purpose / notable constraints |
|---|---|
| `app_settings` | instance settings, e.g. VAPID keys |
| `families` | tenant; currency CHECK = CHF; locale de-CH/en |
| `users` | parents and children; random `webauthn_handle`; status active/deactivated; `UNIQUE (id, family_id)` |
| `child_access` | parent ↔ child assignment, `revoked_at` |
| `devices` | passkey or device_key device; `secret_hash` only for device keys; revocation |
| `webauthn_credentials` | credential id + JSON credential per device |
| `sessions` | hashed token, CSRF secret, expiry, revocation |
| `auth_ceremonies` | WebAuthn challenge state, short-lived |
| `recovery_codes` | hashed one-time codes |
| `invitations` | family_setup / parent / device; hashed token, expiry, used/revoked |
| `categories` | built-in key or custom name, icon, archive |
| `savings_goals` | goal definition and state |
| `accounts` | pocket/cash per child (unique), savings per goal, external/adjustment per family; derived balance |
| `allowance_rules` | rule + `next_date`/`next_due_at`, version |
| `allowance_rule_versions` | JSON snapshots per change |
| `allowance_occurrences` | `UNIQUE (rule_id, scheduled_date)`, status executed/failed, attempts |
| `savings_allocation_rules` | fixed (minor units) or percent (basis points) |
| `payment_requests` | request state; `executed ⇔ transaction_id` |
| `reservations` | one per request; active/consumed/released |
| `ledger_transactions`, `ledger_postings` | see [ledger.md](ledger.md) |
| `wishes` | wish list |
| `attachments` | image metadata, random storage key |
| `notifications` | inbox; `UNIQUE (event_id, user_id)` |
| `push_subscriptions` | Web Push endpoints |
| `outbox_events` | durable events with attempts/backoff |
| `audit_events` | append-only audit log (family_id not a FK so records survive anonymised) |
| `rate_limits` | fixed-window counters |

## Deletion behaviour
Rows cascade from `families` (ON DELETE CASCADE). Ledger rows can only be deleted inside the family purge
transaction. No soft deletion except where state is meaningful (`revoked_at`, `status`, `archived_at`).
