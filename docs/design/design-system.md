# Design system

Source of truth: `web/static/css/app.css` (one stylesheet, no preprocessor, no external fonts or assets),
templates in `web/templates/`, icons in `web/static/icons/sprite.svg`. Accessibility measures:
[accessibility.md](accessibility.md).

## Principles

- Mobile first, one column, large touch targets; a wider layout from 960 px.
- Server-rendered HTML with HTMX and minimal JavaScript; pages work as plain forms.
- Calm, friendly look for children and parents; money is always shown with sign and currency, never by colour
  alone.
- Everything is self-hosted (CSP `default-src 'self'`), no inline styles or scripts.

## Colour tokens

Defined as CSS custom properties on `:root`. Dark values apply with `prefers-color-scheme: dark` unless the user
chose **Light**, or always with **Dark** (`data-theme` on `<html>`, set from the profile setting
**Automatic / Light / Dark**).

| Token | Light | Dark | Use |
|---|---|---|---|
| `--bg` | `#f4f7f6` | `#0b1416` | page background |
| `--surface` | `#ffffff` | `#121f22` | cards, inputs, lists |
| `--surface-2` | `#eef3f2` | `#182a2e` | hover, secondary surfaces |
| `--text` | `#13201f` | `#e6efed` | body text |
| `--muted` | `#4d5f5d` | `#a3b5b2` | secondary text, hints |
| `--border` | `#d5dfdd` | `#2a3d40` | borders, dividers |
| `--primary` | `#0f766e` | `#2dd4bf` | brand teal: links, primary buttons, active nav |
| `--primary-strong` | `#0b5f58` | `#5eead4` | primary hover |
| `--on-primary` | `#ffffff` | `#042f2c` | text on primary |
| `--accent` | `#f59e0b` | (same) | amber: logo coin, insight icons, offline banner, savings line |
| `--in` | `#166534` | `#4ade80` | incoming amounts |
| `--out` | `#b42318` | `#fca5a5` | outgoing amounts |
| `--transfer` | `#475569` | `#cbd5e1` | transfers (wealth unchanged) |
| `--danger` / `--danger-bg` | `#b42318` / `#fdecea` | `#fca5a5` / `#3b1717` | destructive actions, errors |
| `--success-bg` | `#e7f6ec` | `#12301f` | success flash/alerts |
| `--info-bg` | `#e8f1f8` | `#13283a` | neutral alerts, next allowance |
| `--focus` | `#2563eb` | `#93c5fd` | focus outline |
| `--hero-a` / `--hero-b` | `#0f766e` / `#155e75` | `#134e4a` / `#164e63` | balance card gradient |

Fixed colours outside the tokens (same in light and dark): notification badge (`#c81e1e` on white text), status
pills (pending amber, approved/reached green, executed/purchased blue, rejected/expired red – each with dark text
on a light tint), avatar and goal-icon tints, progress gradient end `#22c55e`. The `theme-color` meta tags use
`#0f766e` (light) and `#0b1416` (dark).

