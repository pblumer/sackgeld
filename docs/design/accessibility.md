# Accessibility

Target: **WCAG 2.2 level AA** (AGENTS.md §7). This page lists what is implemented in the code today and, just as
importantly, what has **not** been verified. Sackgeld makes no conformance claim.

## Implemented measures

### Structure and language
- `<html lang>` is `de-CH` or `en` according to the user's language.
- Every page has one `<h1>`, sections use `h2`/`h3`; landmark elements `header`, `main#main`, `nav`, `footer`.
- **Skip link** "Zum Inhalt springen" / "Skip to content" as the first focusable element; it becomes visible on
  focus and jumps to `<main id="main" tabindex="-1">`.
- Navigation has an accessible name (`aria-label` "Main navigation"); the current page is marked with
  `aria-current="page"`, the selected child in the child switcher with `aria-current="true"`.
- Lists styled without bullets keep list semantics (`role="list"`).
- Page titles: `<title>` is "<page> · Sackgeld".

### Forms
- Every input has a visible `<label for>`; radio/checkbox groups use `<fieldset>` with `<legend>`. Visually hidden
  labels are used only where the context is visible (e.g. icon pickers, footer language select, invitation link).
- Optional fields are marked "(optional)" in text.
- Field errors: `aria-invalid="true"` plus `aria-describedby` pointing to the error text; form-level errors and
  flash messages use `role="alert"`, success flashes `role="status"`.
- Hints are rendered as text below fields (some are linked via `aria-describedby`).
- Money inputs use `inputmode="decimal"`; the "CHF" prefix is `aria-hidden` because the label already names the
  field.
- Destructive actions ask for confirmation (`data-confirm`), and double submission is prevented (`data-once`).
- The savings calculator result is an `aria-live="polite"` region.
- After passkey setup, focus moves to the recovery-code panel.

### Keyboard and focus
- All controls are native links, buttons, inputs, `<details>`/`<summary>` – no custom widgets needing scripted
  keyboard handling.
- Visible focus indicator: `:focus-visible` 3 px outline in `--focus` (blue; light blue in dark mode) with 2 px
  offset; inputs show a focus ring and border colour; custom radio/checkbox tiles (segmented controls, category
  and icon pickers) show the outline on the visually hidden input's label.
- Balance tiles are links whose focus ring is drawn around the whole tile.

### Touch targets
- Buttons and inputs are at least 48 px high (small buttons 40 px), menu and transaction rows at least 56 px,
  bottom navigation items 64 px, back/notification buttons 44 × 44 px, chips and period tabs 40 px. This exceeds
  WCAG 2.2 SC 2.5.8 (24 × 24 px).

### Text alternatives and non-colour cues
- Decorative icons are `aria-hidden="true"`; every icon is accompanied by visible text, or the control has an
  `aria-label` (back buttons, notification bell with unread count, request badge with count, parent/child access
  toggles with `aria-pressed`).
- Amounts are never distinguished by colour alone: they carry a sign (`+ CHF …` / `− CHF …`) and the transaction
  type in text; transfers are explained in text.
- Request and goal states are text pills ("Waiting", "Approved", …), not colour dots.
- Progress bars have `aria-label` with the percentage and the percentage/amounts are also shown as text.
- Charts (inline SVG) have `role="img"` and an `aria-label`; the wealth chart has a text summary, the spending bars
  have `<title>` per bar, and the category breakdown is a real table with caption and row headers. The legend uses
  a dashed vs. solid line in addition to colour.
- Receipt and goal images have descriptive `alt` text.
- The offline state is announced with a `role="status"` banner in text, not only by disabled buttons.

### Visual settings
- Light and dark themes (system default or user choice), `color-scheme` declared.
- Sizes in `rem`; text scales with browser settings; `text-size-adjust: 100%` prevents automatic inflation on iOS.
- `prefers-reduced-motion: reduce` disables transitions, animations and smooth scrolling (the stylesheet defines
  none by default).
- `forced-colors: active` (Windows high contrast): buttons, chips and segmented options get a system-colour border,
  progress bars a border.
- Token contrast ratios are listed in [design-system.md](design-system.md#colour-tokens); text tokens meet 4.5:1 in
  both themes.

### Content
- Plain, short language; child-facing texts address the child directly ("du"/"you").
- Swiss German conventions in the German locale (no ß, `’` thousands separator).
- Time limits: invitation links show their expiry time in text; no session timeouts interrupt form filling
  (sessions expire after 30 days of inactivity).

## Known gaps

- **Input border contrast**: `--border` (`#d5dfdd`) on white is about 1.4:1, below the 3:1 non-text contrast of
  SC 1.4.11 for input boundaries (light theme). Inputs are identifiable by their labels and placement, but the
  border should be darkened.
- Status pills, avatar and goal-icon tints use fixed light colours that are not adapted for dark mode (contrast of
  their own text is still ≥ 4.5:1).
- Field hints are not consistently linked with `aria-describedby`.
- Passkey dialogs are provided by the browser/OS and are outside Sackgeld's control.
- `data-confirm` uses the browser's native `confirm()` dialog.

## Not yet verified

- **No screen-reader testing** has been done on physical devices (VoiceOver on iOS/macOS, TalkBack on Android,
  NVDA/JAWS on Windows).
- No automated accessibility scan (e.g. axe) runs in CI; the Playwright end-to-end tests (mobile "Pixel 7" and
  desktop Chrome) check user journeys and console errors, not accessibility rules.
- No manual keyboard-only walkthrough of every page has been recorded.
- No testing with 200 %/400 % zoom or reflow at 320 CSS px has been recorded.
- No usability testing with children.
- Contrast was computed from token values, not measured on rendered pages (e.g. text on the balance-card
  gradient, focus ring on all backgrounds).

Findings should be recorded in `docs/planning/development-program.md` once verification has been done.
