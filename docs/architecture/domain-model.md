# Domain model

```mermaid
classDiagram
  class Family { name; currency CHF; timezone; locale }
  class User { role parent|child; display_name; avatar; locale; theme; status }
  class ChildAccess { child; parent; revoked_at }
  class Account { kind pocket|cash|savings|external|adjustment; balance (derived) }
  class LedgerTransaction { type; classification; amount; currency; effective_date; actor/origin; idempotency_key }
  class Posting { account; amount (signed) }
  class SavingsGoal { name; target; state; priority }
  class AllocationRule { fixed|percent; value; priority }
  class AllowanceRule { amount; recurrence; next_date }
  class Occurrence { scheduled_date; status }
  class PaymentRequest { kind; amount; status }
  class Reservation { amount; status }
  class Wish
  class Category
  Family "1" --> "*" User
  User "parent" --> "*" ChildAccess
  User "child" --> "2" Account : pocket, cash
  SavingsGoal "1" --> "1" Account : savings pot
  LedgerTransaction "1" --> "2" Posting
  Posting --> Account
  AllowanceRule "1" --> "*" Occurrence
  Occurrence "1" --> "0..1" LedgerTransaction
  SavingsGoal "1" --> "*" AllocationRule
  PaymentRequest "1" --> "0..1" Reservation
  PaymentRequest "1" --> "0..1" LedgerTransaction
  Wish --> SavingsGoal : converted
  LedgerTransaction --> Category
```

## Key concepts
- **Wealth**: total = pocket + cash + savings. Free = (pocket − reserved on pocket) + cash.
- **Wealth delta** of a transaction: +amount if destination is a child asset account, −amount if source is.
  Transfers between child accounts have delta 0.
- **Classification**: income (allowance, deposit, gift, reward, cash income), expense (purchase, cash expense,
  goal purchase, refund with positive delta), transfer (cash payout/return, savings contribution/withdrawal),
  adjustment (opening balance, cash adjustment). Reversals take the original's classification.

## Transaction types and allowed accounts

| Type | Class | Source | Destination | Who |
|---|---|---|---|---|
| opening_balance | adjustment | adjustment | pocket, cash | parent |
| allowance | income | external | pocket | scheduler (attributed to rule owner) |
| manual_allowance, deposit | income | external | pocket | parent |
| gift, reward | income | external | pocket, cash | parent (child for cash gifts) |
| cash_income | income | external | cash | child, parent |
| cash_payout | transfer | pocket | cash | parent / request execution |
| cash_return | transfer | cash | pocket | parent |
| cash_expense | expense | cash | external | child, parent |
| purchase | expense | pocket, savings | external | parent / request execution |
| savings_goal_purchase | expense | savings | external | parent / request execution |
| refund | expense (negative spend) | external | pocket, cash, savings | parent; child for own cash expenses |
| savings_contribution | transfer | pocket | savings | child, parent, scheduler |
| savings_withdrawal | transfer | savings | pocket | child, parent |
| cash_adjustment | adjustment | adjustment↔cash | cash↔adjustment | child, parent |
| reversal | original's | original destination | original source | parent |

## Lifecycles

Savings goal: `active ⇄ paused`, `active/paused → achieved` (balance ≥ target), `achieved → active`
(balance drops), `→ purchased` (goal purchase empties pot), `→ archived` (balance released first).

Request:
```mermaid
stateDiagram-v2
  [*] --> pending
  pending --> approved: parent approves (reserve)
  pending --> rejected: parent
  pending --> cancelled: child/parent
  pending --> expired: deadline
  approved --> executed: parent executes (post + consume)
  approved --> cancelled: release
  approved --> expired: release
  executed --> [*]
```
