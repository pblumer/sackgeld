# Scheduling and background jobs

All background work runs inside the `sackgeld` process as bounded worker loops with database-backed state
(ADR-0011, ADR-0012). Graceful shutdown cancels the context; jobs finish their current database transaction.

| Worker | Interval | Mechanism |
|---|---|---|
| Allowance scheduler | `SACKGELD_SCHEDULER_INTERVAL` (default 30 s) | `allowance.Service.ProcessDue`: claim one due rule `FOR UPDATE SKIP LOCKED`, execute one occurrence per tx, advance `next_date` |
| Outbox dispatcher | same tick as the scheduler | claim `outbox_events` with `SKIP LOCKED`, create inbox notifications (dedup per event+user), send push, backoff on failure |
| Request expiry | same tick as the scheduler | expire pending/approved requests past `expires_at`, release reservations, notify |
| Cleanup | hourly | delete expired auth ceremonies, sessions, invitations, rate-limit windows, orphaned temp files |

## Allowance execution

```mermaid
flowchart TD
  A[tick] --> B{rule with next_due_at <= now?<br/>FOR UPDATE SKIP LOCKED}
  B -- no --> Z[sleep]
  B -- yes --> C[occurrence row exists & executed?]
  C -- yes --> F[advance next_date]
  C -- no --> D[insert occurrence, post allowance<br/>key allowance:rule:date]
  D --> E[apply automatic savings<br/>same tx]
  E --> G[audit + outbox event]
  G --> F
  F --> H[commit] --> B
  D -. error .-> X[rollback savepoint,<br/>record failure, backoff next_due_at] --> H
```

- **Calendar**: civil dates; due at 06:00 local in the rule time zone, DST-safe.
- **Missed occurrences**: processed in order with the scheduled date as effective date; none skipped.
- **Retries and restarts**: idempotency key + unique `(rule_id, scheduled_date)` + executed-check prevent
  duplicates even if rule state is rewound (restore).
- **Failures**: `allowance_occurrences.status = failed`, attempts, last error; backoff `2^n` minutes capped at
  6 h; parents notified after 3 failures.
- **Health**: overdue rules (> 10 min) and failed occurrences are exposed for operators (`/readyz` details
  only in logs/admin output, no sensitive data).
- **Rule changes**: refused while the rule has a pending backlog; future-only; snapshots in
  `allowance_rule_versions`.

## Outbox
Events are inserted in the business transaction. The dispatcher resolves recipients at delivery time
(assigned active parents and/or the child, minus the actor), inserts notifications idempotently, then sends
Web Push to the recipients' subscriptions. Push errors never affect committed money; 404/410 responses delete
the subscription. Events exceeding the retry limit are marked failed and logged.
