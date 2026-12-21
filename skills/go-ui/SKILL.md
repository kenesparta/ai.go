---
name: go-ui
description: Builds frontends for Go apps. Use when implementing or reviewing a Wails webview or browser client for a Go API, including tygo or Wails generated TypeScript bindings, forms, error states, WCAG accessibility and design tokens. Use go-desktop for Go commands and Wails wiring.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Go app frontends

Rules for the frontend running in the Wails webview of `cmd/desktop/ui`, or in the browser against `cmd/api` under `web/`. Backend contracts are fixed elsewhere: RFC 9457 problem details with stable `code` and `fields` (ADP-28, ADP-29), the desktop `CommandError` carrying the same contract (DSK-04), and `PageResponse` (APP-16). This skill keeps the frontend faithful to those contracts. Examples use plain TypeScript with no framework, and every rule applies equally to React, Svelte, Vue or Solid. In an existing project, its framework and patterns (naming, layout) win and this skill decides the rules. The shared conventions win over this skill. Wire types (UI-01) and DTO names match the shared example model. Set up lintable rules as build errors from day one (`checks.md`), because review only catches mistakes someone notices.

## Where things go

| Piece | Lives in |
|---|---|
| The desktop frontend (its own `package.json`, built into `ui/dist`) | `cmd/desktop/ui/` |
| A browser frontend for `cmd/api` | `web/` at the module root (`cmd/` holds Go entrypoints) |
| Generated wire types, committed and drift-checked | `<frontend>/src/bindings/`, generated from Go DTOs by `tygo` or Wails |
| The single client module per backend, plus `AppError` | `<frontend>/src/api/` (`client.ts`, `errors.ts`) |
| Design tokens and light/dark themes | `<frontend>/src/styles/tokens.css` |
| Message catalogs, by locale | `<frontend>/src/i18n/<locale>.json` |

## Rules

### Wire contract

