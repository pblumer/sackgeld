# Backup and restore

Procedures for the Docker Compose deployment in `deploy/`. Design and rationale (what must be backed up, why
restores never pay allowance twice): [architecture/backup-and-restore.md](../architecture/backup-and-restore.md).

## What a backup contains

| Item | Source | In `backup.sh`? |
|---|---|---|
| PostgreSQL database | `db` service (`pg_dump --format=custom --no-owner`) | yes, `db.dump` |
| Attachments (receipts, goal images) | app data volume (`/data`) | yes, `data.tar` |
| `deploy/.env`, `deploy/secrets/` | host files | **no** – back them up separately |

The database includes all families, the ledger, rules, requests, hashed credentials and the instance's Web Push
VAPID key pair (`app_settings`). Keep `SACKGELD_BASE_URL` (in `.env`) with the backup: passkeys only keep working
after a restore if the same domain is used.

## Creating a backup

Run from the `deploy/` directory. The script calls `docker compose` and reads the attachments through the
volumes of this project's `app` container (`--volumes-from`), so it works with any Compose project name:

```bash
cd deploy
./backup.sh                 # writes to ./backups/sackgeld-<UTC timestamp>/
./backup.sh /srv/backups    # or to another target directory
```

The script:

1. creates `<target>/sackgeld-YYYYMMDDTHHMMSSZ/` and sets mode 700 on the target and backup directory;
2. dumps the database from the running `db` container to `db.dump`;
3. archives the app data volume read-only with a temporary `alpine:3` container to `data.tar`
   (the image is pulled on first use);
4. writes `SHA256SUMS` for both files.

The app keeps running. The database dump is a consistent snapshot; the attachment archive is taken afterwards,
so an image uploaded or deleted between the two steps can be missing or orphaned. Orphaned files are removed by
the hourly cleanup job. Prefer quiet hours for scheduled backups.

### Schedule

Example: daily at 02:30 with a root cron job or systemd timer (adapt paths):

```cron
30 2 * * * cd /opt/sackgeld/deploy && ./backup.sh /srv/backups/sackgeld >> /var/log/sackgeld-backup.log 2>&1
```

`backup.sh` does not rotate old backups. Add your own rotation (e.g. keep 7 daily, 4 weekly, 6 monthly) and tell
the families how long deleted data survives in backups: a deleted family remains in older backups until they are
rotated out.

### Encryption and off-site copy

Backups contain children's financial data and receipts. Do not store them unencrypted outside the server.

- Encrypt before copying off-site, for example with [age](https://age-encryption.org/):

  ```bash
  B=/srv/backups/sackgeld/sackgeld-20261214T023000Z
  tar -C "$(dirname "$B")" -cf - "$(basename "$B")" | age -r <recipient-public-key> > "$B.tar.age"
  ```

  or `gpg --encrypt`. Keep the private key **off** the server and test that you can decrypt.
- Copy the encrypted file to a second location (another machine, external disk, storage provider in an
  appropriate jurisdiction). Tools such as `rsync`, `rclone` or `restic` work; Sackgeld itself does not upload
  anything.
- Back up `deploy/.env` and `deploy/secrets/` the same way (encrypted).

## Verifying a backup

```bash
./restore.sh --verify ./backups/sackgeld-20261214T023000Z
```

This only checks the SHA-256 checksums and changes nothing. It does not prove that the dump restores; for that,
run a restore drill.

## Restoring

`restore.sh` **replaces all current Sackgeld data** of this Compose project with the backup.

Prerequisites: the `db` and `app` containers exist (run `docker compose up -d` once on a fresh host; an empty
database is fine), `.env` and `secrets/` are in place and `SACKGELD_BASE_URL` matches the domain used when the
backup was taken.

```bash
cd deploy
./restore.sh ./backups/sackgeld-20261214T023000Z
# type RESTORE to confirm
```

The script:

1. verifies the checksums (aborts on mismatch);
2. asks for the confirmation word `RESTORE`;
3. stops `app`;
4. drops and recreates the `sackgeld` database (`DROP DATABASE … WITH (FORCE)`), then runs `pg_restore`
   with `--exit-on-error`;
5. empties the app data volume, extracts `data.tar` and sets ownership to UID 65532;
6. starts `app` (migrations bring an older backup up to the current schema) and waits until it answers;
7. runs `sackgeld-admin verify-ledger`.

After restoring an older backup the scheduler catches up allowance payments that fell due since the backup was
taken; dates already recorded as paid in the restored data are never paid twice. Everything recorded after the
backup (entries, devices, sessions) is gone; users whose passkeys were registered after the backup must use a
recovery code or a new QR code.

Restoring a backup into a database whose VAPID keys differ from the ones browsers subscribed with (e.g. a backup
from another instance) means existing push subscriptions stop working; users re-enable push in **Profile**.

## Restore drill

Test restores regularly (e.g. quarterly and after each upgrade) on a separate host or a separate Compose
project, never on production:

1. Copy `deploy/` (with a **test** `.env` and test secrets) to a test machine; use a test domain or
   `SACKGELD_ENV=development` with `SACKGELD_BASE_URL=http://localhost:8080`.
2. A separate host is safest. On the same host, use a separate copy of `deploy/` with its own project name
   (`COMPOSE_PROJECT_NAME`); the scripts only touch the volumes of the project they are run in.
3. `docker compose up -d`, decrypt the backup, `./restore.sh --verify <dir>`, `./restore.sh <dir>`.
4. Check: `verify-ledger` prints `ledger OK`, `/readyz` returns ready, a parent can sign in with a recovery code
   (on a test domain, passkeys from production do not work), balances and receipts look plausible.
5. Record date, backup used, duration and result.

CI runs `scripts/backup-roundtrip.sh`, which dumps a database with demo data, restores it into a fresh database,
runs `verify-ledger` and compares all account balances. It covers the database only (no attachments) and does
not execute `deploy/backup.sh` or `deploy/restore.sh` themselves, so the drill above remains necessary.

## After any restore

- `sackgeld-admin verify-ledger` must report `ledger OK`. If not, follow
  [security incidents › ledger verification failure](security-incidents.md#ledger-verification-failure).
- Ask parents to review **Settings › Security** (devices) and the **Activity log**.
