# Beta scope (v0.1.0-beta.1)

## In scope
Everything in [functional-requirements.md](functional-requirements.md): families and identity, ledger and
accounts, pocket money automation, cash and spending, savings and wishes, requests and approvals,
notifications (in-app + optional Web Push), categories, history, analytics, export, attachments, PWA,
de-CH/en, light/dark mode, Docker Compose deployment, backup/restore, demo data.

## Explicitly excluded (mandate §35)
Real bank integration, Open Banking, payment processing, credit/debit cards, TWINT, cryptocurrency,
investments, loans, real interest, foreign exchange, native iOS/Android/Apple Watch apps, external AI,
AI financial advice, receipt OCR, social media, family chat, advertising, affiliate marketing, commercial
tracking, subscription payments, complex chore management, offline financial synchronization, public family
discovery, financial settlements between parents.

## Known beta constraints (by design)
- CHF only; one currency per family.
- A user belongs to exactly one family.
- Savings pots hold parent-managed money only; cash must be returned before saving it.
- Financial writes need connectivity.
- API authentication is cookie-based (no bearer tokens for native clients yet).

## Future enhancements (not committed)
- Bearer-token API auth and native clients.
- Additional currencies per family.
- Parent-to-parent contribution reports (informational, no settlement).
- Simple chore-linked rewards (without complex task management).
- Additional languages (fr-CH, it-CH).
- Interest simulation for teaching (no real interest).
- Scheduled reports by e-mail (opt-in, self-hosted SMTP).
- Multi-family membership for caregivers.
