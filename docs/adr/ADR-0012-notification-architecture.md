# ADR-0012: Notification architecture

- Status: Accepted
- Date: 2026-12-14

## Context
Parents need to know about requests; children about credits and decisions. Delivery must not affect money.

## Decision
- Domain operations write an event to `outbox_events` in the **same** database transaction as the financial
  change (transactional outbox).
- A background worker claims pending events (`FOR UPDATE SKIP LOCKED`), resolves the audience (assigned
  parents of the child, the child, or both, excluding the actor) and inserts in-app notifications
  (`notifications`, unique per `(event_id, user_id)` for duplicate suppression). Failures are retried with
  bounded backoff and finally marked failed (observable).
- Optional Web Push (RFC 8030/8291/8292, VAPID) via `webpush-go`. VAPID keys are generated on first start and
  stored in `app_settings` (included in backups). Payloads contain only a generic localized title/text and a
  link — no amounts, names or descriptions. Expired subscriptions (404/410) are removed.
- The in-app inbox is the reliable fallback; push permission is never required. Notifications are never a
  source of financial truth.

## Considered alternatives
- Sending push synchronously in the request (couples money to delivery).
- External push SaaS (third-party dependency, privacy).

## Rationale
Outbox guarantees "notify iff committed" without distributed transactions.

## Consequences
Notifications appear asynchronously (seconds).

## Risks
Browser push services (Apple, Google, Mozilla) are third parties by nature; payloads are encrypted and
minimal.

## Related decisions
ADR-0011, ADR-0013.
