# Changelog

All notable changes are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/)
and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0-beta.1] — draft, not yet released

### Added
- Balanced, immutable double-entry ledger with database-enforced invariants (balance trigger, immutability,
  non-negative child accounts, tenant-scoped foreign keys) and read-only verification command.
- Accounts: pocket money account, cash wallet, savings pots per goal, family system accounts.
- Pocket money automation: weekly, biweekly and monthly rules from several parents, durable scheduler with
  missed-payment recovery, DST-correct due times, idempotent execution, rule history.
- Cash: payouts, returns, child-recorded cash expenses and income, "Portemonnaie zählen" reconciliation.
- Spending: parent purchases (from pocket money or a savings goal), deposits, gifts, rewards, opening
  balances, partial refunds, reversals and corrections.
- Savings goals with automatic fixed/percent contributions, forecasts, calculator and wish list.
- Requests with approvals, reservations, execution and expiry; in-app notifications and optional Web Push.
- Families with multiple parents and children, explicit child access assignments, passkey authentication,
  QR device onboarding, device-key fallback, recovery codes, session and device management.
- Analytics, transaction search and filters, CSV and JSON export, receipt images without metadata.
- Installable PWA, German (de-CH) and English, light/dark mode.
- Docker image, Docker Compose deployment, backup and restore scripts, demo data.
