# Contributing to Sackgeld

Thank you for helping! Read [AGENTS.md](AGENTS.md) first — its rules are mandatory, especially the financial
integrity and security rules. Architecture decisions live in [docs/adr](docs/adr/README.md).

## Prerequisites
- Go (version in `go.mod`), PostgreSQL 16+, Node.js 20+ (only for end-to-end tests), Docker (optional).

## Local commands
| Command | What it does |
|---|---|
| `make run` | start the server locally (needs `SACKGELD_DATABASE_URL`) |
| `make check` | `gofmt` check, `go vet`, `staticcheck`, `govulncheck` |
| `make test` | unit tests |
| `make test-integration` | integration tests against PostgreSQL (`SACKGELD_TEST_DATABASE_URL`, race detector) |
| `make e2e` | Playwright end-to-end tests (desktop + mobile viewport) |
| `make docker` | build the production image |

Integration tests create and drop a throwaway database per test, so `SACKGELD_TEST_DATABASE_URL` must point
to a role allowed to `CREATE DATABASE`, e.g.
`postgres://sackgeld@127.0.0.1:5432/postgres?sslmode=disable`.
Without it, DB tests are skipped locally; CI sets `SACKGELD_REQUIRE_DB=1` so they fail instead.

## Workflow
1. Create a branch (`feat/…`, `fix/…`, `docs/…`) from `main`.
2. Keep changes focused; add tests (integration tests for anything financial or authorization-related).
3. Update documentation, both locales (`web/locales/de-CH.json`, `web/locales/en.json`) and, if relevant, an ADR.
4. Run `make check test test-integration` before pushing.
5. Open a pull request describing the change, tests and any security/privacy implications.

No force-pushes to shared branches; maintainers merge after review and green CI.

## Style
Idiomatic Go, `gofmt`, small packages, explicit errors, no floats for money, no global state.
German UI text uses Swiss conventions (no ß). Be kind and constructive in reviews.
