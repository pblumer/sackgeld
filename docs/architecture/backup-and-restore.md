# Backup and restore architecture

## What must be backed up
| Item | Where | Why |
|---|---|---|
| PostgreSQL database | `db` volume | all families, ledger, rules, requests, credentials, VAPID keys (`app_settings`) |
| Data directory | `SACKGELD_DATA_DIR` (`attachments/`) | receipt and goal images |
| Configuration | `.env` / compose files | base URL (WebAuthn RP ID!), database credentials |

Passkeys stay valid after restore only if the same `SACKGELD_BASE_URL` domain is used (RP ID binding).

## Mechanism
- `deploy/backup.sh`: `pg_dump --format=custom` of the database plus a `tar` of the data directory into a
  timestamped directory, with checksums.
- `deploy/restore.sh`: **replaces** the data of an existing deployment (after typing `RESTORE`) — drop and
  recreate the database, `pg_restore`, extract data
  directory, start the application (migrations bring older backups up to date), then run
  `sackgeld-admin verify-ledger`.

## Scheduler safety after restore
Allowance occurrences are unique per rule and date and each payment has the deterministic idempotency key
`allowance:<rule>:<date>`. After restoring an older backup, the scheduler recovers payments missed since the
backup (catch-up) but never re-pays dates recorded as executed in the restored database.

## Protection
Backups contain children's financial data: encrypt them (e.g. `age`/`gpg`), restrict access, store off-site,
rotate, and delete according to the family's expectations (deleted families remain in older backups until
rotation). Procedures: [`docs/operations/backup-and-restore.md`](../operations/backup-and-restore.md).
