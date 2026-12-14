# Sackgeld

**Your money. Your goals. Your future.** — *Dein Geld. Deine Ziele. Deine Zukunft.*

Sackgeld is a privacy-focused, self-hosted pocket money and personal finance app for children and teenagers,
managed by their families. It records the money parents keep for a child, the cash in the child's wallet and
the money saved for goals — in a balanced, tamper-proof ledger. Sackgeld never handles real money.

> Status: **beta in development** (`v0.1.0-beta.1`). See [docs/planning/development-program.md](docs/planning/development-program.md).

## Features
- Pocket money account, cash wallet ("Portemonnaie") and savings pots — total wealth and freely available money at a glance
- Automatic weekly, biweekly or monthly pocket money from one or several parents
- Children record their own cash spending and gifts; "Portemonnaie zählen" reconciliation
- Savings goals with automatic contributions, forecasts, a savings calculator and a wish list
- Requests for cash payouts and purchases with approval, reservation and execution
- Transparent history with corrections and refunds, analytics, CSV/JSON export
- Passkey sign-in, QR-code onboarding for children's phones, no e-mail needed
- Installable PWA, German (Swiss) and English, light and dark mode
- No tracking, no ads, no third-party services

## Quick start (Docker Compose)
```bash
git clone https://github.com/pblumer/sackgeld.git
cd sackgeld/deploy
cp .env.example .env          # set SACKGELD_BASE_URL (your https URL) and SACKGELD_DOMAIN
mkdir -p secrets && chmod 700 secrets
openssl rand -hex 32 | tr -d '\n' > secrets/db_password
printf 'postgres://sackgeld:%s@db:5432/sackgeld?sslmode=disable' "$(cat secrets/db_password)" > secrets/database_url
docker compose build          # builds the image from the repository
docker compose up -d          # add --profile caddy for automatic HTTPS
docker compose exec app sackgeld-admin setup-link
```
Open the printed one-time link, create your family and register a passkey. HTTPS is required for passkeys
(except on `http://localhost`).

Full guides: [installation](docs/operations/installation.md) · [backup & restore](docs/operations/backup-and-restore.md) ·
[user guide](docs/user-guide/en/getting-started.md) · [Benutzerhandbuch](docs/user-guide/de/erste-schritte.md)

## Development
```bash
make check test                 # formatting, vet, static analysis, unit tests
SACKGELD_TEST_DATABASE_URL=postgres://… make test-integration
make run
```
See [CONTRIBUTING.md](CONTRIBUTING.md) and the mandatory rules in [AGENTS.md](AGENTS.md).

## Documentation
- Product: [docs/product](docs/product/vision.md)
- Architecture: [docs/architecture](docs/architecture/overview.md), decisions in [docs/adr](docs/adr/README.md)
- Security: [SECURITY.md](SECURITY.md) · Privacy: [docs/architecture/privacy.md](docs/architecture/privacy.md)
- Mandate: [docs/prompts/sackgeld-beta-master-prompt.md](docs/prompts/sackgeld-beta-master-prompt.md)

## License
MIT (see [LICENSE](LICENSE); licensing choice recorded as an assumption in ADR-0001).
