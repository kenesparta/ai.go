# Surface

Uploads, CORS, least-privilege Postgres and dev services, supply chain, `os.Root` file storage and browser session cookies with `http.NewCrossOriginProtection()`. Good examples come from `internal/api/storage/storage.go`, `internal/api/auth/auth.go` and `internal/api/startup.go`.

Contents:

- [SEC-16 Validate uploads](#sec-16-validate-uploads)
- [SEC-17 CORS starts at deny-all](#sec-17-cors-starts-at-deny-all)
- [SEC-18 Least privilege for the database and dev services](#sec-18-least-privilege-for-the-database-and-dev-services)
- [SEC-19 Supply chain](#sec-19-supply-chain)
- [SEC-23 Files live under server-generated IDs inside os.Root](#sec-23-files-live-under-server-generated-ids-inside-osroot)
- [SEC-24 Auth cookies are HttpOnly, Secure and SameSite](#sec-24-auth-cookies-are-httponly-secure-and-samesite)
- [Pitfalls](#pitfalls)

## SEC-16 Validate uploads

Validate in order: bound total bytes on the request (`http.MaxBytesReader`) and reader (`io.LimitReader(r, max+1)`), check the declared MIME type against a closed allowlist, and verify magic bytes with `http.DetectContentType` and exact header prefixes. Never trust the client's filename or `Content-Type` header alone.

**Bad**: unbounded decode trusting client-declared metadata.

```go
type AttachInvoiceRequest struct {
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"` // trusted blindly
	DataBase64  string `json:"data_base64"`  // unbounded memory allocation
}
```

**Good**: bounded read, closed MIME allowlist, `http.DetectContentType` and magic-byte verification.

```go
const MaxUploadBytes int64 = 5 << 20

type UploadKind string

const (
	UploadPDF UploadKind = "application/pdf"
	UploadPNG UploadKind = "image/png"
)

func CheckUpload(declared string, r io.Reader) (UploadKind, []byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return "", nil, err
	}
	if int64(len(data)) > MaxUploadBytes {
		return "", nil, sharedkernel.ValidationError{Field: "file", Reason: "too_large"}
	}
	detected := http.DetectContentType(data)
	switch UploadKind(declared) {
	case UploadPDF:
		if detected != "application/pdf" || !bytes.HasPrefix(data, []byte("%PDF-")) {
			return "", nil, sharedkernel.ValidationError{Field: "file", Reason: "content_mismatch"}
		}
		return UploadPDF, data, nil
	case UploadPNG:
		if detected != "image/png" || !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
			return "", nil, sharedkernel.ValidationError{Field: "file", Reason: "content_mismatch"}
		}
		return UploadPNG, data, nil
	default:
		return "", nil, sharedkernel.ValidationError{Field: "file", Reason: "unsupported_type"}
	}
}
```

Keep the default API body limit at `httpapi.BodyLimit` (64 KiB) and raise `http.MaxBytesReader` only on the upload handler. Serve downloads with `Content-Type` from `UploadKind`, `X-Content-Type-Options: nosniff`, and `Content-Disposition: attachment` unless inline rendering is required and safe.

## SEC-17 CORS starts at deny-all

Emit no CORS headers by default. When a browser frontend on another origin must call the API, parse and canonicalize exact configured origins at startup (`auth.ConfiguredOrigin` in `internal/api/auth/auth.go`)—scheme, host and effective port only, rejecting paths, userinfo, queries, fragments and wildcards—and reflect `Access-Control-Allow-Origin` only on exact match with `Vary: Origin`.

**Bad**: wildcard or arbitrary origin reflection / prefix checks.

```go
func permissiveCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if strings.HasPrefix(origin, "http://localhost") { // matches http://localhost.evil.test
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		next.ServeHTTP(w, r)
	})
}
```

**Good**: parse exact canonical origins at startup and match against a closed set (`internal/api/auth/auth.go`).

```go
func ConfiguredOrigin(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", ErrInvalidOrigin
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", ErrInvalidOrigin
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		return scheme + "://" + host + ":" + port, nil
	}
	return scheme + "://" + host, nil
}
```

Set `Access-Control-Allow-Credentials: true` only when cookie authentication is enabled, and never alongside `*`.

## SEC-18 Least privilege for the database and dev services

- Connect each process (`api`, outbox `relay`, workers) as its own Postgres role granted only the statements its queries run. Run migrations as a separate owner role.
- Append-only tables (`outbox`, `audit_log`) grant `INSERT` (and `SELECT` when read) plus `USAGE ON SEQUENCE`, never `UPDATE` or `DELETE`.
- Publish local Docker Compose service ports on `127.0.0.1` only.
- Agent tooling with database access (MCP servers) connects as a read-only role that excludes credential tables (`users`) and uses pinned packages.

**Bad**

```yaml
services:
  db:
    image: postgres
    environment: { POSTGRES_PASSWORD: postgres }
    ports: ["5432:5432"] # exposed on all interfaces; app uses superuser
```

**Good**: minimal grants matching the shared model's tables and loopback-only compose binding.

```sql
CREATE ROLE app LOGIN PASSWORD :'app_password';
GRANT SELECT, INSERT, UPDATE ON orders, users TO app;
GRANT SELECT, INSERT, DELETE ON order_lines TO app;
GRANT SELECT, INSERT, DELETE ON revoked_tokens TO app;
GRANT SELECT ON catalog_items TO app;
GRANT INSERT ON outbox TO app;
GRANT USAGE ON SEQUENCE outbox_position_seq TO app;

CREATE ROLE relay LOGIN PASSWORD :'relay_password';
GRANT SELECT, UPDATE ON outbox TO relay;

CREATE ROLE readonly LOGIN PASSWORD :'readonly_password';
GRANT SELECT ON orders, order_lines, catalog_items TO readonly; -- excludes users
```

```yaml
services:
  db:
    ports: ["127.0.0.1:5432:5432"]
```

## SEC-19 Supply chain

- Run `govulncheck ./...` and `golangci-lint` (with `gosec`) in CI; commit `go.sum`, keep `GOSUMDB` enabled (`sum.golang.org`), and run CI with `-mod=readonly`. Configuration lives in `go-project`, and ongoing advisory triage in `go-vuln-program`.
- Never ship `replace` directives pointing to local paths or unreviewed forks; only use a pinned fork as a documented last resort (VUL-24).
- Track `GO-YYYY-NNNN` and `GHSA-` advisories for perimeter dependencies (`golang.org/x/crypto`, JWT, HTTP/TLS, `pgx/v5`).

On credible compromise, stop affected builds and releases within existing authority and escalate immediately to the release owner. Preserve prior run and artifact evidence. Do not execute the suspect generator, test or build to establish exposure.

1. Inspect selected modules and replacements with `go list -mod=readonly -m -json all` in a trusted, isolated module-mode environment. For vendoring inspect `vendor/modules.txt` and the actual vendored source. A historical `go.sum` entry alone cannot prove selection. A matching checksum cannot establish safety.
2. Compare the exact release package graph (`go list -deps ./cmd/api` with release settings) against test, generator and CI tool inputs. Investigate affected runs, caches, outputs and credentials accessible to those jobs. Inspect archived binaries with `go version -m` and trusted build records (GIT-07, VUL-51). A clean runtime scan leaves build-time exposure open.
3. Remove the dependency or restore a reviewed, independently verified version via `go-vuln-upgrade`. Recheck the selected graph, rebuild on a clean trusted builder and rescan source and binaries before resuming through the authorized process.

**Bad**

```sh
GOPROXY=direct GOSUMDB=off go get github.com/unreviewed/jwt-fork@main
```

**Good** Routine checks after dependency review and any required incident response.

```sh
go test -mod=readonly -race ./...
govulncheck ./...
```

## SEC-23 Files live under server-generated IDs inside os.Root

`filepath.Join(dir, name)` does **not** confine `..`, path separators or symlinks (`gosec` G304, `forbidigo`). Confine all file operations inside an `*os.Root` opened with `os.OpenRoot(baseDir)`, name stored files solely by a server-generated typed ID (`domain.InvoiceID`), cap reads with `io.LimitReader(f, max+1)` (rejecting `len > max`), and replace state or secret files atomically via a same-directory `0o600` temp file inside a `0o700` directory with `Sync()`, `Close()` and `os.Rename`. Downloads are authenticated and owner-scoped, returning 404 for another customer's invoice (ADP-05).

**Bad**: raw path segment joined with `filepath.Join` on a public route, unbounded `os.ReadFile`.

```go
mux.HandleFunc("GET /invoices/{name}", func(w http.ResponseWriter, r *http.Request) {
	data, err := os.ReadFile(filepath.Join(dir, r.PathValue("name")+".pdf")) // traversal + unauthenticated + unbounded
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_, _ = w.Write(data)
})
```

**Good**: `storage.InvoiceStore` uses `os.OpenRoot`, typed `domain.InvoiceID`, `io.LimitReader(f, maxBytes+1)` and atomic `0o600` replacement (`internal/api/storage/storage.go`).

```go
func (s *InvoiceStore) ReadBounded(id domain.InvoiceID, maxBytes int64) ([]byte, error) {
	if id.IsZero() {
		return nil, errors.New("invoice_id is required")
	}
	if maxBytes <= 0 || maxBytes > MaxInvoiceBytes {
		maxBytes = MaxInvoiceBytes
	}
	f, err := s.root.Open(id.String() + ".pdf")
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrFileTooLarge
	}
	return data, nil
}
```

```go
// Protected route: mux.Handle("GET /invoices/{id}", h.protect(auth.PermOrderReadOwn, h.downloadInvoice))
func (h *ordersHandler) downloadInvoice(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorFromContext(r.Context())
	if !ok {
		WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrUnauthenticated))
		return
	}
	id, err := domain.ParseInvoiceID(r.PathValue("id"))
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"})
		return
	}
	inv, err := h.deps.Invoices.FindByID(r.Context(), id, actor.ID) // owner-scoped: missing or not yours -> 404
	if err != nil || inv == nil {
		WriteProblem(w, r, h.deps.Logger, FromOrderError(domain.ErrOrderNotFound))
		return
	}
	data, err := h.deps.InvoiceFiles.ReadBounded(inv.ID(), storage.MaxInvoiceBytes)
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, FromOrderError(domain.NewOrderInfraError(err)))
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "attachment")
	_, _ = w.Write(data)
}
```

Use `storage.WriteAtomic(dir, filename, data)` when writing local state or key files: `os.MkdirAll(dir, 0o700)`, `os.CreateTemp(dir, ".tmp-*")`, `tmp.Chmod(0o600)`, `Write`, `Sync`, `Close`, `os.Rename`.

## SEC-24 Auth cookies are HttpOnly, Secure and SameSite

When serving a browser client with cookies, issue a server-set `__Host-session` cookie (`HttpOnly`, `Secure`, `SameSite=Lax` or `Strict`, `Path: "/"`), wrap the router in `http.NewCrossOriginProtection()` (`internal/api/startup.go`) to reject cross-origin state-changing browser requests using `Sec-Fetch-Site` / `Origin`, keep state changes off `GET`, reject ambiguous requests sending both `Authorization` and a session cookie, and revoke the `jti` + expire the cookie with matching `Path` on logout (SEC-11).

**Bad**: script-readable, cross-site cookie with no cross-origin protection.

```go
http.SetCookie(w, &http.Cookie{
	Name:     "session",
	Value:    tok.Expose(),
	Path:     "/",
	SameSite: http.SameSiteNoneMode, // readable by JS (HttpOnly=false), sent cross-site
})
```

**Good**: `http.NewCrossOriginProtection()` in `api.Build` (`internal/api/startup.go`) and strict server-set session cookies.

```go
// In api.Build:
csrf := http.NewCrossOriginProtection()
router := httpapi.NewRouter(deps)
handler := accessLog(deps.Logger, csrf.Handler(router))
```

```go
const sessionCookieName = "__Host-session"

func sessionCookie(tok auth.IssuedToken, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    tok.Expose(),
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

func expiredSessionCookie() *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/", // must match the path used when setting the cookie
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}
```

For trusted cross-origin frontends, register exact origins via `csrf.AddTrustedOrigin(origin)` after validating each with `auth.ConfiguredOrigin` (SEC-17). Never return the raw token in the JSON body of the browser session login endpoint.

## Pitfalls

- Accepting base64 uploads without `http.MaxBytesReader` or magic-byte verification (SEC-16).
- Checking `strings.HasPrefix(origin, "http://localhost")` in CORS middleware, which accepts `http://localhost.attacker.example` (SEC-17).
- Running an agent DB MCP server with the app's read-write Postgres URL or an unpinned binary (SEC-18).
- Using `filepath.Join` + `strings.HasPrefix` to confine downloads instead of `os.OpenRoot` (`os.Root`), which fails against symlinks and OS path quirks (SEC-23).
- Overwriting a secret/state file directly with `os.WriteFile(path, data, 0o644)` instead of atomic `0o600` temp-file replacement in a `0o700` directory (SEC-23).
- Expiring a session cookie on logout with a different `Path` than the one used when setting it, leaving the browser sending the old cookie (SEC-24).
