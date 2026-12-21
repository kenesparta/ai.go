# Desktop commands

How Wails bound service structs delegate to pure Go command methods on `*desktop.State`, how `CommandError` maps domain errors exhaustively, how webview payloads and native dialogs are bounded and secured, how exports stream atomically with progress events, and how everything is tested without opening a window. Excerpts marked **(wails)** show thin `cmd/desktop/` wrappers; the `internal/desktop` code matches the shared model and runs directly under `go test -race`.

Contents:

1. [DSK-03 Thin bound service wrappers](#dsk-03-thin-bound-service-wrappers)
2. [DSK-04 One serializable CommandError](#dsk-04-one-serializable-commanderror)
3. [DSK-05 Context-aware and panic-free commands](#dsk-05-context-aware-and-panic-free-commands)
4. [DSK-06 The webview is untrusted input](#dsk-06-the-webview-is-untrusted-input)
5. [DSK-07 No paths, URLs or programs from the webview](#dsk-07-no-paths-urls-or-programs-from-the-webview)
6. [DSK-08 Progress events and atomic exports](#dsk-08-progress-events-and-atomic-exports)
7. [DSK-17 Tests without a window](#dsk-17-tests-without-a-window)
8. [Pitfalls](#pitfalls)

## DSK-03 Thin bound service wrappers

Each bound method in `cmd/desktop/` forwards immediately to `*desktop.State` in `internal/desktop/`: take a request DTO, check the caller's role and identity from `State` (never from the payload, SEC-04, SEC-05, SEC-06), validate and build the application Command, execute the pre-built use case, and return a response DTO. Domain entities (`domain.Order`) and BC read models (`application.OrderView`) carry no `json` tags and never cross the IPC boundary (ADP-02). Desktop DTOs repeat `internal/api/httpapi`'s JSON field names so one frontend contract serves both, without importing `internal/api` (ARC-04).

**Bad**

```go
// Exposes customer_id to the webview and returns a BC view directly.
func (s *OrdersService) PlaceOrder(ctx context.Context, customerID string, req desktop.PlaceOrderRequest) (*application.OrderView, error) {
	uid, _ := sharedkernel.ParseUserID(customerID) // webview impersonates any user
	/* .. */
}
```

**Good**: thin Wails wrapper in `cmd/desktop/services.go` (**(wails)**) over `*desktop.State` in `internal/desktop/commands.go`.

```go
// cmd/desktop/services.go (wails)
type OrdersService struct {
	state *desktop.State
	rt    *AppRuntime
}

func (o *OrdersService) PlaceOrder(req desktop.PlaceOrderRequest) (desktop.CreatedResponse, error) {
	ctx, cancel := context.WithTimeout(o.rt.Context(), 10*time.Second)
	defer cancel()
	resp, err := o.state.PlaceOrder(ctx, req)
	return resp, encodeIPCError(err)
}
```

```go
// internal/desktop/commands.go — role check in Go, caller taken from State
func (s *State) customerActor() (sharedkernel.UserID, error) {
	actor := s.currentActor()
	if actor.IsZero() || actor.Role != sharedkernel.RoleCustomer {
		return sharedkernel.UserID{}, &CommandError{Kind: ErrKindForbidden, Code: "auth.forbidden"}
	}
	return actor.ID, nil
}

// ConfirmOrder checks the Staff capability before invoking the use case (APP-19).
func (s *State) ConfirmOrder(ctx context.Context, rawID string) error {
	staff, err := sharedkernel.NewStaff(s.currentActor())
	if err != nil {
		return &CommandError{Kind: ErrKindForbidden, Code: "auth.forbidden"}
	}
	id, err := domain.ParseOrderID(rawID)
	if err != nil {
		return &CommandError{Kind: ErrKindInvalid, Code: "validation", Fields: []FieldError{{Field: "order_id", Reason: "invalid_format"}}}
	}
	if err := s.confirmOrder.Execute(ctx, application.ConfirmOrderCommand{Actor: staff, OrderID: id}); err != nil {
		return MapOrderError(s.logger, err)
	}
	return nil
}
```

Refresh the signed-in `Actor` on profile or permission change before accepting subsequent commands.

## DSK-04 One serializable CommandError

`internal/desktop` defines one `CommandError` carrying `kind`, `code` and `fields` — matching the API's RFC 9457 extension contract (ADP-28) so the frontend handles both backends identically (see the `go-ui` skill). `MapOrderError` switches exhaustively over `domain.OrderErrorKind` (checked by `golangci-lint`'s `exhaustive` linter, no hidden domain `default:` catch-all, ADP-04). Internal causes stay in unexported `cause` (`Unwrap()`), are logged once via `slog`, and are never serialized to the webview.

**Bad**

```go
// Returns raw Go error prose to Wails, leaking SQLite table names and breaking UI switch logic.
if err != nil {
	return OrderResponse{}, fmt.Errorf("query failed: %w", err)
}
```

**Good**: exhaustive mapping in `internal/desktop/commands.go` and structured IPC error serialization at `cmd/desktop/`.

```go
func MapOrderError(logger *slog.Logger, err error) *CommandError {
	var oe *domain.OrderError
	if !errors.As(err, &oe) {
		if logger != nil {
			logger.Error("desktop command failed", slog.Any("err", err))
		}
		return &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	switch oe.Kind {
	case domain.OrderErrValidation:
		return &CommandError{
			Kind:   ErrKindInvalid,
			Code:   "validation",
			Fields: []FieldError{{Field: oe.Validation.Field, Reason: oe.Validation.Reason}},
		}
	case domain.OrderErrEmptyOrder, domain.OrderErrTooManyLines,
		domain.OrderErrDuplicateLine, domain.OrderErrUnknownSKU:
		return &CommandError{Kind: ErrKindInvalid, Code: oe.Code()}
	case domain.OrderErrNotFound, domain.OrderErrLineNotFound:
		return &CommandError{Kind: ErrKindNotFound, Code: oe.Code()}
	case domain.OrderErrConflict, domain.OrderErrNotEditable, domain.OrderErrInvalidTransition:
		return &CommandError{Kind: ErrKindConflict, Code: oe.Code()}
	case domain.OrderErrCorrupt, domain.OrderErrInfrastructure:
		if logger != nil {
			logger.Error("desktop command failed", slog.String("code", oe.Code()), slog.Any("err", oe.Unwrap()))
		}
		return &CommandError{Kind: ErrKindInternal, Code: "internal", cause: oe}
	}
	return &CommandError{Kind: ErrKindInternal, Code: "internal", cause: oe}
}
```

At the Wails boundary (`cmd/desktop/services.go`), `encodeIPCError` marshals `*desktop.CommandError` to JSON (`{"kind":"conflict","code":"order.invalid_transition"}`) via Wails's error serializer (or an `ipcError` whose `Error()` returns that JSON) so the frontend client parses a structured `CommandError` instead of prose, while `internal/desktop` tests still inspect `*desktop.CommandError` directly with `errors.As`.

## DSK-05 Context-aware and panic-free commands

Bound Wails methods execute on Go goroutines, not the OS UI thread, yet an unbounded call still hangs the webview action and leaks goroutines, and an unrecovered panic terminates the entire desktop process without sending a `CommandError`. Give every bound method a bounded `context.WithTimeout` derived from the app shutdown context, pass `ctx` to every query and I/O step (BP-14), run long exports with `ctx.Err()` checks and cancellation (BP-13), and guard the boundary against unexpected panics (BP-02).

**Bad**

```go
func (o *OrdersService) ListOrders(req desktop.ListOrdersRequest) desktop.PageResponse[desktop.OrderSummaryResponse] {
	page, err := o.state.ListOrders(context.Background(), req) // ignores shutdown, no deadline
	if err != nil { panic(err) }                               // crashes the entire desktop app
	return page
}
```

**Good**

```go
func (o *OrdersService) ListOrders(req desktop.ListOrdersRequest) (resp desktop.PageResponse[desktop.OrderSummaryResponse], err error) {
	defer recoverIPC(o.rt.logger, &err) // logs stack once, returns CommandError(internal)
	ctx, cancel := context.WithTimeout(o.rt.Context(), 10*time.Second)
	defer cancel()
	resp, err = o.state.ListOrders(ctx, req)
	return resp, encodeIPCError(err)
}
```

## DSK-06 The webview is untrusted input

Any XSS or compromised npm package in the webview can invoke every bound Go method with arbitrary JSON. Enforce the same input bounds as the HTTP API (ADP-03, ADP-29): cap raw payload bytes before full decode where raw JSON enters, reject unknown fields (`dec.DisallowUnknownFields()`), cap slice lengths (`domain.MaxOrderLines`) before iterating, validate every string length in UTF-8 runes (`sharedkernel.BoundedText`, BP-08), and collect every field failure into `CommandError.Fields`.

**Bad**

```go
// Allocates and prices millions of lines; silently ignores extra "customer_id" or huge strings.
for _, l := range req.Lines {
	sku, _ := domain.ParseSKU(l.SKU)
	/* .. */
}
```

**Good**: bounded validation in `internal/desktop/commands.go` collecting all `FieldError` entries.

```go
var fields []FieldError
street, err := sharedkernel.BoundedText("street", req.Address.Street, domain.MaxStreetRunes)
if err != nil { fields = appendField(fields, err) }
city, err := sharedkernel.BoundedText("city", req.Address.City, domain.MaxCityRunes)
if err != nil { fields = appendField(fields, err) }
postal, err := sharedkernel.BoundedText("postal_code", req.Address.PostalCode, domain.MaxPostalRunes)
if err != nil { fields = appendField(fields, err) }
if len(req.Lines) > domain.MaxOrderLines {
	fields = append(fields, FieldError{Field: "lines", Reason: "too_many"})
}
lines := make([]application.RequestedLine, 0, min(len(req.Lines), domain.MaxOrderLines))
for i := 0; i < len(req.Lines) && i < domain.MaxOrderLines; i++ {
	sku, skuErr := domain.ParseSKU(req.Lines[i].SKU)
	if skuErr != nil { fields = appendField(fields, skuErr) }
	qty, qtyErr := domain.NewQuantity(req.Lines[i].Quantity)
	if qtyErr != nil { fields = appendField(fields, qtyErr) }
	if skuErr == nil && qtyErr == nil {
		lines = append(lines, application.RequestedLine{SKU: sku, Quantity: qty})
	}
}
if len(fields) > 0 {
	return CreatedResponse{}, &CommandError{Kind: ErrKindInvalid, Code: "validation", Fields: fields}
}
```

For raw JSON or file-import IPC endpoints, cap raw bytes (`const MaxOrderBytes = 64 * 1024`) and decode with `dec.DisallowUnknownFields()` plus a trailing-token check before passing the DTO to `*desktop.State`.

## DSK-07 No paths, URLs or programs from the webview

A bound method that writes to a path supplied by JavaScript lets an injected script overwrite `~/.zshrc` or startup files; accepting a raw URL opens `file://` or dangerous scheme handlers; accepting a program name turns the app into a shell. Always open OS file dialogs from Go (`runtime.SaveFileDialog` / `runtime.OpenFileDialog`), resolve external links through the closed `desktop.HelpTopic` switch (`desktop.HelpURL`), and confine app-internal file storage to app directories with `os.OpenRoot` (SEC-23).

**Bad**

```go
// Compromised webview chooses any file path or arbitrary URL.
func (o *OrdersService) ExportOrders(destinationPath string) error {
	return os.WriteFile(destinationPath, csvBytes, 0o644)
}
func (h *HelpService) OpenURL(rawURL string) {
	runtime.BrowserOpenURL(h.ctx, rawURL) // opens file:// or javascript: or attacker site
}
```

**Good**: Go opens the native save dialog after the role check (**(wails)**) and maps `HelpTopic` in `internal/desktop/commands.go`.

```go
// internal/desktop/commands.go
func HelpURL(topic HelpTopic) (string, error) {
	switch topic {
	case HelpTopicOrders:
		return "https://example.com/help/orders", nil
	case HelpTopicPrivacy:
		return "https://example.com/help/privacy", nil
	default:
		return "", &CommandError{Kind: ErrKindInvalid, Code: "validation", Fields: []FieldError{{Field: "topic", Reason: "invalid_value"}}}
	}
}
```

```go
// cmd/desktop/services.go (wails)
func (h *HelpService) OpenHelp(topic desktop.HelpTopic) error {
	url, err := desktop.HelpURL(topic)
	if err != nil { return encodeIPCError(err) }
	runtime.BrowserOpenURL(h.rt.Context(), url)
	return nil
}
```

## DSK-08 Progress events and atomic exports

Never poll a `GetExportStatus` bound method on a timer from JavaScript. Stream progress from Go using typed Wails events (`runtime.EventsEmit(ctx, "export-progress", progress)`) forwarded from a pure Go `onProgress func(desktop.ExportProgress)` callback. Read the rows from one owner-scoped SQLite read snapshot ordered by `(placed_at, id)` using a keyset cursor (never live `OFFSET`, which duplicates or drops rows when another window inserts or deletes, PRF-10), format rows into a single reused `bytes.Buffer` (PRF-06) through a `bufio.Writer` (PRF-07), write to a private temporary sibling (`0o600`), call `Flush()`, `Sync()` and `Close()`, and atomically `os.Rename` over the destination so cancellation or I/O failure never corrupts an existing file. Serve large binary data (such as an invoice PDF) through a dedicated Wails asset handler `http.Handler` (authenticated and owner-scoped), never as a JSON array of numbers.

**Bad**

```go
// Polled status map + direct truncation of destination before writes finish.
func (o *OrdersService) ExportStatus(jobID string) float64 { /* polled every 250ms */ }
f, _ := os.Create(destination) // truncates existing file before first row is read
```

**Good**: atomic `desktop.SaveExport` in `internal/desktop/commands.go` and Wails dialog wrapper in `cmd/desktop/services.go` (**(wails)**).

```go
// cmd/desktop/services.go (wails)
func (o *OrdersService) ExportOrders() (*desktop.ExportResponse, error) {
	if _, err := o.state.CustomerActor(); err != nil {
		return nil, encodeIPCError(err) // refuse before opening OS dialog
	}
	dst, err := runtime.SaveFileDialog(o.rt.Context(), runtime.SaveDialogOptions{
		DefaultFilename: "orders.csv",
		Filters:         []runtime.FileFilter{{DisplayName: "CSV", Pattern: "*.csv"}},
	})
	if err != nil || dst == "" {
		return nil, encodeIPCError(err) // user cancelled dialog
	}
	resp, err := o.state.ExportOrders(o.rt.Context(), dst, func(p desktop.ExportProgress) {
		runtime.EventsEmit(o.rt.Context(), "export-progress", p)
	})
	if err != nil { return nil, encodeIPCError(err) }
	return &resp, nil
}
```

```go
// internal/desktop/commands.go (start of SaveExport)
if err := ctx.Err(); err != nil {
	return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
}
dir := filepath.Dir(destination)
tmp, err := os.CreateTemp(dir, ".export-*.tmp")
if err != nil {
	return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
}
tmpPath := tmp.Name()
cleanup := true
defer func() {
	if cleanup {
		_ = os.Remove(tmpPath)
	}
}()
if err := tmp.Chmod(0o600); err != nil {
	_ = tmp.Close()
	return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
}
```

Stream rows with `bufio.NewWriterSize(tmp, 32*1024)` and a reusable `bytes.Buffer`. Check `ctx.Err()` before each row and again immediately before replacing the destination. Cancellation can arrive during the final progress callback or while the writer flushes.

```go
// internal/desktop/commands.go (end of SaveExport)
if err := bw.Flush(); err != nil {
	_ = tmp.Close()
	return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
}
if err := tmp.Sync(); err != nil {
	_ = tmp.Close()
	return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
}
if err := tmp.Close(); err != nil {
	return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
}
if err := ctx.Err(); err != nil {
	return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
}
if err := os.Rename(tmpPath, destination); err != nil {
	return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
}
cleanup = false
return ExportResponse{Written: written}, nil
```

## DSK-17 Tests without a window

Because `cmd/desktop/services.go` only unwraps Wails context/dialogs and calls `*desktop.State`, every command, authorization rule, validation error and atomic export failure mode is tested directly in `internal/desktop/commands_test.go` over `InMemory*` fakes with `go test -race ./internal/desktop/...` — no Wails runtime, no display server, and no webview dependencies in CI.

```go
func TestCustomerCannotConfirmAndExportPreservesPreviousFile(t *testing.T) {
	ctx := context.Background()
	customer := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleCustomer}
	repo := fakes.NewInMemoryOrderRepository()
	sku, _ := domain.ParseSKU("BOOK-1")
	price, _ := domain.NewMoney(1200, domain.CurrencyUSD)
	state := desktop.NewState(desktop.StateDeps{
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		CurrentActor: func() sharedkernel.Actor { return customer },
		PlaceOrder:   application.NewPlaceOrder(repo, fakes.NewInMemoryCatalog(map[domain.SKU]domain.Money{sku: price})),
		CancelOrder:  application.NewCancelOrder(repo),
		ConfirmOrder: application.NewConfirmOrder(repo),
		OrderQueries: repo,
	})

	created, err := state.PlaceOrder(ctx, desktop.PlaceOrderRequest{
		Address: desktop.AddressRequest{Street: "123 Main St", City: "Lima", PostalCode: "15001"},
		Lines:   []desktop.LineRequest{{SKU: "BOOK-1", Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("PlaceOrder() err = %v", err)
	}
	err = state.ConfirmOrder(ctx, created.ID)
	var cmdErr *desktop.CommandError
	if !errors.As(err, &cmdErr) || cmdErr.Kind != desktop.ErrKindForbidden {
		t.Errorf("ConfirmOrder(customer) err = %v, want CommandError(forbidden)", err)
	}
}
```

Test cancellation before an empty export, between rows and from the last progress callback. For each cancellation or failed read, verify the previous file's bytes remain intact and no `.export-*.tmp` sibling remains.

## Pitfalls

- Returning raw `err.Error()` from a Wails bound method: the UI cannot switch on stable codes and SQLite internals reach the screen (DSK-04).
- Adding `json` tags to `domain.Order` or `application.OrderView` "just for Wails bindings": couples wire format to domain packages (`tools/checkrules` rejects it, DSK-03, DOM-01).
- Accepting `customer_id`, `role` or `path` from the webview payload: any frontend XSS impersonates users or overwrites arbitrary files (DSK-03, DSK-07, SEC-05).
- Opening `runtime.SaveFileDialog` before verifying the caller's role: unauthorized callers can prompt dialogs or probe paths (DSK-03, DSK-07).
- Polling `ExportStatus` with `setInterval` instead of `EventsEmit`: adds shared mutable job maps and wakes both processes continuously (DSK-08).
- Opening the destination file directly with `os.Create`: a failed read or cancellation destroys the user's previous export (DSK-08).
