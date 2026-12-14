# ADR-0002: Go technology stack

- Status: Accepted
- Date: 2026-12-14

## Context
A self-hostable backend is needed that is easy to deploy, statically typed and long-term maintainable.

## Decision
- Go (go.mod tracks the current stable toolchain), standard library first (`net/http`, `html/template`,
  `log/slog`, `embed`, `image/*`).
- Dependencies (each with a purpose): `jackc/pgx/v5` (PostgreSQL driver and pool),
  `go-webauthn/webauthn` (passkeys), `rsc.io/qr` (QR codes for device onboarding),
  `SherClockHolmes/webpush-go` (Web Push with VAPID), `golang.org/x/crypto` and `golang.org/x/text`
  (transitive / i18n helpers).
- Server-rendered HTML with HTMX for partial updates; no frontend build pipeline.
- Explicit dependency injection via constructors/structs wired in one place; `clock.Clock` injected for
  determinism; `context.Context` everywhere.

## Considered alternatives
- Node/TypeScript full stack (more runtime dependencies, larger attack surface).
- Java/Kotlin (heavier runtime for a household app).
- ORMs such as GORM (hides SQL needed for locking and constraints).

## Rationale
Single static binary, excellent concurrency primitives, strong standard library, small images.

## Consequences
SQL is hand-written; developers need SQL competence. No hot-reload frontend tooling.

## Risks
Few Go-native UI component libraries; mitigated by a small in-house design system.

## Related decisions
ADR-0003, ADR-0004, ADR-0005, ADR-0017.
