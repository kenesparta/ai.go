# Webview security

The trust boundary of a Wails desktop app sits between the webview and Go. The webview renders untrusted server/user strings and executes every npm package bundled into `cmd/desktop/ui/dist`, so any injected script can invoke every exported method on every struct passed to Wails `Bind`. Go enforces least privilege by binding narrow services, locking down the Content Security Policy, validating origins, routing external links through a closed allowlist, and confining internal file access with `os.Root`.

Contents:

1. [DSK-09 Narrow bound services and window scope](#dsk-09-narrow-bound-services-and-window-scope)
2. [DSK-10 Strict CSP, origin checks and external links](#dsk-10-strict-csp-origin-checks-and-external-links)
3. [Pitfalls](#pitfalls)

## DSK-09 Narrow bound services and window scope

Every exported method on every struct passed to `Bind: []any{...}` becomes callable from JavaScript in the webview. Bind small, purpose-specific service structs (`OrdersService`, `HelpService`) whose exported methods are strictly the commands that surface needs — never bind `*desktop.State` directly, never bind a single `App` god struct, and never expose generic OS, shell, HTTP or filesystem helpers (`ReadFile`, `WriteFile`, `RunCommand`, `OpenURL`) to the webview. Keep helper methods unexported (`encodeIPCError`, `recoverIPC`) so Wails never generates bindings for them.

When an app opens secondary windows (such as an invoice preview window in Wails v3), scope each window's routes and asset handlers strictly: the main orders window opens the preview and calls order commands, while only the preview's owner-scoped asset route streams invoice PDFs from an `os.Root` confined to the app's invoice storage directory (SEC-23).

**Bad**

```go
// God struct exposes filesystem, shell and internal helpers to any script in the webview.
type App struct {
	State *desktop.State
	DB    *sql.DB
}
func (a *App) ReadFile(path string) ([]byte, error)     { return os.ReadFile(path) }
func (a *App) RunShell(cmd string) (string, error)      { /* arbitrary command execution */ }
func (a *App) OpenURL(raw string)                       { runtime.BrowserOpenURL(a.ctx, raw) }
```

**Good**: narrow service structs in `cmd/desktop/services.go` (**(wails)**) and `os.Root`-confined invoice storage in `internal/desktop/`.

```go
// cmd/desktop/services.go — only the exact methods the orders surface needs are exported.
type OrdersService struct {
	state *desktop.State
	rt    *AppRuntime
}
// Exported: PlaceOrder, GetOrder, ListOrders, CancelOrder, ConfirmOrder, ExportOrders.

type HelpService struct {
	rt *AppRuntime
}
// Exported: OpenHelp(topic desktop.HelpTopic) error.
```

```go
// internal/desktop/invoices.go — confine invoice PDF reads to an os.Root under app data dir (SEC-23).
func OpenInvoicePDF(invoiceRoot *os.Root, id domain.InvoiceID) ([]byte, error) {
	if id.IsZero() {
		return nil, &CommandError{Kind: ErrKindInvalid, Code: "validation", Fields: []FieldError{{Field: "invoice_id", Reason: "required"}}}
	}
	f, err := invoiceRoot.Open(id.String() + ".pdf")
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, &CommandError{Kind: ErrKindNotFound, Code: "invoice.not_found"}
		}
		return nil, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	defer f.Close()
	const maxPDFBytes = 10 * 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(f, maxPDFBytes+1))
	if err != nil || len(data) > maxPDFBytes {
		return nil, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	return data, nil
}
```

## DSK-10 Strict CSP, origin checks and external links

Ship a strict Content Security Policy in `cmd/desktop/ui/index.html` (and reinforce it via response headers on any custom Wails asset middleware) so injected inline scripts, `eval`, object embeds and remote CDN scripts cannot execute. Keep all remote HTTP requests inside Go using a shared `*http.Client` (ADP-27), so the webview needs no external `connect-src`. Never load a remote web page inside a Wails window — a remote origin inside the webview inherits access to every bound Go method. Validate bundled vs development origins strictly as a `(scheme, host, port)` tuple (allowing the dev server only when a dev build flag is active), and open external links exclusively via `HelpTopic` -> `desktop.HelpURL` -> `runtime.BrowserOpenURL` in the OS browser.

**Bad**

```html
<!-- No CSP, or weakened with unsafe-eval and external CDN scripts -->
<meta http-equiv="Content-Security-Policy" content="default-src * 'unsafe-inline' 'unsafe-eval'">
<script src="https://cdn.example.net/charts.js"></script>
```

**Good**: strict CSP in `cmd/desktop/ui/index.html`, plus exact origin validation in `internal/desktop/origin.go`.

```html
<meta
  http-equiv="Content-Security-Policy"
  content="default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self' ipc: wails:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
>
```

```go
// internal/desktop/origin.go — exact (scheme, host, port) validation; dev server only in dev builds.
func IsAllowedOrigin(rawURL string, devMode bool) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.User != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	switch {
	case scheme == "wails" && host == "wails.localhost" && port == "":
		return true
	case scheme == "http" && host == "wails.localhost" && (port == "" || port == "80"):
		return true
	case devMode && scheme == "http" && host == "localhost" && port == "5173":
		return true
	default:
		return false
	}
}
```

Apply `IsAllowedOrigin` in the Wails asset middleware / navigation guard (rejecting non-bundled origins before serving assets or navigating) and unit-test it with alternate ports (`http://localhost:5174`), embedded credentials (`http://user@wails.localhost`), different schemes (`file://`, `https://wails.localhost.evil.test`) and `devMode = false`. If a UI component library injects styles at runtime, narrow the exception to `style-src 'self' 'unsafe-inline'` only — never add `'unsafe-inline'` or `'unsafe-eval'` to `script-src`.

## Pitfalls

- Binding `*desktop.State` or an `App` god struct directly: every exported method on the struct becomes callable from JavaScript (DSK-09).
- Leaving a convenience `OpenURL(url string)` or `WriteFile(path string, ...)` method bound for "just one button": an XSS turns it into local code execution or arbitrary file overwrite (DSK-07, DSK-09).
- Using `filepath.Join(baseDir, untrustedName)` instead of `os.OpenRoot(baseDir)` for cached invoices or exports: symlinks and `..` segments escape the folder (DSK-09, SEC-23).
- Checking origin with `strings.HasPrefix(raw, "http://localhost:5173")`: accepts `http://localhost:5173.evil.test` (DSK-10).
- Leaving the dev-server origin (`http://localhost:5173`) permitted in production builds: any local process listening on port 5173 can hijack the webview (DSK-10).
- Dropping CSP because a third-party script failed to load: remove the remote script and bundle the dependency locally instead (DSK-10).
