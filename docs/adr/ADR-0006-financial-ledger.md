# ADR-0006: Financial ledger

- Status: Accepted
- Date: 2026-12-14

## Context
Balances must be traceable, reproducible and immune to silent edits.

## Decision
- A double-entry ledger: `ledger_transactions` (header: type, classification, currency, amount,
  effective date, created_at, actor/origin, description, category, source/destination account, goal,
  request, original transaction, idempotency key) and `ledger_postings` (account, signed amount).
- Each transaction moves a positive amount from source to destination and is written as exactly two
  postings (−amount, +amount). A `DEFERRABLE INITIALLY DEFERRED` constraint trigger rejects any transaction
  whose postings do not sum to zero or that has fewer than two postings at commit.
- Ledger rows are immutable: `BEFORE UPDATE OR DELETE` triggers raise errors. The only exception is
  deleting rows during an explicit whole-family purge, which sets the transaction-local setting
  `sackgeld.family_purge = on`.
- Money is int64 minor units; amounts per transaction are limited to CHF 1'000'000.00.
- Transaction types and allowed account kinds are defined in `internal/ledger/types.go`. Each type has a
  classification: income, expense, transfer, adjustment. Refunds are classified as expense with a positive
  wealth effect (they reduce net spending); reversals inherit the original's classification.
- Corrections: full reversal (once per transaction, unique index), refunds (partial allowed, bounded by the
  non-reversed refunded sum), and corrected replacement = reversal + new transaction in one DB transaction.
  Transactions with refunds cannot be reversed (reverse refunds first).
- `sackgeld-admin verify-ledger` runs read-only checks (balance, orphans, account references, cross-family
  and cross-child postings, currency, negative balances, projection mismatches, duplicate allowance
  occurrences, invalid reversals, excessive refunds, reservation consistency).

## Considered alternatives
- Single-entry balance column updated in place (not reproducible, error-prone).
- Multi-leg journal entries (more flexible but unnecessary: every Sackgeld operation is a two-account move;
  multi-account operations such as allowance + auto savings are several transactions in one DB transaction).
- Event sourcing (heavy for the scope).

## Rationale
Two-leg transactions keep every movement explainable to a child ("from pocket money to cash wallet")
while the database guarantees balance and immutability.

## Consequences
History grows monotonically; corrections are visible. Analytics work from transaction classification and
the wealth delta of each transaction.

## Risks
Wrong type/account rules would allow invalid movements; covered by unit and integration tests and the
verification command.

## Related decisions
ADR-0007, ADR-0008.
