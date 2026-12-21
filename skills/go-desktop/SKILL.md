---
name: go-desktop
description: Builds Go desktop apps with Wails. Use when implementing or reviewing bound services, IPC validation, desktop state, CSP, modernc.org/sqlite, go-keyring keychain access or signed updates in cmd/desktop and internal/desktop, or reducing Wails window RAM. Use go-ui for webview code.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.1"
---

# Go desktop apps (Wails)

Rules for `cmd/desktop` and `internal/desktop`, the Wails desktop app that adapts the same bounded-context use cases as `internal/api`: its narrow bound services are the adapter, the way HTTP handlers are in `internal/api`, and the webview's frontend code is covered by the `go-ui` skill. Many rules apply a `go-adapters` or `go-security` rule to Wails IPC and cite it instead of restating it. The shared conventions win over this skill, and this skill wins over `go-adapters` and `go-best-practices`; in an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules. Wails is the default desktop stack; another Go GUI stack applies only when the target has no system webview or the project already uses one, in which case the command-layer rules (DSK-02 to DSK-05, DSK-17) still govern its handlers.

## Where things go

| Piece | Lives in |
|---|---|
| `main.go`, `wails.json`, bound service wrappers, app icons, `build/` | `cmd/desktop/` (the Wails root; thin wiring only) |
| SQLite migrations, embedded via `//go:embed` | `cmd/desktop/migrations/` (root `migrations/` holds Postgres migrations) |
| Pure Go `State`, commands, DTOs, `CommandError`, `HelpTopic`, `SaveExport` | `internal/desktop/` (zero Wails runtime imports, checked by `tools/checkrules`) |
| SQLite adapters (`modernc.org/sqlite`), rotating `slog`, `go-keyring` | `internal/desktop/` |
| The frontend (its own `package.json`, built into `ui/dist`) | `cmd/desktop/ui/`, see the `go-ui` skill |

## Rules

### Layout and state

