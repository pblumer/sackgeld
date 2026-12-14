# Architecture Decision Records

Sackgeld records architecturally significant decisions as ADRs.

## Process

1. Copy the template below to `ADR-NNNN-short-title.md` using the next free number.
2. Status starts as `Proposed`; it becomes `Accepted` when merged after review.
3. Accepted ADRs are **binding** until superseded. To change a decision, write a new ADR that
   references the old one and set the old one's status to `Superseded by ADR-NNNN`.
4. Update `AGENTS.md` and affected documentation when an accepted ADR requires it.
5. Never change architectural direction silently.

## Template

```markdown
# ADR-NNNN: Title
- Status: Proposed | Accepted | Superseded by ADR-XXXX
- Date: YYYY-MM-DD

## Context
## Decision
## Considered alternatives
## Rationale
## Consequences
## Risks
## Related decisions
```

## Index

| ADR | Title | Status |
|---|---|---|
| [ADR-0001](ADR-0001-product-and-architecture-principles.md) | Product and architectural principles | Accepted |
| [ADR-0002](ADR-0002-go-technology-stack.md) | Go technology stack | Accepted |
| [ADR-0003](ADR-0003-progressive-web-app.md) | Progressive Web App | Accepted |
| [ADR-0004](ADR-0004-modular-monolith.md) | Modular monolith | Accepted |
| [ADR-0005](ADR-0005-postgresql-persistence.md) | PostgreSQL persistence | Accepted |
| [ADR-0006](ADR-0006-financial-ledger.md) | Financial ledger | Accepted |
| [ADR-0007](ADR-0007-financial-account-model.md) | Financial account model | Accepted |
| [ADR-0008](ADR-0008-transaction-integrity-and-concurrency.md) | Transaction integrity and concurrency | Accepted |
| [ADR-0009](ADR-0009-family-and-authorization-model.md) | Family and authorization model | Accepted |
| [ADR-0010](ADR-0010-authentication-and-passkeys.md) | Authentication and passkeys | Accepted |
| [ADR-0011](ADR-0011-recurring-allowance-processing.md) | Recurring allowance processing | Accepted |
| [ADR-0012](ADR-0012-notification-architecture.md) | Notification architecture | Accepted |
| [ADR-0013](ADR-0013-privacy-and-child-data-protection.md) | Privacy and child data protection | Accepted |
| [ADR-0014](ADR-0014-internationalization.md) | Internationalization | Accepted |
| [ADR-0015](ADR-0015-deployment-and-operations.md) | Deployment and operations | Accepted |
| [ADR-0016](ADR-0016-testing-strategy.md) | Testing strategy | Accepted |
| [ADR-0017](ADR-0017-api-design.md) | API design | Accepted |
| [ADR-0018](ADR-0018-offline-behavior.md) | Offline behavior | Accepted |
| [ADR-0019](ADR-0019-attachment-storage.md) | Attachment storage | Accepted |
