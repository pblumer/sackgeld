# Privacy

> This document describes technical and organisational design choices. It is **not** legal advice and Sackgeld
> makes **no** claim of compliance or certification. Operators remain responsible for their deployment.

## Data inventory
| Category | Data | Purpose | Retention |
|---|---|---|---|
| Identity | display name, avatar key, role, language, theme | use of the app | until member/family deletion |
| Authentication | passkey public keys, hashed device keys, hashed session tokens, hashed recovery codes, device names | sign-in | sessions expire; revoked devices kept for audit until family deletion |
| Financial | transactions, accounts, goals, wishes, requests, rules, categories | core function | immutable within an active family; deleted with the family |
| Attachments | re-encoded images without metadata | receipts, goal pictures | until removed or family deletion |
| Notifications | inbox entries, push endpoints | information | until family deletion; invalid endpoints removed |
| Audit | actor, action, target, outcome, timestamp, correlation id | security, accountability | retained; anonymised on family deletion |
| Technical logs | request ids, status codes, errors (no secrets, no child names, no amounts) | operations | per operator log rotation |

Not collected: e-mail, phone, birth date, legal name, address, school, location, behavioural analytics.

## Principles applied
- **Data minimization** and **privacy by default** (Swiss nDSG Art. 6/7, GDPR Art. 5/25 considerations).
- **No third-party processing**: no trackers, analytics, CDNs, AI or ads. Web Push uses browser vendors'
  push services with encrypted, content-free payloads; it is optional.
- **Children**: data is entered by the family; parents as legal guardians control the family space; children
  see only their own data.
- **Transparency and access**: full JSON export and CSV exports for data portability and access requests.
- **Deletion**: a parent can delete the entire family (typed confirmation). The transaction deletes all
  family rows including ledger rows (purge flag), attachment files are removed afterwards, audit events are
  kept without actor or details. Data persists in **backups** until they expire under the operator's rotation;
  operators should document their rotation period to families.
- **Security of processing**: see [security-model.md](security-model.md).

## Operating in Switzerland and elsewhere
- Self-hosting means the operator (often the family itself) is the controller; for private household use
  data protection obligations may be limited, but operators hosting for other families should provide a
  privacy notice, define retention and backup rotation, and secure the server.
- Hosting location: choose a provider/jurisdiction appropriate for the families served (Switzerland/EU).
- Cross-border transfers: none by the application itself; push services may be located abroad.
- Breach handling: see `docs/operations/security-incidents.md`.