- **DSK-01** Keep `cmd/desktop/` as the Wails root (`main.go`, `wails.json`, `migrations/`, `ui/` with its own `package.json`) and keep all command logic, state, DTOs and SQLite adapters in `internal/desktop/` with zero Wails runtime imports (`tools/checkrules`). It imports BC packages, never another app package (ARC-04). [→ details](references/runtime.md#dsk-01-separate-wails-entrypoint-and-desktop-library)
- **DSK-02** Build desktop state (`desktop.NewState`) once at startup (app dirs, `slog`, SQLite pool, embedded migrations, every use case) and inject it into narrow bound service structs. Bound methods never construct use cases or open database pools per click (ADP-22). [→ details](references/runtime.md#dsk-02-build-desktop-state-once-at-startup)

### Commands

- **DSK-03** Keep bound methods thin: request DTO, conversion to Command with caller and role taken from `State` (never from the payload, SEC-05), execute the use case, return a response DTO (ADP-01, ADP-02, ADP-29). Domain entities and BC types never cross the Wails IPC boundary. [→ details](references/commands.md#dsk-03-thin-bound-service-wrappers)
- **DSK-04** Return one JSON-serializable `CommandError` carrying `kind`, `code` and `fields` (the ADP-28 contract), mapped exhaustively per aggregate (`exhaustive` linter, no hidden domain catch-all, ADP-04). Log causes once via `slog` and never serialize them; returning raw `err.Error()` leaks SQL and gives the UI unstable prose. [→ details](references/commands.md#dsk-04-one-serializable-commanderror)
- **DSK-05** Bound methods never panic and never block indefinitely: honor `ctx`, bound I/O deadlines (`context.WithTimeout`), recover boundary panics into `slog`, and run long exports off the UI call with progress events and cancellation (BP-02, BP-13). [→ details](references/commands.md#dsk-05-context-aware-and-panic-free-commands)
- **DSK-06** Treat the webview as untrusted input: cap raw payload bytes, bound slice lengths before allocating, validate every string length in runes (`sharedkernel.BoundedText`), and reject unknown JSON fields (ADP-03). A script injected through a frontend dependency or unescaped HTML can call every bound method. [→ details](references/commands.md#dsk-06-the-webview-is-untrusted-input)
- **DSK-07** A bound method never accepts a filesystem path, URL or command to execute from the webview. Go opens native file dialogs (`runtime.SaveFileDialog` / `OpenFileDialog`), maps closed `HelpTopic` values to fixed URLs, or confines operations inside app directories with `os.Root` (SEC-23). [→ details](references/commands.md#dsk-07-no-paths-urls-or-programs-from-the-webview)
- **DSK-08** Report progress and streamed updates via typed Wails events (`EventsEmit` / `onProgress` callback) rather than polling status methods. Stream exports from one owner-scoped snapshot with a reused line buffer (PRF-05, PRF-06, PRF-10) into a private sibling temp file (`0o600`), flush, `Sync()` and rename atomically. Serve large binary data through a Wails asset handler or stream, never a JSON byte array. [→ details](references/commands.md#dsk-08-progress-events-and-atomic-exports)
- **DSK-17** Test every desktop command without a window: `cmd/desktop` wrappers only forward calls to `internal/desktop`, which unit tests exercise directly over `InMemory*` fakes with `go test -race` (APP-15, ADP-22). [→ details](references/commands.md#dsk-17-tests-without-a-window)

### Webview security

- **DSK-09** Bind only narrow, purpose-specific service structs (`OrdersService`, `HelpService`); never bind a god struct or expose OS, shell or filesystem helpers to the webview. Scope every window to its minimal capabilities and bound surface. [→ details](references/security.md#dsk-09-narrow-bound-services-and-window-scope)
- **DSK-10** Enforce a strict CSP in `index.html` (`default-src 'self'; script-src 'self'; object-src 'none'`; no `'unsafe-eval'`, no remote scripts); validate bundled and dev origins strictly and open allowlisted `https://` links only in the system browser. [→ details](references/security.md#dsk-10-strict-csp-origin-checks-and-external-links)

### Local data and secrets

- **DSK-11** Store local data in SQLite via pure-Go `modernc.org/sqlite` inside `os.UserConfigDir()` or the OS app-data directory (`os.Root`, `0o700` dir, `0o600` db), running `//go:embed` SQL migrations at startup before any bound call. Never use cwd-relative paths (ADP-24) and never edit an applied migration (ADP-18). [→ details](references/local-data.md#dsk-11-pure-go-sqlite-in-the-app-data-directory)
- **DSK-12** Store secrets in the OS keychain (`github.com/zalando/go-keyring`) and read them only in Go: never in config files, SQLite, `localStorage` or the UI bundle (SEC-12, SEC-13). Long-lived tokens never reach the webview. [→ details](references/local-data.md#dsk-12-secrets-in-the-os-keychain)

### Release and runtime

- **DSK-13** Ship signed: verify update manifests over HTTPS with cryptographic signatures (private key in CI secrets only), plus macOS Developer ID code signing/notarization and Windows Authenticode signing in the release workflow. [→ details](references/release.md#dsk-13-signed-builds-and-signed-https-updates)
- **DSK-14** Configure one `log/slog` JSON logger writing to the OS app log directory with size rotation and a cap on retained files, plus top-level panic recovery logging; no PII (ADP-25, SEC-14). [→ details](references/runtime.md#dsk-14-rotating-json-log-files-with-slog)
- **DSK-15** Shut down cleanly in Wails `OnShutdown`: cancel background contexts, drain active exports and workers, and close SQLite within one deadline, reporting incomplete shutdown (`forbidigo` bans `os.Exit` outside `main`, ADP-26). [→ details](references/runtime.md#dsk-15-clean-shutdown-under-one-deadline)
- **DSK-16** Keep footprint small: create secondary windows on demand and destroy them when closed (never hide on close), and keep large datasets in Go, sending the webview one `PageResponse` at a time (APP-16, PRF-09). Measuring against a budget is in the `go-performance` skill. [→ details](references/runtime.md#dsk-16-small-window-and-memory-footprint)

## Review checklist

- Layout and wiring: DSK-01 (no Wails import in `internal/desktop`), DSK-02 (state built once, no use case built per call)
- Commands: DSK-03 (caller and role from state, no BC type on the wire), DSK-04 (exhaustive `MapOrderError`, no `err.Error()` prose), DSK-05 (`ctx` deadlines, no panic), DSK-17
- Payloads and dialogs: DSK-06 (byte, slice and rune caps, reject unknown fields), DSK-07 (no path, URL or command from webview), DSK-08 (progress events, atomic `SaveExport`)
- Surface and CSP: DSK-09 (narrow bound structs, no OS/fs helpers), DSK-10 (strict CSP in `index.html`, exact origin check, allowlisted `HelpTopic`)
- Data and secrets: DSK-11 (`modernc.org/sqlite` in app data dir, embedded migrations at startup, none edited), DSK-12 (`go-keyring`, never in webview)
- Release and runtime: DSK-13 (HTTPS signed updates, OS signing), DSK-14 (rotated JSON `slog`), DSK-15 (single `OnShutdown` deadline), DSK-16 (on-demand windows, paged lists)

## References

- [runtime.md](references/runtime.md): read when structuring `cmd/desktop` and `internal/desktop`, wiring `NewState`, setting up rotated `slog` logs, implementing `OnShutdown` or managing window memory.
- [commands.md](references/commands.md): read when writing bound service wrappers, `CommandError`, IPC validation, native file dialogs, streaming exports or windowless tests.
- [security.md](references/security.md): read when splitting bound services, writing `index.html` CSP, checking origins, opening `HelpTopic` URLs or confining paths with `os.Root`.
- [local-data.md](references/local-data.md): read when configuring `modernc.org/sqlite`, embedded migrations, local SQLite repositories or `go-keyring` secrets.
- [release.md](references/release.md): read when packaging, signing macOS/Windows builds, verifying HTTPS updates or writing the release workflow.
