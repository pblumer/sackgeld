# Sackgeld

**Dein Geld. Deine Ziele. Deine Zukunft.**

Sackgeld ist eine datenschutzfreundliche, selbst gehostete Sackgeld- und Finanz-App für Kinder und
Jugendliche, verwaltet von der Familie. Sie hält fest, welches Geld die Eltern für das Kind aufbewahren,
wie viel Bargeld im Portemonnaie ist und was für Sparziele zur Seite gelegt wurde – in einem
ausgeglichenen, unveränderlichen Hauptbuch. Sackgeld bewegt nie echtes Geld.

> Stand: **Beta in Entwicklung** (`v0.1.0-beta.1`).

## Funktionen
- Sackgeldkonto, Portemonnaie und Spartöpfe – Gesamtvermögen und «Frei verfügbar» auf einen Blick
- Automatisches Sackgeld wöchentlich, alle zwei Wochen oder monatlich, auch von mehreren Elternteilen
- Kinder erfassen Bargeld-Einkäufe und Geschenke selbst; «Portemonnaie zählen»
- Sparziele mit automatischem Sparen, Prognose, Sparrechner und Wunschliste
- Anfragen für Auszahlungen und Einkäufe mit Freigabe, Reservierung und Ausführung
- Nachvollziehbarer Verlauf mit Korrekturen und Rückerstattungen, Auswertungen, Export als CSV/JSON
- Anmeldung mit Passkey, QR-Code für das Handy des Kindes, keine E-Mail-Adresse nötig
- Installierbar als App (PWA), Deutsch (Schweiz) und Englisch, hell und dunkel
- Kein Tracking, keine Werbung, keine Drittanbieter

## Schnellstart (Docker Compose)
```bash
git clone https://github.com/pblumer/sackgeld.git
cd sackgeld/deploy
cp .env.example .env          # SACKGELD_BASE_URL (deine https-Adresse) und SACKGELD_DOMAIN setzen
mkdir -p secrets && chmod 700 secrets
openssl rand -hex 32 | tr -d '\n' > secrets/db_password
printf 'postgres://sackgeld:%s@db:5432/sackgeld?sslmode=disable' "$(cat secrets/db_password)" > secrets/database_url
docker compose build          # baut das Image aus dem Repository
docker compose up -d          # mit --profile caddy für automatisches HTTPS
docker compose exec app sackgeld-admin setup-link
```
Öffne den ausgegebenen Einmal-Link, erstelle deine Familie und registriere einen Passkey. Passkeys
funktionieren nur über HTTPS (ausser auf `http://localhost`).

Anleitungen: [Benutzerhandbuch](docs/user-guide/de/erste-schritte.md) ·
[Installation (englisch)](docs/operations/installation.md) · [Datensicherung](docs/operations/backup-and-restore.md)

## Entwicklung
Siehe [CONTRIBUTING.md](CONTRIBUTING.md) und die verbindlichen Regeln in [AGENTS.md](AGENTS.md).
Technische Dokumentation ist auf Englisch.

## Lizenz
MIT (siehe [LICENSE](LICENSE); die Lizenzwahl ist in ADR-0001 als Annahme festgehalten).
