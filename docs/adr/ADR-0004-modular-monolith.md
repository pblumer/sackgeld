# ADR-0004: Modular monolith

- Status: Accepted
- Date: 2026-12-14

## Context
The domain has clear sub-areas (identity, ledger, allowance, savings, requests, …) but the workload is a
household or a few families on one server.

## Decision
One Go application with domain packages under `internal/` (see AGENTS.md §3). Modules expose services
and functions; operations that must be atomic across modules pass an explicit `pgx.Tx`. HTTP adapters
(`internal/web`, `internal/api`) contain no business rules. Background workers run inside the same
process. A second binary `sackgeld-admin` provides operator commands.

## Considered alternatives
- Microservices (distributed transactions for money movements, operational burden).
- Layered "one package" monolith (poor boundaries).

## Rationale
Atomic database transactions across modules are essential for financial correctness; a monolith provides
them for free. Package boundaries keep future extraction possible.

## Consequences
All modules share one database and one deployment unit. Scaling is vertical; the supported model is a
single application instance (multiple instances are safe for the scheduler but not a goal).

## Risks
Boundary erosion; mitigated by code review and AGENTS.md.

## Related decisions
ADR-0002, ADR-0005, ADR-0008.
