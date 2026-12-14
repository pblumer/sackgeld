# ADR-0017: API design

- Status: Accepted
- Date: 2026-12-14

## Context
Future native clients and integrations need a stable interface; the web UI must not duplicate logic.

## Decision
- JSON REST-style API under `/api/v1`, documented in `api/openapi.yaml` (OpenAPI 3.1). Versioning by URL
  prefix; breaking changes require `/api/v2`.
- Same application services as the HTML handlers; handlers only decode, call a service with the principal and
  encode.
- Authentication with the session cookie; unsafe methods require the `X-CSRF-Token` header. (Token-based
  auth for native clients is a future extension.)
- Money in JSON as integer minor units plus `currency` (`{"amount": 1050, "currency": "CHF"}`).
- Mutations accept an `Idempotency-Key` header (required for financial commands); repeated keys return the
  original result.
- Errors: `{"error": {"code": "insufficient_funds", "message": "…"}}` with appropriate HTTP status
  (400 validation, 401, 403, 404 for invisible objects, 409 conflicts/idempotency, 422 domain rule, 429).
- Lists are paginated with `limit` (max 200) and `offset`; responses include `has_more`.

## Considered alternatives
- GraphQL (overkill), gRPC (not browser friendly).

## Rationale
Simple, cacheless, explicit; fits server-rendered UI and native clients.

## Consequences
OpenAPI must be kept in sync with implemented endpoints (CI consistency check).

## Risks
Drift between UI and API; mitigated by shared services.

## Related decisions
ADR-0003, ADR-0008, ADR-0010.
