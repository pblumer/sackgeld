# ADR-0011: Recurring allowance processing

- Status: Accepted
- Date: 2026-12-14

## Context
Pocket money must be credited without user sessions, survive restarts, recover downtime and never pay twice.

## Decision
- Rules (`allowance_rules`) store recurrence (weekly, biweekly, monthly), weekday/day of month, start/end
  date, time zone (default `Europe/Zurich`), owner (contributing parent), paused/ended state and the persisted
  scheduling state `next_date` / `next_due_at`.
- Calendar arithmetic on civil dates: weekly = same weekday every 7 calendar days; biweekly anchored at the
  first matching weekday on/after the start date; monthly on the chosen day, or the last day of shorter
  months (31 → 30 Apr, 28/29 Feb). An occurrence is due at 06:00 local time in the rule's time zone (always
  exists across DST transitions).
- A worker loop claims one due rule with `FOR UPDATE SKIP LOCKED`, executes exactly one occurrence per
  database transaction and advances `next_date`. Occurrences are unique per `(rule_id, scheduled_date)`;
  the ledger idempotency key is `allowance:<rule>:<date>`. Already executed occurrences are never paid again,
  even if the rule state was rewound (e.g. after restore).
- Missed occurrences are processed in date order with their scheduled date as effective date. Failures are
  recorded in `allowance_occurrences` (attempts, last error) with bounded exponential backoff; occurrences are
  never skipped. After 3 failures parents are notified. Health exposes overdue rules and failed occurrences.
- Automatic savings allocations are posted in the same database transaction (ADR-0006, savings rules).
- Changes apply to future occurrences only; each change writes a snapshot to `allowance_rule_versions` and an
  audit event. Updates/pause/end are refused while a backlog is pending. Resuming does not pay the paused
  period; retroactive payments are only possible as explicit manual pocket money.

## Considered alternatives
- In-memory cron/ticker (state lost on restart).
- Pre-generating occurrence rows months ahead (more state, harder edits).
- External job queues (unnecessary infrastructure).

## Rationale
Database state + row claiming gives durability, concurrency safety and idempotency with no extra services.

## Consequences
The worker polls periodically (default 30 s); credit appears shortly after 06:00.

## Risks
Wrong time zone configuration shifts payment day; time zone is shown in the rule.

## Related decisions
ADR-0006, ADR-0008, ADR-0012.
