# ADR-0016: Testing strategy

- Status: Accepted
- Date: 2026-12-14

## Context
Financial correctness and authorization must be demonstrated, not assumed.

## Decision
- **Unit tests** (table-driven) for money, schedules, allocations, forecasts, authorization policy,
  request state machine.
- **Property/fuzz tests**: money parsing round trips, allocations never create money, schedule monotonicity.
- **Integration tests** in `tests/integration` against a real PostgreSQL: each test gets a fresh migrated
  database (`SACKGELD_TEST_DATABASE_URL`, `internal/testkit`). Covered: reference scenario (mandate §5.3),
  concurrency (parallel purchases by two parents and the child), idempotency under concurrent retries,
  immutability and balance triggers, reversals/refunds/corrections, reconciliation, savings lifecycle,
  scheduler recovery/restart/DST, tenant isolation, request races. Every test ends with ledger verification.
- **Security tests** (HTTP level) for cross-family, sibling, child-vs-parent, CSRF, revoked devices,
  expired/replayed invitations, upload validation.
- **End-to-end tests** with Playwright (Chromium, virtual WebAuthn authenticator via CDP), independent
  browser contexts for parents and child, mobile viewport.
- CI runs `gofmt`, `go vet`, `staticcheck`, unit + integration tests with `-race`, `govulncheck`, migration
  check, E2E, Docker build. In CI, `SACKGELD_REQUIRE_DB=1` turns skipped DB tests into failures.

## Considered alternatives
- Mocked repositories (insufficient for locking/constraints).

## Rationale
The database enforces key invariants; only real-database tests prove them.

## Consequences
Contributors need a local PostgreSQL (or `make test-integration`, which documents how to start one).

## Risks
Flaky concurrency tests; tests use deterministic expectations (exact counts) rather than timing.

## Related decisions
ADR-0006, ADR-0008, ADR-0011.
