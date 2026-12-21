# Design and desktop UX

Design tokens and themes, WCAG 2.2 AA accessibility, locale catalogs and exact `Intl` formatting for Go minor-unit money strings, native Wails window behavior, and explicit visual decisions for data screens.

Contents:

1. [UI-08 Design tokens and themes](#ui-08-design-tokens-and-themes)
2. [UI-09 WCAG 2.2 AA](#ui-09-wcag-22-aa)
3. [UI-10 Catalogs and Intl](#ui-10-catalogs-and-intl)
4. [UI-13 Desktop windows behave natively](#ui-13-desktop-windows-behave-natively)
5. [UI-14 Named design decisions](#ui-14-named-design-decisions)
6. [Pitfalls](#pitfalls)

## UI-08 Design tokens and themes

Define every color, spacing step, font size, radius and motion duration as CSS custom properties in `src/styles/tokens.css`, named by semantic role (`--color-text-muted`, `--space-3`), never by raw color (`--grey-500`). Components reference tokens exclusively. Follow the user's system theme via `@media (prefers-color-scheme: dark)` first, with an optional persisted `data-theme` override applied before first paint, and set `color-scheme: light dark` so native scrollbars and form inputs match.

**Bad**: hard-coded values scattered across components and dark mode reachable only by a manual class.

```css
.order-row { color: #333; padding: 12px 16px; border-radius: 9999px; }
body.dark .order-row { color: #eee; }
```

**Good**: semantic tokens in `src/styles/tokens.css` supporting system light/dark mode and reduced motion.

```css
/* src/styles/tokens.css */
:root {
  color-scheme: light dark;
  --font-ui: system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
  --font-mono: ui-monospace, "SF Mono", Menlo, Consolas, monospace;
  --text-sm: 0.8125rem; --text-md: 0.875rem; --text-lg: 1rem;
  --space-1: 4px; --space-2: 8px; --space-3: 12px; --space-4: 16px; --space-6: 24px;
  --radius-sm: 4px; --radius-md: 6px;
  --duration-fast: 120ms;
  --color-bg: #ffffff;        --color-surface: #f6f7f9;   --color-border: #d4d8de;
  --color-text: #1b1f24;      --color-text-muted: #57606a;
  --color-accent: #0b5cad;    --color-on-accent: #ffffff;
  --color-danger: #b42318;    --color-success: #1a7f37;   --color-warning: #8a5300;
  --color-focus: #0b5cad;
}

@media (prefers-color-scheme: dark) {
  :root:not([data-theme="light"]) {
    --color-bg: #0f1216;      --color-surface: #171b21;   --color-border: #30363d;
    --color-text: #e6edf3;    --color-text-muted: #9da7b3;
    --color-accent: #4c9bf0;  --color-on-accent: #0f1216;
    --color-danger: #f47067;  --color-success: #57ab5a;   --color-warning: #d29922;
    --color-focus: #4c9bf0;
  }
}
:root[data-theme="dark"] { /* identical dark token values for the user's stored override */ }

@media (prefers-reduced-motion: reduce) {
  :root { --duration-fast: 0ms; }
}
```

```css
.order-row { color: var(--color-text); padding: var(--space-2) var(--space-3); border-radius: var(--radius-sm); }
```

## UI-09 WCAG 2.2 AA

Build accessibility in from the start rather than retrofitting it:

| Requirement | Concrete check | WCAG SC |
|---|---|---|
| Semantics | `<button type="button">` for actions, `<a href>` for navigation, `<table>` with `<th scope>`, `<main>`/`<nav>` landmarks, one `<h1>` | 1.3.1, 4.1.2 |
| Labels | visible `<label for>` on every input; `aria-label` on icon-only buttons; `aria-describedby` linking errors and help (UI-04) | 3.3.2, 4.1.2 |
| Keyboard | every action reachable and operable by keyboard without traps; modal dialogs trap focus and restore it on close | 2.1.1, 2.4.3 |
| Focus visible | `:focus-visible` outline ≥ 2 px in `--color-focus`, never suppressed, never hidden beneath sticky bars | 2.4.7, 2.4.11 |
| Contrast | text ≥ 4.5:1 (3:1 at 18.66 px bold / 24 px), controls and focus rings ≥ 3:1 in both themes | 1.4.3, 1.4.11 |
| Not color alone | statuses, errors and search matches include text, labeled icons or semantic elements (`<mark>`) | 1.4.1 |
| Target size | interactive controls ≥ 24×24 CSS px (or non-overlapping 24 px spacing) | 2.5.8 |
| Motion | transitions collapse to `0ms` under `prefers-reduced-motion` | 2.3.3 |

**Bad**: clickable `div`, color-only status dot, focus outline stripped.

```html
<div class="status" style="background: green" onclick="openOrder(id)"></div>
<style>*:focus { outline: none; }</style>
```

**Good**: semantic controls, text plus color for status, visible focus ring.

```html
<td><a href="/orders/0194…">0194…</a></td>
<td><span class="status status--shipped">Shipped</span></td>
<style>
  :focus-visible { outline: 2px solid var(--color-focus); outline-offset: 2px; }
  .status--shipped { color: var(--color-success); }
</style>
```

Verify every core flow with keyboard-only navigation, an OS screen reader (VoiceOver, Narrator, Orca) and automated `axe-core` tests.

## UI-10 Catalogs and Intl

Load all user-facing strings from per-locale message catalogs keyed by stable codes (`order.invalid_transition`, `field.reason.too_long`, `order.status.shipped`) using ICU MessageFormat placeholders and plural rules — never string concatenation. Format numbers, money and RFC 3339 timestamps with `Intl` in the user's locale. Never compute order totals in JavaScript with floats; render the Go backend's exact `total_cents` decimal string using `BigInt` arithmetic so large amounts preserve every cent (DOM-14, UI-01).

**Bad**: concatenated English plurals, floating-point money math, raw timestamp slicing.

```ts
label.textContent = "You have " + count + " order" + (count === 1 ? "" : "s");
total.textContent = "$" + (lines.reduce((sum, l) => sum + Number(l.unit_price_cents) * l.quantity, 0) / 100).toFixed(2);
placed.textContent = order.placed_at.slice(0, 10);
```

**Good**: ICU catalog lookup, exact `BigInt` minor-unit formatting via `Intl.NumberFormat.formatToParts`, and localized date formatting.

```ts
// en.json: { "orders.count": "{count, plural, =0 {No orders} one {# order} other {# orders}}" }
label.textContent = t("orders.count", { count: page.total });

function formatCents(cents: string, currency: string, locale: string): string {
  const units = BigInt(cents); // the model accepts nonnegative amounts in cents
  const money = new Intl.NumberFormat(locale, { style: "currency", currency: currency.toUpperCase() });
  const fraction = new Intl.NumberFormat(locale, { minimumIntegerDigits: 2 }).format(units % 100n);
  return money.formatToParts(units / 100n)
    .map(part => part.type === "fraction" ? fraction : part.value).join("");
}

total.textContent = formatCents(order.total_cents, order.currency, locale);

const date = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short" });
placed.textContent = date.format(new Date(order.placed_at));
```

Keep integers exact across JSON and display: even `Number.MAX_SAFE_INTEGER / 100` rounds the final cent in IEEE 754 floats. For currencies whose minor-unit exponent differs from 2, pass the currency's minor-unit exponent from Go instead of hard-coding `100n`.

## UI-13 Desktop windows behave natively

A Wails webview should feel like a native desktop application, not a browser tab stripped of its address bar:

- **Native menus and accelerators**: register primary actions (`New Order` Cmd/Ctrl+N, `Find` Cmd/Ctrl+F, `Close` Cmd/Ctrl+W, `Quit` Cmd/Ctrl+Q) through Wails's native menu API so they appear in the OS menu bar and accessibility tree and fire only while the app is focused.
- **Restored window bounds**: save and restore window position, dimensions and maximized state in local app settings (`os.Root` in `internal/desktop`, DSK-11), clamping to visible monitors on startup.
- **File dialogs opened by Go**: trigger export or import actions through bound Go methods that call `runtime.SaveFileDialog` / `OpenFileDialog` (DSK-07); the webview never chooses or sends a file path.
- **External links in the system browser**: buttons send a closed `HelpTopic` through `help.open(topic)` (UI-02) so Go resolves the allowlisted URL and calls `runtime.BrowserOpenURL` (DSK-07, DSK-10). Never let the webview navigate away from the bundled app origin.
- **Native chrome polish**: disable accidental text selection (`user-select: none`) on toolbar buttons and chrome labels while keeping data cells selectable, suppress browser-style default context menus on chrome areas, and respect OS scrollbars and focus rings.

## UI-14 Named design decisions

Write down visual defaults explicitly so data screens stay legible and consistent instead of falling back to generic marketing aesthetics:

| Decision | Default |
|---|---|
| Typeface | system font stack (`--font-ui`): native rendering, zero web-font download latency |
| Numbers | `font-variant-numeric: tabular-nums` and `text-align: end` in table amount columns |
| Color | neutral surfaces for layout, one `--color-accent` for primary action and selection, semantic tokens only for status |
| Status | explicit word plus semantic color (`Shipped` in `--color-success`), never a dot alone |
| Density | 32–40 px rows, `--text-md` body, compact padding sized for scanning tables |
| Shape | small radii (`--radius-sm`), 1 px hairline borders, minimal or no shadows |
| Hierarchy | typography weight and alignment before color; one primary button per view |

Keep these generic patterns out of data screens:
- gradient heroes or oversized banners above tables
- frosted-glass or blurred cards
- pill-shaped buttons and chips everywhere
- cream or beige backgrounds
- emoji used as UI icons
- numbered section labels ("01 — Orders")
- decorative empty-state illustrations pushing the primary action below the fold

**Good**: compact, scan-friendly orders table.

```css
.orders { width: 100%; border-collapse: collapse; font: var(--text-md) / 1.4 var(--font-ui); }
.orders th { text-align: start; color: var(--color-text-muted); font-weight: 600; border-bottom: 1px solid var(--color-border); }
.orders td { padding: var(--space-2) var(--space-3); border-bottom: 1px solid var(--color-border); }
.orders td.amount { text-align: end; font-variant-numeric: tabular-nums; }
```

## Pitfalls

- Naming tokens by appearance (`--blue-600`): breaks semantically as soon as dark mode changes its value (UI-08).
- Applying the stored `data-theme` attribute after first paint: causes a bright flash on every desktop launch (UI-08).
- Removing `:focus-visible` outlines with `outline: none` and relying on a low-contrast color change: fails WCAG 2.4.11 (UI-09).
- Putting `onclick` and `aria-label` on a `<div>` instead of a `<button>`: unreachable by keyboard activation (UI-09).
- Instantiating `new Intl.NumberFormat(...)` inside a 500-row render loop: cache formatters per `(locale, currency)` pair (UI-10).
- Binding menu accelerators as global OS hotkeys: intercepts shortcuts while the user works in other apps (UI-13).
