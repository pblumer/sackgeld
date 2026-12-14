# Security policy

## Supported versions
Only the latest release (currently the `0.1.x` beta line) receives security fixes.

## Reporting a vulnerability
Please **do not** open a public issue. Report privately via GitHub's
"Report a vulnerability" (Security Advisories) on https://github.com/pblumer/sackgeld.
Include affected version, reproduction steps and impact. We aim to acknowledge within 7 days and to
publish a fix and advisory once users can update. Please avoid accessing other people's data and never test
against installations you do not operate.

## Scope highlights
Of particular interest: ledger integrity bypasses (negative balances, duplicate payments, editing history),
authorization or cross-family access, authentication/passkey/recovery flaws, invitation replay, CSRF/XSS,
upload handling, information leaks in logs, push payloads or caches.

## Security design
See [docs/architecture/security-model.md](docs/architecture/security-model.md),
[authentication](docs/architecture/authentication.md) and
[authorization](docs/architecture/authorization-and-tenant-isolation.md).

## Operator responsibilities
Serve only over HTTPS, keep the host and images updated, protect `.env` and backups (encrypt them), never
enable demo mode in production, and run `sackgeld-admin verify-ledger` after upgrades and restores.