- **UI-01** Generate wire types from Go DTOs (`tygo` for HTTP APIs, Wails bindings for desktop), commit them, and drift-check every filename and byte against a clean generation locally and in CI; never hand-write wire types. Serialize money as exact decimal strings of minor units, use `number` for other 64-bit integers only within JavaScript's safe integer range, and send timestamps as RFC 3339 strings. [→ details](references/client.md#ui-01-generated-wire-types)
- **UI-02** Route every backend call through one client module per backend — the only code that calls `fetch` or Wails generated bindings. Set deadlines (`AbortSignal.timeout`), abort superseded requests, discard stale responses, and normalize transport and decoding failures to `AppError { kind, code, fields }`. [→ details](references/client.md#ui-02-one-client-module-per-backend)
- **UI-03** Handle errors by `code`, never by parsing `title`, `detail` or prose; fall back on `kind` or HTTP status for an unknown code. Stable codes survive backend copy edits. [→ details](references/client.md#ui-03-errors-by-code)
- **UI-04** Map 422 `fields` onto form controls by DTO field name with each `reason` translated, plus a form-wide fallback when `fields` is empty. Client-side checks mirror server limits for fast feedback but never replace or hide the server's response (ADP-29). [→ details](references/client.md#ui-04-server-field-errors-on-forms)

### Views

- **UI-05** Render four explicit states for every async view: loading, empty, error (with Retry only when safe to repeat) and success. [→ details](references/views.md#ui-05-four-states)
- **UI-06** Update optimistically only for idempotent operations, rolling back only on a definitive refusal. Keep pending writes disabled and reconcile uncertain results with a fresh read before allowing another submission (ADP-07). [→ details](references/views.md#ui-06-optimistic-only-when-idempotent)
- **UI-07** Hide affordances a role lacks, but never decide access in the UI: the Go server enforces every call and the UI handles 403 and 404 (SEC-02, SEC-04, SEC-22). Browser sessions use a same-origin `HttpOnly` cookie adapter protected by `http.NewCrossOriginProtection()` (SEC-24); desktop tokens stay in Go and the OS keychain (DSK-12), never readable by script. [→ details](references/views.md#ui-07-the-ui-never-decides-access)
- **UI-15** Render server and user text as text, never as HTML: no `innerHTML` or raw-HTML template escape hatch (`dangerouslySetInnerHTML`, `v-html`, `{@html}`) on data. In a Wails webview, XSS can call every bound Go method (DSK-10). [→ details](references/client.md#ui-15-text-never-html)
- **UI-11** Paginate long lists (`PageResponse`) or virtualize them; never load an entire collection into the browser or webview to filter or count it (APP-16). [→ details](references/views.md#ui-11-pages-not-collections)
- **UI-12** Enforce a frontend memory and bundle budget in CI (`size-limit`), cap client caches, and clean up every subscription, Wails `EventsOn` unsubscribe handle, timer and `AbortController` even on early unmount (DSK-16). [→ details](references/views.md#ui-12-a-frontend-memory-budget)

### Design

- **UI-08** Define design tokens as CSS custom properties in `tokens.css` for color, spacing, type, radius and motion; components consume tokens, never raw values. Follow `prefers-color-scheme` for light and dark themes with a stored override. [→ details](references/design.md#ui-08-design-tokens-and-themes)
- **UI-09** Meet WCAG 2.2 AA:
  - semantic HTML and a visible label for every control
  - visible unobscured focus (`:focus-visible`) and a keyboard path for every action
  - contrast of 4.5:1 for text and 3:1 for controls and focus rings
  - targets of at least 24×24 CSS px
  - no meaning by color alone
  - `prefers-reduced-motion` honored

  [→ details](references/design.md#ui-09-wcag-22-aa)
- **UI-10** Source all copy from locale catalogs keyed by error `code`, field `reason` and status — never concatenated fragments. Format numbers, money and dates with `Intl` in the user's locale, displaying the server's exact `total_cents` string without floating-point division (ADP-28, DOM-14). [→ details](references/design.md#ui-10-catalogs-and-intl)
- **UI-14** Write down concrete visual decisions for data screens:
  - system font stack and `tabular-nums` right-aligned totals in tables
  - one accent color and status as text plus color
  - compact density fit for scanning data
  - none of these generic patterns: gradient heroes, glass cards, pill buttons everywhere, cream backgrounds, emoji icons, numbered section labels

  [→ details](references/design.md#ui-14-named-design-decisions)

### Desktop UX

- **UI-13** Make Wails desktop windows behave like native apps: native menus and accelerators for main actions, saved window bounds, file dialogs opened by Go (DSK-07), and external links opened in the system browser via allowlisted topics (DSK-10). [→ details](references/design.md#ui-13-desktop-windows-behave-natively)

## Review checklist

- Wire: UI-01 (`tygo`/Wails generated types, `string` cents, drift check), UI-02 (one client module, deadlines, aborts), UI-03 (switch on `code`), UI-04 (422 `fields` mapped + fallback)
- Trust: UI-07 (no access check in UI, no readable token), UI-15 (no `innerHTML` or raw-HTML directive on data)
- Views: UI-05 (four states), UI-06 (no optimistic create, reconcile uncertain writes), UI-11 (paged lists), UI-12 (every `EventsOn` unsubscribed, bundle budget)
- Design and desktop: UI-08 (tokens only, system dark mode), UI-09 (labels, focus, contrast, keyboard), UI-10 (catalogs, `Intl`, exact `BigInt` cents), UI-14, UI-13

## References

- [client.md](references/client.md): read when generating `tygo`/Wails wire types, writing the HTTP or Wails client module, handling `AppError`, mapping 422 form errors, or rendering untrusted text safely.
- [views.md](references/views.md): read when implementing the four async view states, optimistic/reconciled writes, role-aware screens and cookie sessions, paged lists, or Wails `EventsOn` cleanup.
- [design.md](references/design.md): read when setting up CSS custom-property tokens, themes, WCAG 2.2 AA accessibility, `Intl` formatting for exact cents, visual choices, or native Wails window UX.
- [checks.md](references/checks.md): read when configuring ESLint, stylelint, `tsc`, axe, `size-limit` and `tygo`/Wails binding drift checks in CI.
