# ADR-0008: Transaction integrity and concurrency

- Status: Accepted
- Date: 2026-12-14

## Context
Several parents and devices may act at the same moment; retries happen on flaky mobile networks.

## Decision
- Every financial command runs in one PostgreSQL transaction (READ COMMITTED) via `db.InTx`, which retries
  on deadlock/serialization errors a bounded number of times.
- Before checking funds, the involved accounts are locked with `SELECT … FOR UPDATE` in id order. The
  posting trigger's balance update additionally serialises writers on the same account.
- Funds check: source asset balance ≥ amount and balance − active reservations (excluding the reservation
  being consumed) ≥ amount; the database CHECK is the final guard.
- Idempotency: every command carries a client- or server-generated key unique per family
  (`UNIQUE (family_id, idempotency_key)`). A repeated identical request returns the original transaction; a
  different payload with the same key is rejected.
- Request state transitions lock the request row; approvals create reservations under the account lock.
- No process-local mutexes, no client-side validation, no caches are relied upon for correctness.

## Considered alternatives
- SERIALIZABLE isolation everywhere (more retries, harder to reason about).
- Optimistic versioning on balance rows (equivalent but more code).

## Rationale
Explicit row locks are simple, deterministic and tested with concurrent goroutines against a real database.

## Consequences
Hot rows (family system accounts) serialise writes within one family — negligible at household scale.

## Risks
Lock ordering mistakes could deadlock; mitigated by ordering by id and automatic retry.

## Related decisions
ADR-0005, ADR-0006, ADR-0011.
