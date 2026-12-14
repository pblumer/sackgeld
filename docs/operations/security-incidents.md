# Security incident runbook

Short, practical steps for operators and parents. Background: [security model](../architecture/security-model.md),
[authentication](../architecture/authentication.md), [privacy](../architecture/privacy.md). This is not legal
advice; if you host Sackgeld for other families, check your notification duties (e.g. Swiss nDSG, GDPR).

General rules for every incident:

- Write down what happened and when (UTC), and what you did.
- Preserve evidence before changing things: `docker compose logs app > incident-app.log`, a fresh backup
  (`deploy/backup.sh`), and screenshots of **Settings › Activity log**.
- **Never edit or delete ledger rows** (`ledger_transactions`, `ledger_postings`, `accounts.balance`). The database
  rejects it by trigger, and doing it around the triggers destroys the audit trail. Wrong entries are fixed only
  by compensating entries in the app (**Correct or reverse**, **Refund**, **Count wallet** adjustment).

## Lost or stolen device

Signing in requires the device's passkey (fingerprint, face or device PIN) or, for children's devices without
passkey, the device key stored in that browser. A stolen, unlocked child device with a device key gives access
to that child's view.

**Child's device** (a parent does this):

1. Child › **Profile & devices** › **Remove** next to the device. It is signed out immediately; sessions bound to
   the device stop working.
2. Create a new QR code for the replacement device (**Connect a device**).

**Parent's device**:

1. From another device: **Settings › Security** › **Remove** next to the lost device.
2. **Sign out everywhere else** to end all other sessions of this account.
3. No other device: sign in with a recovery code (**Lost your passkey? Sign in with a recovery code**), add a new
   passkey, remove the lost device, then **Create new codes**.
4. If the passkey was synced through a password manager/cloud account (e.g. iCloud Keychain, Google Password
   Manager), also secure that account – the passkey may be usable from other devices of that account.

## Suspected account compromise

Signs: unknown devices under **Security**, unexpected entries, requests or members, unexpected events in the
**Activity log** (e.g. `auth.*`, member or access changes, `security.csrf_rejected`).

1. On a trusted device: **Security** › **Remove** every device you do not recognise; **Sign out everywhere else**.
2. **Create new codes** (old recovery codes stop working). Store the new ones offline.
3. **Settings › Members**: deactivate unknown members; check **Who manages whom?** and **Open invitations**
   (**Revoke** anything you did not create).
4. Review entries in **History**; fix wrong ones with **Correct or reverse** (each needs a reason and stays
   visible). Cancel or reject unexpected requests.
5. If a parent account itself is untrusted and another parent exists: that parent deactivates it under
   **Members** (all devices are signed out, entries are kept) and invites the person again.
6. Operator: collect logs around the time (`request_id`s in the activity log correlate with log lines), check the
   host for compromise, rotate host credentials. If you suspect a flaw in Sackgeld, report it (see below).

## Recovery codes exposed or used up

- Exposed (photo, shared document, lost printout): **Security › Create new codes** immediately. The old codes are
  invalidated in the same step.
- Fewer than three left: Sackgeld shows **Create new codes soon.** Generate a new set and store it safely.
- Children have no recovery codes; a parent issues a new QR code instead.

## Leaked database backup or dump

A backup contains all families' financial data, display names, receipts and goal images, the activity log,
push subscriptions and the instance's VAPID key pair. Session tokens, invitation tokens, device keys and recovery
codes are stored only as SHA-256 hashes of high-entropy random values; passkeys are public keys. A leaked backup
therefore does not directly allow signing in, but it is a privacy breach concerning children.

1. Find out what leaked (which backup, encrypted or not, since when, where). An `age`/`gpg`-encrypted backup
   with an uncompromised key is not readable.
2. Stop the leak (revoke shares, delete copies, rotate storage credentials).
3. Precautionary measures:
   - Parents: **Create new codes** and review **Security** for each parent account; **Sign out everywhere else**.
   - Push: with the VAPID private key and subscription data an attacker could send push messages to subscribed
     devices (content is shown by the browser; Sackgeld's own push texts are generic). To rotate, stop the app and
     delete the VAPID keys and all push subscriptions (these tables are not part of the ledger):

     ```bash
     docker compose stop app
     docker compose exec -T db psql -U sackgeld -d sackgeld \
       -c "DELETE FROM push_subscriptions" \
       -c "DELETE FROM app_settings WHERE key IN ('vapid_public','vapid_private')"
     docker compose start app
     ```

     A new key pair is generated on first use; users re-enable push under **Profile**.
4. Inform the affected families: what data was exposed, what you did, what they should do (new recovery codes,
   watch for unusual activity). Check whether you must notify an authority.
5. Review backup handling (encryption, access, rotation); see [backup and restore](backup-and-restore.md).

## Leaked setup or invitation link

Links are single-use and expire (setup 24 h, parent invitation 72 h, device QR 15 min). If a link leaked before it
was used: revoke open invitations under **Settings › Open invitations** › **Revoke**. Setup links created with
`sackgeld-admin setup-link` cannot be revoked in the beta; they expire after 24 hours. If someone else used a
setup link, a separate (empty) family was created – it has no access to other families.

## Reporting a vulnerability

Do not open a public issue. Report privately via GitHub Security Advisories as described in
[SECURITY.md](../../SECURITY.md) (affected version, reproduction steps, impact). Only the latest release receives
security fixes.

## Ledger verification failure

`sackgeld-admin verify-ledger` exits with 1 and prints `FINDING <check>: <detail>` lines.

1. **Do not repair data by hand.** No `UPDATE`/`DELETE` on ledger tables, no direct changes to `accounts.balance`
   (it is a projection maintained by trigger).
2. Keep the app running only if needed; consider stopping it (`docker compose stop app`) to prevent further
   entries while you investigate. Take a backup of the current state and save the full output:
   `docker compose exec -T app sackgeld-admin verify-ledger > verify-$(date -u +%Y%m%dT%H%M%SZ).txt`.
3. Note which checks failed and when the last successful run was (cron output). Correlate with recent events:
   upgrade, restore, manual database access, disk-full or crash.
4. Decide:
   - **Findings appeared after manual database access or a faulty restore**: restore the last backup that
     verifies clean (test it on a separate host first, see the restore drill). Entries made after that backup
     must be re-entered by the families.
   - **Findings without an explanation**: treat as a possible bug or integrity attack. Report it privately
     (SECURITY.md) with the check names and versions, but without family data.
   - **The data is consistent but a family recorded something wrong**: that is not a verification failure; fix
     it in the app with compensating entries.
5. After the fix, `verify-ledger` must print `ledger OK` before the app is used again.
