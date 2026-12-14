# ADR-0014: Internationalization

- Status: Accepted
- Date: 2026-12-14

## Context
The primary audience is Swiss (de-CH); English is required as a second language.

## Decision
- Locales `de-CH` (default) and `en`. Message catalogues are JSON files in `web/locales/` embedded in the
  binary; templates use a `t` function with keys; missing keys fail tests.
- Swiss conventions: ä/ö/ü, never ß; terminology Sackgeld, Guthaben, Portemonnaie, Sparziel, Auszahlung,
  Einkauf, Gutschrift, Abbuchung, Verlauf, Frei verfügbar, Gesamtvermögen.
- Amounts: de-CH `CHF 1’234.50`, en `CHF 1,234.50` (`internal/money.Format`). Dates localized per locale.
- Currency is explicit in the data model (`currency char(3)`), restricted to CHF by constraint in the beta.
  No conversion or mixed currencies.
- User preference stored per user; families have a default locale.

## Considered alternatives
- gettext/PO files (extra tooling), browser-side i18n (strings in JS).

## Rationale
Small, explicit, testable catalogue without dependencies.

## Consequences
New UI strings require entries in both catalogues.

## Risks
Untranslated keys; mitigated by a catalogue completeness test.

## Related decisions
ADR-0002.
