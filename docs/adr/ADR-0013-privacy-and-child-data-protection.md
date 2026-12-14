# ADR-0013: Privacy and child data protection

- Status: Accepted
- Date: 2026-12-14

## Context
Children's financial behaviour is sensitive personal data (Swiss nDSG, EU GDPR considerations).

## Decision
- Collect only: display name, optional avatar (built-in icon), language and theme preference, financial
  records the family enters, device names, technical security data (sessions, audit).
- No e-mail, phone, birth date, legal name, address, school, location for children. Parents also need no
  e-mail.
- No third-party services: no trackers, analytics, ads, CDNs, fonts, external AI or OCR. The server never
  fetches user-supplied URLs.
- Logs contain no secrets, tokens, amounts, descriptions or child names; IDs only where needed.
- Push payloads contain no financial or personal details.
- Exports: CSV per child and full JSON family export. Family deletion: explicit, typed confirmation;
  deletes all family rows including the ledger and attachment files; audit events are kept anonymised
  (actor and details removed). Backups are retained by the operator and age out per their rotation.
- Receipt images are re-encoded to strip EXIF/GPS metadata.
- No compliance or certification is claimed.

## Considered alternatives
- Pseudonymous IDs only (unusable for families), soft deletion (contradicts deletion expectations).

## Rationale
Data minimization is the most effective protection for children.

## Consequences
No e-mail-based recovery; recovery codes and parent-assisted device recovery instead.

## Risks
Operators are responsible for backup protection and server security; documented in operations guides.

## Related decisions
ADR-0009, ADR-0010, ADR-0012, ADR-0019.
