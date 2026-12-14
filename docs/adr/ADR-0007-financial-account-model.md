# ADR-0007: Financial account model

- Status: Accepted
- Date: 2026-12-14

## Context
A child's money exists in three forms: money parents keep for the child, physical cash, and money set
aside for goals. Balanced bookkeeping needs counterparties.

## Decision
Account kinds (`accounts.kind`):
- `pocket` — parent-managed pocket money account (one per child).
- `cash` — physical cash wallet (one per child).
- `savings` — one savings pot per savings goal (parent-managed money only in the beta).
- `external` — family system account representing the outside world (income sources, shops).
- `adjustment` — family system account for opening balances and cash reconciliation.

Total wealth = pocket + cash + Σ savings. Freely available = (pocket − active reservations on pocket) +
cash. Reservations are not assets and are never subtracted from total wealth. System accounts are never
shown as child wealth. `accounts.balance` is a projection maintained by the posting trigger, protected
against direct updates and checked `>= 0` for child asset accounts.

## Considered alternatives
- Savings as tags on the pocket account (cannot enforce per-goal non-negativity, risk of double counting).
- One global external account (cross-family coupling; rejected for isolation).

## Rationale
Separate accounts make "cash payout is not an expense" and "saving does not create money" structural
properties: both are transfers between the child's own asset accounts.

## Consequences
Cash moved into savings must first be returned to the pocket account (explicit cash return).

## Risks
Savings pots of closed goals could retain money — prevented: closing requires releasing the balance.

## Related decisions
ADR-0006, ADR-0008.
