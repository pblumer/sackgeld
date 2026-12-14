# Non-functional requirements

| ID | Area | Requirement |
|---|---|---|
| NFR-INT-001 | Integrity | Ledger invariants enforced in the database (balance trigger, immutability, non-negative CHECK, composite tenant FKs) and in application code. |
| NFR-INT-002 | Integrity | No floating point money; overflow-checked arithmetic; per-transaction limit CHF 1'000'000. |
| NFR-CON-001 | Concurrency | Concurrent operations by several parents/devices never produce inconsistent balances or overdrafts (row locks, idempotency). |
| NFR-SEC-001 | Security | Server-side authorization on every operation; CSRF, CSP, secure cookies, rate limits, request size limits and timeouts. |
| NFR-SEC-002 | Security | No secrets in the repository; secrets hashed at rest; no internal errors exposed. |
| NFR-PRV-001 | Privacy | No third-party services at runtime; minimal personal data; no child data in logs or push payloads. |
| NFR-ACC-001 | Accessibility | WCAG 2.2 AA target; keyboard, screen reader, reduced motion, 44×44 px targets. |
| NFR-USA-001 | Usability | Child records a cash expense in ~10 s; layouts from 320 px to desktop. |
| NFR-PRF-001 | Performance | Typical page renders < 300 ms server time on a small VPS for a household; bounded queries (max 200 rows). Not a benchmark claim. |
| NFR-REL-001 | Reliability | Scheduler and outbox durable across restarts; graceful shutdown. |
| NFR-OPS-001 | Operations | Docker Compose deployment, health endpoints, structured logs, documented backup/restore/upgrade. |
| NFR-MNT-001 | Maintainability | Modular packages, ADRs, tests (≥ 90 % meaningful coverage target for financial domain logic). |
| NFR-I18N-001 | i18n | All UI strings in de-CH and en catalogues; locale-aware amounts and dates. |
| NFR-PORT-001 | Portability | Mainstream current browsers on iOS, Android, desktop; installable PWA. |
| NFR-SCALE-001 | Scaling | Supported model: one application instance + one PostgreSQL; tens of families per instance. Horizontal scaling is not a beta goal. |
