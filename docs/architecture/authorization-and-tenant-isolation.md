# Authorization and tenant isolation

Decision: ADR-0009. Implementation: `internal/authz`, `identity.LoadPrincipal`.

## Principal
Loaded per request from `users` + `child_access`:
- `UserID`, `FamilyID`, `Role` (parent/child), `DisplayName`, `Locale`, `Theme`
- `Children`: for parents the non-revoked assignments to active children; for children only themselves.
Deactivated users have no principal.

## Policy
| Action | Parent (assigned) | Child (self) |
|---|---|---|
| view child data, analytics, export own data | ✓ | ✓ |
| record own cash expense/income, reconcile | ✓ | ✓ |
| manage savings goals, contributions, wishes | ✓ | ✓ |
| create request | – | ✓ |
| cancel request | ✓ | own |
| credit pocket (deposit, gift, reward, manual pocket money, opening balance) | ✓ | – |
| record purchase, cash payout/return | ✓ | – |
| approve/reject/execute requests | ✓ | – |
| manage pocket money rules | ✓ | – |
| reverse/correct transactions | ✓ | – (may refund own cash expense) |
| manage devices, members, categories | ✓ | – |

Policies are evaluated in **application services**, never only in handlers or templates; the JSON API and
HTMX endpoints therefore share the same checks.

## Tenant isolation layers
1. Every query filters by `principal.FamilyID` (and child access) — client-supplied family ids are never used.
2. Objects outside the principal's scope are reported as "not found" (no existence oracle).
3. Database composite foreign keys `(entity_id, family_id)` make cross-family references impossible, e.g. a
   posting cannot reference an account of another family; `child_access` cannot link users of different
   families.
4. Ledger verification checks cross-family and cross-child postings.
5. Attachments, notifications and push subscriptions are always looked up with family + user/child scope.

## Tests
Integration and HTTP security tests cover: child cannot credit pocket or approve/execute own request,
sibling access denied, cross-family access denied (UI and API), revoked device/session rejected,
deactivated parent rejected, last-parent protection.
