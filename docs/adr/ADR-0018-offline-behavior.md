# ADR-0018: Offline behavior

- Status: Accepted
- Date: 2026-12-14

## Context
Mobile connectivity is unreliable, but queued money mutations risk duplicates and confusion.

## Decision
- Financial writes require a server connection. No offline queue, no background sync for mutations.
- The service worker precaches only versioned static assets (CSS, JS, icons, offline page). HTML and API
  responses are network-only; on network failure for a navigation the offline page is shown.
- Authenticated responses carry `Cache-Control: no-store`. Logout sends `Clear-Site-Data: "cache", "storage"`
  and the client clears service-worker caches, preventing cross-user exposure on shared devices.
- Cache names include the application version; a new version activates on next load and deletes old caches.
- The UI never shows a transaction as successful before the server confirms; forms use idempotency keys so
  manual retries are safe.

## Considered alternatives
- Offline-first with sync (excluded by mandate; conflict resolution for money is hazardous).

## Rationale
Safety over availability for financial data.

## Consequences
The app is read-only-unavailable when offline; a clear offline state is displayed.

## Risks
Users may expect offline entry of cash expenses; documented as a known limitation.

## Related decisions
ADR-0003, ADR-0008.
