# ADR-0009: Family and authorization model

- Status: Accepted
- Date: 2026-12-14

## Context
Families vary: separated households, more than two caregivers, several children. Caregivers must not
automatically see unrelated children.

## Decision
- `families` is the tenant. `users` belong to exactly one family with role `parent` or `child`
  (a child profile is a user with role child). Parents in different households of the same family are just
  parents with different access assignments; there is no limit on the number of parents.
- `child_access (child_id, parent_id)` grants a parent access to a child. New children are granted to the
  creating parent and optionally to all active parents; invited parents receive the children selected in the
  invitation. Revocation sets `revoked_at`.
- The last active parent of a family or of a child cannot be removed or deactivated.
- `authz.Principal` (user, family, role, accessible children) is loaded from the database on every request,
  so revocations take effect immediately. Policies (`internal/authz`) are evaluated in application services.
  Parents: all financial and administrative actions for assigned children. Children: view own data, record
  own cash, manage own savings/wishes, create/cancel own requests, export own data.
- All queries filter by the principal's family; composite foreign keys `(x_id, family_id)` make cross-family
  references impossible at the database level. Objects of other families or unassigned children are
  reported as "not found".

## Considered alternatives
- Role-based global admin (unnecessary), equal access for all parents (violates mandate),
  household entities (unnecessary complexity).

## Rationale
Explicit per-child assignment fulfils "no automatic access to unrelated children" with minimal concepts.

## Consequences
Every service method takes a principal. Users cannot belong to two families in the beta.

## Risks
A missing scope filter would leak data; covered by cross-family and sibling security tests.

## Related decisions
ADR-0010, ADR-0013.
