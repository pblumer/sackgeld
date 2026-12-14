# ADR-0005: PostgreSQL persistence

- Status: Accepted
- Date: 2026-12-14

## Context
Financial data needs ACID transactions, row-level locking, constraints and triggers.

## Decision
PostgreSQL 16 or newer is the only supported database. Access via `pgx/v5` with parameterized queries.
Schema changes are versioned SQL files in `migrations/` (`NNNN_name.sql`), embedded into the binary and
applied by a small runner that takes an advisory lock, applies each migration in its own transaction,
records it in `schema_migrations` and refuses to run against a database newer than the binary (no automatic
downgrades). Integrity is enforced in the database with primary/foreign keys (composite `(id, family_id)`
keys for tenant isolation), unique and check constraints and triggers.

## Considered alternatives
- SQLite (simpler, but weaker concurrency and fewer constraint features for multi-writer money).
- Supporting several engines (doubles test effort; excluded for the beta).
- Migration frameworks (golang-migrate, goose): unnecessary for a forward-only embedded runner.

## Rationale
PostgreSQL offers deferred constraint triggers, `FOR UPDATE SKIP LOCKED`, advisory locks and mature
backup tooling (`pg_dump`).

## Consequences
Operators run a PostgreSQL container. Integration tests require a real PostgreSQL.

## Risks
Trigger logic is less visible than Go code; documented in `docs/architecture/ledger.md` and tested.

## Related decisions
ADR-0006, ADR-0008, ADR-0015.
