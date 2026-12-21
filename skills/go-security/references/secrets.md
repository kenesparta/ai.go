# Secrets and data

Where secrets come from, redacting `String`/`GoString`/`LogValue` on secret types, safe `slog` logging and parser errors, and audience-specific response DTOs. The Good examples come from `internal/api/config.go`, `internal/accounts/domain/values.go`, `internal/api/auth/auth.go` and `internal/api/httpapi/orders.go`.

Contents:

- [SEC-12 Secrets come only from the environment or a secret store](#sec-12-secrets-come-only-from-the-environment-or-a-secret-store)
- [SEC-13 Redacting String, GoString and LogValue on every secret type](#sec-13-redacting-string-gostring-and-logvalue-on-every-secret-type)
- [SEC-14 No PII or secrets in logs or parser errors](#sec-14-no-pii-or-secrets-in-logs-or-parser-errors)
- [SEC-15 Responses carry no secrets and expose no oracles](#sec-15-responses-carry-no-secrets-and-expose-no-oracles)
- [Pitfalls](#pitfalls)

## SEC-12 Secrets come only from the environment or a secret store

Signing keys, database passwords and API tokens never appear in committed files—not in `config.json`, tests, `.http` files or README `curl` commands. Non-secret defaults live in an optional config file; secrets arrive via environment variables (`APP_*`) or the platform secret store with no hardcoded fallback. `tools/checkrules` scans for private key headers and common token prefixes, `gosec` G101 checks hardcoded credentials, and gitleaks covers git history.

Committed `.env.example` files may contain parseable placeholders (ADP-24) that startup validation explicitly refuses (`auth.NewTokenKeys` rejects `change-me`, `changeme`, `example`, `secret-key`, `replace-me`).

**Bad**

```json
{
  "version": 1,
  "listen_addr": "127.0.0.1:8080",
  "signing_secret": "dev-secret-key"
}
```

**Good**: `config.json` omits secrets entirely; `LoadConfigFromDir` reads `APP_SIGNING_SECRET` from `getenv`, and `auth.NewTokenKeys` refuses missing, short or placeholder values (`internal/api/config.go`).

```go
type rawConfig struct {
	Version    int    `json:"version"`
	ListenAddr string `json:"listen_addr"`
	DataDir    string `json:"data_dir"`
}

// In LoadConfigFromDir(rootDir string, getenv func(string) string):
if secret := getenv("APP_SIGNING_SECRET"); secret != "" {
	cfg.SigningSecret = []byte(secret)
}
```

```sh
# .env.example (committed). Copy to gitignored .env and generate unique local values.
APP_HTTP_ADDR=127.0.0.1:8080
APP_DATABASE_URL=postgres://app:change-me@127.0.0.1:5432/orders
APP_SIGNING_SECRET=change-me-change-me-change-me-change-me
```

```sh
# Generate a local signing secret without echoing it to terminal history:
APP_SIGNING_SECRET="$(openssl rand -hex 32)" || exit 1
export APP_SIGNING_SECRET
```

If a secret leaks to git, rotate and revoke it first (VUL-41); rewriting history alone does not invalidate copies.

## SEC-13 Redacting String, GoString and LogValue on every secret type

In Go, `fmt.Sprintf("%v", v)`, `fmt.Sprintf("%+v", v)`, `fmt.Sprintf("%#v", v)` and `slog.Any("k", v)` print every exported and unexported struct field unless the type implements `fmt.Stringer` (`String()`), `fmt.GoStringer` (`GoString()`) and `slog.LogValuer` (`LogValue()`). Every secret wrapper (`PlainPassword`, `PasswordHash`, `IssuedToken`, `TokenKeys`, `Config`) and every request DTO or row carrying a secret implements all three, enforced by `tools/checkrules`.

**Bad**: raw secret fields printed by `%+v`, `%#v` or `slog.Any`.

```go
type LogInRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"` // leaked by fmt.Printf("%#v", req) or slog.Any("req", req)
}
```

**Good**: wrap secrets in redacting types with `Expose()` as the sole read path, and redact container structs too (`internal/accounts/domain/values.go`, `internal/api/config.go`).

```go
type PlainPassword struct {
	value string
}

func (p PlainPassword) Expose() string    { return p.value }
func (PlainPassword) String() string      { return "PlainPassword(<redacted>)" }
func (PlainPassword) GoString() string    { return "PlainPassword(<redacted>)" }
func (PlainPassword) LogValue() slog.Value { return slog.StringValue("PlainPassword(<redacted>)") }
```

```go
func (c Config) String() string {
	return fmt.Sprintf("Config{ListenAddr:%q, DataDir:%q, SigningSecret:<redacted>}", c.ListenAddr, c.DataDir)
}
func (c Config) GoString() string { return c.String() }
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("listen_addr", c.ListenAddr),
		slog.String("data_dir", c.DataDir),
		slog.String("signing_secret", "<redacted>"),
	)
}
```

Write a regression test (like `TestSecretsRedactInFormatAndSlog` and `TestTokenKeysRejectWeakAndExpiredTokens`) formatting with `%s`, `%v`, `%+v`, `%#v` and `LogValue().String()` and asserting none contains the secret sentinel.

## SEC-14 No PII or secrets in logs or parser errors

Log subject IDs (`user_id`, `order_id`) and stable codes, never emails, names, addresses, passwords, tokens, raw headers or untrusted user text (which also prevents log-line injection via `\n` or control runes). `sharedkernel.ValidationError` carries only static `Field` and `Reason` codes, so it is always safe to log (DOM-15).

When decoding a file or environment override that may hold secrets (for example `state.json` or an encrypted key config), discard the parser's raw error message and wrapped cause: errors like `*json.UnmarshalTypeError` or YAML/TOML parsers can quote offending tokens containing secret bytes. Retain only a safe category and byte offset (or line/column), returning `nil` from `Unwrap()`.

**Bad**: logs PII/passwords and wraps a raw parser error quoting secret input.

```go
logger.WarnContext(ctx, "login failed", "email", req.Email, "password", req.Password)

if err := json.Unmarshal(data, &raw); err != nil {
	return Config{}, fmt.Errorf("parse state file: %w", err) // may echo secret value via Unwrap/Error
}
```

**Good**: log subject IDs only, and sanitize secret-bearing decode failures at the boundary.

```go
func logPasswordChanged(ctx context.Context, logger *slog.Logger, user *domain.User) {
	logger.InfoContext(ctx, "password changed", slog.String("user_id", user.ID().String()))
}

type SafeDecodeError struct {
	Category string
	Offset   int64 // 0 when unavailable
}

func (e *SafeDecodeError) Error() string {
	if e.Offset > 0 {
		return fmt.Sprintf("invalid %s at byte %d", e.Category, e.Offset)
	}
	return fmt.Sprintf("invalid %s", e.Category)
}

func (e *SafeDecodeError) Unwrap() error { return nil } // never exposes raw parser text

func decodeSecretState(data []byte, dst any) error {
	if err := json.Unmarshal(data, dst); err != nil {
		var syn *json.SyntaxError
		if errors.As(err, &syn) {
			return &SafeDecodeError{Category: "state_syntax", Offset: syn.Offset}
		}
		return &SafeDecodeError{Category: "state_format"}
	}
	return nil
}
```

The access-log middleware logs `r.URL.Path` without `r.URL.RawQuery` (`internal/api/startup.go`, ADP-25), and IDs travel in paths, never query strings. Test malformed secret-bearing config and env overrides by asserting the error string, `%#v`, `errors.Unwrap` and captured `slog` output never contain the secret sentinel.

## SEC-15 Responses carry no secrets and expose no oracles

- Build every HTTP response field by field from a read model (`application.OrderView`) into an explicit response DTO (`httpapi.OrderResponse`), never by encoding a domain entity or DB row (ADP-02). A newly added secret column then cannot leak by accident.
- Keep staff-only or restricted fields (internal notes, moderation scores, audit metadata) in a separate audience DTO (`StaffOrderResponse`), never conditionally hidden on a shared struct.
- Expose no existence oracles: login and password reset never disclose whether an email is registered. Put registration behind the same rate limiter as login, or send an email notification instead of returning `user.email_taken` when enumeration matters.

**Bad**: encoding a persistence row directly to JSON.

```go
type UserRow struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	PasswordHash string `json:"password_hash"` // leaks hash on every /me call
	Role         string `json:"role"`
}

func (h *accountsHandler) me(w http.ResponseWriter, r *http.Request) {
	row, _ := h.deps.DB.FindUserRow(r.Context(), actor.ID)
	_ = json.NewEncoder(w).Encode(row)
}
```

**Good**: explicit field-by-field projection into an audience DTO (`internal/api/httpapi/orders.go`).

```go
func toOrderResponse(view *application.OrderView) OrderResponse {
	lines := make([]OrderLineResponse, len(view.Lines))
	for i, l := range view.Lines {
		lines[i] = OrderLineResponse{
			SKU:            l.SKU.String(),
			Quantity:       l.Quantity,
			UnitPriceCents: domain.FormatCents(l.UnitPriceCents),
			Currency:       l.Currency.String(),
		}
	}
	var shippedAt *string
	if view.ShippedAt != nil {
		s := view.ShippedAt.UTC().Format(time.RFC3339)
		shippedAt = &s
	}
	return OrderResponse{
		ID:         view.ID.String(),
		Status:     view.Status.String(),
		Street:     view.Street,
		City:       view.City,
		PostalCode: view.PostalCode,
		TotalCents: domain.FormatCents(view.TotalCents),
		Currency:   view.Currency.String(),
		Lines:      lines,
		PlacedAt:   view.PlacedAt.UTC().Format(time.RFC3339),
		ShippedAt:  shippedAt,
	}
}
```

## Pitfalls

- Echoing the rejected input in `ValidationError`, leaking a weak password into the 422 JSON body and logs (SEC-14, DOM-15).
- Redacting only `String()` on a secret type while `%#v` (`GoString`) or `slog.Any` (`LogValue`) dumps the raw bytes (SEC-13).
- Wrapping a JSON/YAML/TOML decode error with `%w` on a secret-bearing state file so the error chain prints the secret line (SEC-14).
- Committing real JWTs or API keys in `.http` collections or test fixtures (SEC-12).
- Reusing one response struct across customer and staff endpoints and forgetting to zero a sensitive field (SEC-15).