Measured contrast ratios (WCAG formula, computed from the token values; not a full audit): body text on
background 15.5:1 (light) / 15.9:1 (dark); muted text on background 6.3:1 / on surface 7.9:1 (dark); primary on
surface 5.5:1 / 9.1:1; white on primary 5.5:1; in/out/transfer amounts on surface ≥ 6.5:1; status pills ≥ 8:1;
offline banner 8.5:1; goal-icon colour on its tint 4.5:1. Exception: `--border` on `--surface` is 1.4:1 (light) –
see [accessibility.md](accessibility.md#known-gaps).

## Typography

- Font stack: `system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif`; monospace
  (`ui-monospace, SFMono-Regular, Menlo, Consolas`) for codes.
- Base size `1rem`, line height 1.5; sizes in `rem` so browser text size settings apply.
- Headings: `h1` 1.5rem, `h2` 1.15rem, `h3`/`.h3` 1.05rem, `h4` 1rem. Greeting 1.6rem.
- Money: `font-variant-numeric: tabular-nums`; balance total 2.2rem / weight 800 (1.9rem below 380 px), detail
  amounts 2rem. Formatting is done server-side: `CHF 1’234.50` (de-CH), `CHF 1,234.50` (en), signed amounts as
  `+ CHF …` / `− CHF …`.

## Spacing, shape, elevation

- Spacing in `rem` (mostly .25 – 1.5rem); page padding 1rem (mobile) / 1.5rem 2rem (≥ 960 px).
- Content width: `.main` max 720 px, 980 px on wide screens with forms and cards capped at 720 px; narrow cards
  (auth, codes) 460 px.
- Radii: `--radius` 16 px (cards), `--radius-s` 10 px (inputs, small cards), pills 999 px (buttons, chips,
  status, segmented controls), balance card 20 px.
- Shadow: `--shadow` subtle two-layer shadow; flatter in dark mode.

## Layout and navigation

- **Top bar** (signed in): logo and name (link to home), child switcher for parents (`<details>` menu "Choose
  child"), notification bell with unread badge. Sticky, translucent.
- **Bottom navigation** (`.bottomnav`, height `--nav-h` 64 px, safe-area aware): five items with icon and text
  label; the current item has `aria-current="page"`, bold primary colour and an indicator bar.
  Parents: Overview, Children, History, Requests (with open-request badge), Settings.
  Children: Overview, Savings, History, Requests, Profile.
- **≥ 960 px**: the same navigation becomes a 96 px **side rail** on the left (items 72 px high, indicator on the
  left edge), the body gets left padding instead of bottom padding.
- Offline banner: sticky amber bar at the top (`role="status"`).
- Print: navigation, top bar, footer and buttons are hidden.

## Components

| Component | Classes | Notes |
|---|---|---|
| Balance card | `.balance-card`, `.balance-total`, `.balance-split`, `.balance-free` | gradient hero with total wealth, three linked tiles (account, wallet, savings) and the available/reserved line |
| Action grid | `.action-grid` | 4 columns (2 below 380 px); icon + text tiles, min height 84 px |
| Cards / sections | `.card`, `.card.narrow`, `.section`, `.section-head`, `.pagehead`, `.back` | page header with 44 px back button |
| Transaction list | `.txlist`, `.tx`, `.tx-icon`, `.tx-amount`, `.amount-in/out/transfer` | rows ≥ 56 px; description, date · type, signed amount |
| Key/value | `.kv`, `.kv-strong` | detail pages (entry, request, count result) |
| Forms | `.form`, `.field`, `.hint`, `.field-error`, `.money-input`, `.check`, `.radio`, `.segmented`, `.cat-grid`, `.icon-grid`, `details.more-fields` | inputs ≥ 48 px high; money input with fixed "CHF" prefix and large bold digits; optional fields under "More options" |
| Buttons | `.btn`, `.btn-primary`, `.btn-danger`, `.btn-small`, `.btn-block`, `.btn.on` | pill shape, ≥ 48 px (small: 40 px); `data-once` disables after submit, `data-confirm` asks before destructive actions |
| Alerts | `.flash`, `.flash-error`, `.alert`, `.alert-error`, `.alert-success` | always icon + text |
| Status pill | `.status`, `.status-<state>` | text label of request/goal state |
| Menus | `.menu`, `.menu-item`, `.menu-item.danger` | settings/profile link lists, ≥ 56 px rows with chevron |
| Goals | `.goal-list`, `.goal-card`, `.goal-icon`, `progress`, `.goal-hero` | progress bar with text percentage |
| Insights | `.period-tabs`, `.stat-grid`, `.chart-card`, `.bars-table`, `.chart-legend` | inline SVG charts plus text summary and tables |
| Chips | `.chip`, `.quick-actions` | quick actions on parent child cards (≥ 40 px) |
| Avatars | `.avatar`, `.avatar-<name>` | icon on tinted circle; decorative (`aria-hidden`) |
| Codes / QR | `.codes`, `.qr-box`, `.qr`, `.copy-row` | recovery codes in two columns; QR max 280 px with copyable link |

## Icons

`web/static/icons/sprite.svg` (78 symbols), used via `<svg class="icon"><use href="…#name"></svg>`. Icons are
1.25em, decorative (`aria-hidden="true"`, `focusable="false"`) and always accompanied by visible text or an
`aria-label` on the control. App icons: `icon.svg`, `icon-192.png`, `icon-512.png`, `maskable-512.png`,
`badge-96.png` (push badge).

## Motion

There are no CSS transitions or animations in the stylesheet; `prefers-reduced-motion: reduce` additionally
disables any transition, animation and smooth scrolling.
