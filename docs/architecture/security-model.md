# Security model

## Assets
Family financial records, children's identities (display names), authentication credentials, receipts.

## Threats and controls
| Threat | Controls |
|---|---|
| SQL injection | parameterized queries only (pgx); no dynamic SQL from input |
| XSS | `html/template` auto-escaping; strict CSP `default-src 'self'`, no inline scripts, `frame-ancestors 'none'` |
| CSRF | per-session synchronizer token + Origin/Sec-Fetch-Site check; SameSite=Lax cookies |
| Broken access control / IDOR | principal per request, service-level policy, family-scoped queries, composite FKs, not-found responses |
| Session fixation / hijacking | new session on every login; HttpOnly, Secure, `__Host-` cookies; hashed tokens; revocation |
| Account takeover / brute force | passkeys; high-entropy recovery codes; rate limits; audit of auth events |
| Invitation replay | single-use, expiring, hashed, scoped tokens consumed atomically |
| Malicious uploads | size limit, content sniffing, decode + re-encode, JPEG/PNG only, random names, private storage, `nosniff` |
| SSRF | server never fetches user-provided URLs (wish links are stored and rendered only) |
| Financial manipulation | ledger invariants in DB, row locks, idempotency, reservations, immutable history |
| Information exposure | generic error pages; no secrets/amounts/child names in logs; minimal push payloads; `Cache-Control: no-store` |
| Dependency vulnerabilities | minimal dependencies, pinned versions, `govulncheck` in CI |
| Demo misuse | demo mode refused when `SACKGELD_ENV=production` |

## HTTP hardening
Security headers on every response: CSP, `X-Content-Type-Options: nosniff`, `Referrer-Policy:
same-origin`, `Permissions-Policy` (camera allowed for self only), `Cross-Origin-Opener-Policy: same-origin`,
HSTS when served over HTTPS. Request body limits (forms, JSON, uploads), server read/write/idle timeouts,
`http.MaxBytesReader`.

## Audit
`audit_events` records actor, role, action, target, outcome, correlation id (request id) and minimal details for
authentication events, membership/access changes, device revocation, financial actions, rule changes and
request transitions. Secrets and request payloads are never stored.

## Reporting
See [SECURITY.md](../../SECURITY.md).
