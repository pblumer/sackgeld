# Financial ledger

Implementation: `internal/ledger`, schema in `migrations/0001_init.sql`. Decision: ADR-0006/0007/0008.

## Structure
- `ledger_transactions`: header with type, classification, currency, `amount > 0`, effective date,
  `created_at`, `actor_id` + `origin` (`user`/`system`), `entered_by_child`, description, notes, category,
  `source_account_id`, `dest_account_id`, savings goal, request, `original_id`, allowance occurrence,
  `idempotency_key` (unique per family).
- `ledger_postings`: `(transaction_id, family_id, account_id, amount, currency)`; each transaction has
  exactly two postings: source −amount, destination +amount.

## Database-enforced invariants
| Invariant | Mechanism |
|---|---|
| Balanced transactions (Σ = 0, ≥ 2 postings) | `ledger_transactions_balanced` deferred constraint trigger at commit |
| Immutability | `BEFORE UPDATE OR DELETE` triggers raise `restrict_violation`, except DELETE when `sackgeld.family_purge = on` |
| Currency consistency | posting trigger compares posting, account and transaction currency |
| Balance projection | `AFTER INSERT` posting trigger updates `accounts.balance`; `accounts_balance_guard` rejects other updates and identity changes |
| Non-negative child assets | `CHECK (kind NOT IN ('pocket','cash','savings') OR balance >= 0)` |
| Tenant isolation | composite FKs `(account_id, family_id)`, `(transaction_id, family_id)`, `(child_id, family_id)` |
| Single reversal | partial unique index on `original_id WHERE type = 'reversal'` |
| No duplicates | `UNIQUE (family_id, idempotency_key)`; `UNIQUE (rule_id, scheduled_date)` for allowance |
| Amount ranges | `amount BETWEEN 1 AND 100'000'000` minor units |

## Posting algorithm (`ledger.Service.Post`)
1. Validate currency (CHF), amount range, description (1–120 chars), idempotency key, actor.
2. Reject effective dates more than one day in the future.
3. Lock source and destination accounts with `SELECT … FOR UPDATE ORDER BY id`, scoped by family.
4. If a transaction with the same idempotency key exists: return it when identical, else `ErrIdempotencyConflict`.
5. Validate account kinds against the type table; child asset accounts must belong to the transaction's child.
   Reversals must exactly mirror the original.
6. If the source is a child asset: `balance ≥ amount` (`ErrInsufficientFunds`) and
   `balance − active reservations (except the consumed one) ≥ amount` (`ErrFundsReserved`).
7. Insert header and both postings; triggers update projections; commit validates balance.

## Corrections
- **Reversal**: full amount, mirrored accounts, inherits classification, at most once; refused for reversals
  and for expenses with active refunds; fails with `ErrInsufficientFunds` if it would overdraw (resolution:
  e.g. return cash or record a deposit first).
- **Refund**: only for expense types; cumulative non-reversed refunds ≤ original; destination is the
  original source (pocket if the goal is closed); classification expense with positive wealth delta.
- **Correction**: reversal + replacement (same type and accounts, new amount/description/category/date)
  in one database transaction, replacement linked via `original_id`.

## Verification
`sackgeld-admin verify-ledger` runs read-only queries (`internal/ledger/verify.go`):
unbalanced transactions, orphaned postings, invalid account references, cross-family and cross-child
postings, currency mismatches, negative asset balances, projection mismatches, duplicate allowance
occurrences, executed occurrences without transaction, invalid reversals, excessive refunds, reservation
inconsistencies and over-reserved accounts. It never modifies data and exits non-zero on findings.
