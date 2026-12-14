# ADR-0003: Progressive Web App

- Status: Accepted
- Date: 2026-12-14

## Context
Children use smartphones (iOS and Android); families must not need app stores, developer accounts or
separate code bases.

## Decision
Ship Sackgeld as an installable Progressive Web App: web app manifest, maskable icons, standalone
display, theme colours, a service worker, an offline fallback page and device-specific installation
guidance. The UI is server-rendered (Go templates) and progressively enhanced with HTMX. Native apps are
out of scope for the beta; the `/api/v1` JSON API keeps the door open.

## Considered alternatives
- Native iOS/Android apps (two code bases, store review, costs).
- Cross-platform frameworks (Flutter/React Native) — still require store distribution.
- JavaScript SPA (React/Vue): larger bundles, duplicated validation, client-side state for money.

## Rationale
One code base, instant updates, no store, works on every modern browser; server rendering keeps
business logic on the server.

## Consequences
Push on iOS requires the app to be installed to the home screen (iOS 16.4+). Some native capabilities
(background sync) are unavailable — acceptable since offline writes are excluded (ADR-0018).

## Risks
Browser differences in PWA support; documented in the installation guide and covered by manual device
tests.

## Related decisions
ADR-0012, ADR-0017, ADR-0018.
