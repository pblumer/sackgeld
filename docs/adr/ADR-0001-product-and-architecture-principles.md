# ADR-0001: Product and architectural principles

- Status: Accepted
- Date: 2026-12-14

## Context
Sackgeld manages children's money on behalf of families. Mistakes in balances destroy trust, and the
users include children whose data deserves special protection. The project is open source and must be
operable by an individual self-hoster.

## Decision
The following principles govern every design decision, in priority order:
1. Financial integrity (balanced, immutable, reproducible ledger; no float money).
2. Security and privacy (server-side authorization, data minimization, no third parties).
3. Child usability, then parent usability (mobile-first, clear language, WCAG 2.2 AA).
4. Maintainability and operational simplicity (one binary, one database, Docker Compose).
5. Visual quality, then performance.

When requirements conflict, the option that preserves security, financial correctness and data
ownership wins. Speculative engineering is avoided.

**Licensing assumption:** the repository is published under the MIT license. This is an assumption made
during bootstrap; the product owner may choose a different license (e.g. AGPL-3.0) before the first
release. Changing it requires a superseding ADR.

## Considered alternatives
- Feature-first prioritisation (rejected: conflicts with financial correctness).
- Copyleft license by default (open; deferred to the owner, see assumption).

## Rationale
The mandate explicitly ranks these priorities; recording them makes trade-offs predictable.

## Consequences
Some convenient shortcuts (client-side balance math, soft deletes, editing transactions) are forbidden.

## Risks
Principles can be ignored under time pressure; AGENTS.md and code review enforce them.

## Related decisions
All other ADRs.
