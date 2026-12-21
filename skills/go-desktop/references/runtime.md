# Desktop layout and runtime

How `cmd/desktop` and `internal/desktop` divide Wails wiring from pure Go command code, how `State` is built once, how logs rotate, how `OnShutdown` drains under one deadline, and how window lifecycles stay lean. Snippets marked **(wails)** require the Wails runtime (`github.com/wailsapp/wails/v2` or v3); the `internal/desktop` code compiles and tests without Wails.

Contents:

1. [DSK-01 Separate Wails entrypoint and desktop library](#dsk-01-separate-wails-entrypoint-and-desktop-library)
2. [DSK-02 Build desktop state once at startup](#dsk-02-build-desktop-state-once-at-startup)
3. [DSK-14 Rotating JSON log files with slog](#dsk-14-rotating-json-log-files-with-slog)
4. [DSK-15 Clean shutdown under one deadline](#dsk-15-clean-shutdown-under-one-deadline)
5. [DSK-16 Small window and memory footprint](#dsk-16-small-window-and-memory-footprint)
6. [Pitfalls](#pitfalls)

## DSK-01 Separate Wails entrypoint and desktop library

Wails expects a desktop project root containing `wails.json`, `main.go`, `build/` assets and a frontend directory. In a Go module following conventions §2, `cmd/desktop/` owns those Wails files and `cmd/desktop/ui/` owns the frontend (`package.json`, `src/bindings/`, `dist/`). All business adapter logic — `State`, DTOs, `CommandError`, `SaveExport`, SQLite repositories and keychain access — lives in `internal/desktop/` with **zero Wails runtime imports** (`depguard` and `tools/checkrules` enforce the boundary). Keeping `internal/desktop` free of Wails lets CI run `go test -race ./internal/desktop/...` without OS webview libraries.

**Bad**

```
<project>/
├── package.json              # frontend mixed into Go module root
├── app.go                    # Wails runtime + SQLite + business logic in package main
└── internal/desktop/
    └── commands.go           # imports github.com/wailsapp/wails/v2/pkg/runtime
```

**Good**

```
<project>/
├── cmd/desktop/
│   ├── main.go               # thin Wails entrypoint, embeds ui/dist and migrations/
│   ├── services.go           # narrow bound structs forwarding to internal/desktop
│   ├── wails.json            # frontend:dir = "./ui", assetdir = "ui/dist"
│   ├── migrations/           # SQLite migrations embedded via //go:embed (DSK-11)
│   └── ui/                   # frontend: package.json, src/, src/bindings/, dist/
└── internal/desktop/
    ├── commands.go           # State, DTOs, CommandError, HelpTopic, SaveExport (no Wails import)
    ├── commands_test.go      # windowless unit tests over InMemory* fakes (DSK-17)
    ├── sqlite.go             # modernc.org/sqlite repositories and migration runner
    ├── keyring.go            # github.com/zalando/go-keyring wrapper
    └── logging.go            # size-rotating slog JSON handler
```

`cmd/desktop/wails.json` points at `ui/` relative to `cmd/desktop/` (**(wails)**):

```json
{
  "name": "Orders",
  "outputfilename": "orders-desktop",
  "frontend:dir": "./ui",
  "frontend:install": "npm ci",
  "frontend:build": "npm run build",
  "frontend:dev:watcher": "npm run dev",
  "frontend:dev:serverUrl": "http://localhost:5173"
}
```

## DSK-02 Build desktop state once at startup

Startup runs once before any bound call is served. It opens the OS app directories, configures the rotating `slog.Logger`, opens the single `modernc.org/sqlite` `*sql.DB`, applies embedded migrations, builds every use case once, constructs `*desktop.State` via `desktop.NewState(StateDeps{...})`, and injects that state into narrow bound service structs. Never construct use cases or open SQLite pools inside a bound method, and never wrap the entire `State` in a global `sync.Mutex` (use cases are concurrency-safe and `*sql.DB` manages its own pool).

**Bad**

```go
type OrdersService struct{ dbPath string }

func (o *OrdersService) CancelOrder(ctx context.Context, rawID string) error {
	db, err := sql.Open("sqlite", o.dbPath) // opened per click, leaked on every call
	if err != nil { return err }
	uc := application.NewCancelOrder(sqliteOrderRepo{db: db})
	/* .. */
}
```

**Good**: `desktop.NewState` in `internal/desktop/commands.go` and one-time wiring in `cmd/desktop/main.go` (**(wails)**).

```go
// internal/desktop/commands.go
state := desktop.NewState(desktop.StateDeps{
	Logger:       logger,
	CurrentActor: session.CurrentActor,
	PlaceOrder:   application.NewPlaceOrder(repo, catalog),
	CancelOrder:  application.NewCancelOrder(repo),
	ConfirmOrder: application.NewConfirmOrder(repo),
	OrderQueries: queries,
})
```

```go
// cmd/desktop/main.go (wails)
ordersSvc := &OrdersService{state: state, runtime: rt}
helpSvc := &HelpService{logger: logger}
err := wails.Run(&options.App{
	Title:      "Orders",
	Assets:     assets,
	OnStartup:  rt.OnStartup,
	OnShutdown: rt.OnShutdown,
	Bind:       []any{ordersSvc, helpSvc},
})
```

## DSK-14 Rotating JSON log files with slog

A desktop user launches the binary from the Dock, Start menu or application launcher with no terminal attached to stderr. Configure one `log/slog` JSON logger at startup writing into the OS app log directory (`os.UserCacheDir()`/`Logs` on macOS, `LocalAppData` on Windows, `XDG_STATE_HOME` on Linux) confined via `os.OpenRoot`, rotating by file size and capping the number of retained archives so long-lived installs never fill disk. Log only subject IDs and stable error codes — never emails, street addresses or tokens (SEC-14). Recover panics at startup and command boundaries so crashes land in the log file.

**Bad**

```go
// stderr disappears when launched from the OS shell; logs raw PII
log.Printf("placed order for %s at %s", req.Address.City, req.Address.Street)
```

**Good**

```go
// internal/desktop/logging.go
func NewLogger(logRoot *os.Root, maxBytes int64, maxFiles int) (*slog.Logger, io.Closer, error) {
	rot, err := openRotatingWriter(logRoot, "desktop.log", maxBytes, maxFiles)
	if err != nil {
		return nil, nil, err
	}
	handler := slog.NewJSONHandler(rot, &slog.HandlerOptions{Level: slog.LevelInfo})
	return slog.New(handler), rot, nil
}
```

`openRotatingWriter` creates `desktop.log` with mode `0o600`, guards `Write` with a `sync.Mutex`, rotates to `desktop.log.1`..`desktop.log.<maxFiles>` when `written+len(p) > maxBytes`, and deletes older files beyond `maxFiles`. Call `defer logCloser.Close()` after `OnShutdown` finishes so the final shutdown log line is flushed.

## DSK-15 Clean shutdown under one deadline

Wails invokes `OnShutdown(ctx context.Context)` when the application exits. Cancel the app's background context (sync loops, active exports, update checks), wait for tracked goroutines to exit, and close the `*sql.DB` pool **all inside one shared deadline** (`context.WithTimeout`). Closing `*sql.DB` can wait if a misbehaving goroutine still holds a connection; bounding both goroutine drainage and `db.Close()` under one timer prevents a hung exit and lets you log an explicit warning when shutdown is incomplete. Never call `os.Exit` from a menu callback or bound method (`forbidigo`).

**Bad**

```go
// Menu callback skips Wails OnShutdown, leaving SQLite mid-transaction.
menu.AddText("Quit", keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
	os.Exit(0)
})
```

**Good**

```go
// Drain cancels background work, waits for tracked goroutines and closes db under one budget.
func Drain(budget time.Duration, cancel context.CancelFunc, wg *sync.WaitGroup, db io.Closer) error {
	cancel()
	done := make(chan error, 1)
	go func() {
		wg.Wait()
		done <- db.Close()
	}()
	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case err := <-done:
		return err
	case <-timer.C:
		return errors.New("shutdown incomplete: background tasks or db connections still active")
	}
}
```

In `OnShutdown`, call `Drain(5*time.Second, rt.cancel, &rt.wg, rt.db)`, log `"shutdown incomplete"` at `slog.LevelWarn` on timeout, and return cleanly. Test `Drain` with a task that ignores cancellation beyond the budget (asserting an error is returned promptly) and with one that exits cleanly. A Quit menu item calls `runtime.Quit(rt.ctx)` so it enters `OnShutdown`.

## DSK-16 Small window and memory footprint

Each desktop window runs an OS webview (WKWebView on macOS, WebView2 on Windows, WebKitGTK on Linux) with its own renderer process and JavaScript heap. Go holds orders in a fraction of that memory. Keep large datasets in Go, return at most one bounded `PageResponse` (`sharedkernel.NewPageRequest`, max 100 items, APP-16) per call, stream exports directly from Go to disk (DSK-08), and create secondary windows (such as an invoice preview) only when requested, destroying them on close rather than hiding them in the background.

**Bad**

```go
// Loads 50,000 orders into the webview heap and hides secondary windows forever.
func (s *OrdersService) AllOrders(ctx context.Context) ([]desktop.OrderResponse, error) { /* .. */ }
// OnBeforeClose: runtime.WindowHide(ctx); return true // keeps renderer RAM allocated forever
```

**Good**: bounded paging in `internal/desktop/commands.go` and on-demand window lifecycle.

```go
pageReq, err := sharedkernel.NewPageRequest(req.Limit, req.Offset)
if err != nil {
	return PageResponse[OrderSummaryResponse]{}, &CommandError{
		Kind: ErrKindInvalid, Code: "validation", Fields: appendField(nil, err),
	}
}
page, err := s.orderQueries.ListForCustomer(ctx, actor.ID, filter, pageReq)
```

In `cmd/desktop` (Wails v3 multi-window or secondary preview window), reuse an open preview window by name when the user selects another invoice, and let its close button destroy the webview rather than calling `Hide()`. Verify resident memory in the OS process viewer (including child WebView2/WKWebView/WebKitGTK processes) with a realistic large order dataset. Measuring against a formal budget lives in the `go-performance` skill.

## Pitfalls

- Importing `github.com/wailsapp/wails/...` inside `internal/desktop`: unit tests then fail in headless CI without webview libraries (`tools/checkrules` rejects it, DSK-01).
- Constructing use cases or calling `sql.Open` inside a bound method: leaks connections and repeats wiring on every user click (DSK-02).
- Wrapping `*desktop.State` in a single `sync.Mutex`: serializes every IPC call behind slow reads or exports (DSK-02, BP-12).
- Rotating logs without a file count cap: the log directory grows unboundedly over months of installs (DSK-14).
- Timing out only `wg.Wait()` and calling `db.Close()` unboundedly afterwards: a leaked connection hangs exit forever (DSK-15).
- Pre-creating hidden secondary windows at startup "for instant open": doubles baseline RAM before the user clicks anything (DSK-16).
