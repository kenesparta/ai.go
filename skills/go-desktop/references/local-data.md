# Local data and secrets

Where the Wails desktop app persists local data with pure-Go SQLite (`modernc.org/sqlite`), how embedded migrations evolve safely on user machines you cannot access directly, and how secrets stay inside the OS keychain (`github.com/zalando/go-keyring`) rather than files, SQLite or the webview.

Contents:

1. [DSK-11 Pure-Go SQLite in the app data directory](#dsk-11-pure-go-sqlite-in-the-app-data-directory)
2. [DSK-12 Secrets in the OS keychain](#dsk-12-secrets-in-the-os-keychain)
3. [Pitfalls](#pitfalls)

## DSK-11 Pure-Go SQLite in the app data directory

Store local desktop data in a single SQLite database inside the per-user OS application data directory (`os.UserConfigDir()` joined with a fixed reverse-domain app identifier such as `com.example.orders`), never relative to the current working directory (ADP-24: an app launched from macOS Finder/Dock or the Windows Start menu starts with `/` or a read-only install directory as cwd). Use pure-Go `modernc.org/sqlite` (no CGO required for cross-platform builds), create the app directory with `0o700` permissions, confine access with `os.OpenRoot`, enforce `0o600` on the database file, enable WAL mode, foreign keys and a `busy_timeout`, and apply `//go:embed` SQL migrations from `cmd/desktop/migrations/` during startup before any bound method can run.

Never edit, rename or delete a shipped migration (ADP-18, checked by `tools/checkrules --base` and CI): checksum mismatches break startup on every existing user install where nobody can repair the database by hand. Any new column on a populated table must be nullable or backfilled in the same migration.

**Bad**

```go
// Relative to cwd (fails from Dock/Start menu), no WAL/FK/busy_timeout, lazy migration on click.
db, err := sql.Open("sqlite", "orders.db")
```

**Good**: pure-Go `modernc.org/sqlite` setup and embedded migrations in `internal/desktop/sqlite.go`.

```go
package desktop

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

func OpenLocalDB(ctx context.Context, appID string, migrationsFS fs.FS) (*sql.DB, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user config dir: %w", err)
	}
	dataDir := filepath.Join(base, appID)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create app data dir: %w", err)
	}
	root, err := os.OpenRoot(dataDir)
	if err != nil {
		return nil, fmt.Errorf("open app data root: %w", err)
	}
	defer root.Close()
	// Ensure the DB file exists with 0o600 permissions inside os.Root before SQLite opens it.
	f, err := root.OpenFile("orders.db", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("prepare db file: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("close db seed: %w", err)
	}

	dsn := fmt.Sprintf(
		"file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)",
		filepath.Join(dataDir, "orders.db"),
	)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1) // serializes SQLite writers cleanly inside one process
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if err := applyEmbeddedMigrations(ctx, db, migrationsFS); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}
```

The persistence rules from the `go-adapters` skill apply with SQLite's types:

| Rule | With `modernc.org/sqlite` |
|---|---|
| ADP-10 rows through VOs | map every `OrderRow` via `toDomainOrder(row)` -> `domain.OrderFromPersistence`; never ignore parse errors |
| ADP-11 scoped conditional updates | `UPDATE orders SET revision = revision + 1, ... WHERE id = ? AND customer_id = ? AND revision = ?`, checking `RowsAffected() == 0` -> `domain.ErrOrderConflict` before touching child `order_lines` in the same `sql.Tx` |
| ADP-12 uniqueness in DB | declare `UNIQUE` constraints and inspect `sqlite.Error.Code()` (`sqlite3.SQLITE_CONSTRAINT_UNIQUE` / `2067`) via `errors.As`, never substring matching on `err.Error()` |
| ADP-16 instants and NULLs | store UTC RFC 3339 `TEXT` (or integer Unix millis, one choice per DB); scan nullable columns into `sql.NullString` / `*time.Time` |
| ADP-15 row cleanup | always `defer rows.Close()` and check `rows.Err()` (`sqlclosecheck`, `rowserrcheck`) |

User preferences (theme override, window bounds, page size) live in a `settings` table or an atomically replaced JSON file inside `dataDir` via `os.Root` (`0o600` temp file + `Sync()` + `Rename`, SEC-23), decoded through an unvalidated `rawSettings` struct with a `version` field (ADP-24). Settings never hold secrets.

## DSK-12 Secrets in the OS keychain

API tokens, refresh tokens and local encryption keys belong in the operating system's credential store (macOS Keychain, Windows Credential Manager, Linux Secret Service) via `github.com/zalando/go-keyring`, keyed by the app's reverse-domain identifier (`com.example.orders`). Read secrets only inside Go, hold them in a redacting secret wrapper implementing `String()`, `GoString()` and `LogValue()` (SEC-13), and attach them only to outbound Go `*http.Client` calls (ADP-27). Never store secrets in config files, SQLite, environment dumps or `localStorage`, and never return a long-lived token from a bound method to the webview.

**Bad**

```go
// Plaintext token on disk AND exposed to the webview over Wails IPC.
_ = os.WriteFile(filepath.Join(dataDir, "settings.json"), []byte(`{"token":"`+tok+`"}`), 0o600)

func (a *AuthService) GetAPIToken() string { return a.token } // any webview XSS steals it
```

**Good**: OS keychain access wrapped in a redacting type in `internal/desktop/keyring.go`.

```go
package desktop

import (
	"errors"
	"log/slog"

	"github.com/zalando/go-keyring"
	"example.com/model/internal/sharedkernel"
)

const keychainService = "com.example.orders"

// SecretToken wraps an OS keychain secret and redacts every formatting and logging path (SEC-13).
type SecretToken struct{ value string }

func (SecretToken) String() string          { return "[REDACTED]" }
func (SecretToken) GoString() string        { return "SecretToken([REDACTED])" }
func (SecretToken) LogValue() slog.Value    { return slog.StringValue("[REDACTED]") }
func (t SecretToken) ExposeForAuth() string { return t.value }

func LoadAPIToken() (SecretToken, bool, error) {
	raw, err := keyring.Get(keychainService, "api-token")
	if errors.Is(err, keyring.ErrNotFound) {
		return SecretToken{}, false, nil
	}
	if err != nil {
		return SecretToken{}, false, sharedkernel.NewInfraError("read keychain", err)
	}
	return SecretToken{value: raw}, true, nil
}

func DeleteAPIToken() error {
	err := keyring.Delete(keychainService, "api-token")
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	if err != nil {
		return sharedkernel.NewInfraError("delete keychain entry", err)
	}
	return nil
}
```

Call `DeleteAPIToken()` on sign-out. Keep release signing keys out of the app entirely — they live only in CI secrets (DSK-13).

## Pitfalls

- Opening `./orders.db` relative to cwd: works under `go run ./cmd/desktop` and crashes with permission denied when launched from `/Applications` or `Program Files` (DSK-11, ADP-24).
- Editing a shipped SQL migration to fix a typo: every installed desktop database fails migration verification at startup (DSK-11, ADP-18).
- Running two app instances simultaneously against the same SQLite database with background syncs: guard startup with a single-instance lock so a second launch focuses the existing window (DSK-11).
- Detecting SQLite uniqueness errors with `strings.Contains(err.Error(), "UNIQUE")`: inspect `*sqlite.Error` extended code via `errors.As` instead (DSK-11, ADP-12).
- Storing an API token in SQLite or returning it to `localStorage` so the webview can call `fetch`: any injected script exfiltrates the credential (DSK-12; see the `go-ui` skill).
