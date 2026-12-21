# Errors

Contents:

- [BP-01 Typed errors for callers and opaque errors at boundaries](#bp-01-typed-errors-for-callers-and-opaque-errors-at-boundaries)
- [BP-02 No panics or ignored errors on input paths](#bp-02-no-panics-or-ignored-errors-on-input-paths)
- [BP-03 Preserve causes with error wrapping and clean messages](#bp-03-preserve-causes-with-error-wrapping-and-clean-messages)
- [BP-04 Log an error once](#bp-04-log-an-error-once)
- [Pitfalls](#pitfalls)

## BP-01 Typed errors for callers and opaque errors at boundaries

A caller that branches on a failure (404 vs 409 vs 500, retry or abort) needs a typed error (`*domain.OrderError`) or exported sentinel (`domain.ErrOrderNotFound`) that matches via `errors.Is` or `errors.As`. Opaque `fmt.Errorf("...")` values belong only at binary boundaries (`cmd/cli/main.go`, `cmd/api/main.go`) where the error is formatted for a human or stderr and never branched on again.

**Bad**: callers cannot distinguish a missing order from a database outage without parsing strings.

```go
func LoadOrder(ctx context.Context, orders application.OrderRepository, id domain.OrderID, owner sharedkernel.UserID) (*application.LoadedOrder, error) {
	loaded, err := orders.FindByID(ctx, id, owner)
	if err != nil {
		return nil, fmt.Errorf("db failed: %v", err)
	}
	if loaded == nil {
		return nil, fmt.Errorf("order %s not found", id)
	}
	return loaded, nil
}
```

**Good**: libraries and use cases return typed aggregate errors; `cmd/cli` adds context at the top.

```go
func LoadOrder(ctx context.Context, orders application.OrderRepository, id domain.OrderID, owner sharedkernel.UserID) (*application.LoadedOrder, error) {
	loaded, err := orders.FindByID(ctx, id, owner)
	if err != nil {
		return nil, err
	}
	if loaded == nil {
		return nil, domain.ErrOrderNotFound
	}
	return loaded, nil
}

// cmd/cli/main.go boundary where errors are only reported to stderr.
func importPricesCmd(ctx context.Context, path string) error {
	rows, err := readPrices(ctx, path)
	if err != nil {
		return fmt.Errorf("import prices from %s: %w", path, err)
	}
	fmt.Fprintf(os.Stderr, "validated %d price rows\n", len(rows))
	return nil
}
```

## BP-02 No panics or ignored errors on input paths

Any value coming from an HTTP request, file, message, environment variable or database row can be malformed. Calling `panic`, ignoring errors with `_ = fn()`, or indexing `parts[1]` without checking `len(parts)` turns bad input into a crashed process or silent corruption. Check bounds, return `error`, and let `errcheck` and `forbidigo` enforce it.

`panic` is reserved for unreachable programmer invariants (such as a failed `crypto/rand.Read` inside `NewUUIDv7` or broken startup wiring), never input-dependent paths.

**Bad**

```go
func ParsePriceRow(line string) (domain.SKU, domain.Money) {
	parts := strings.Split(line, ",")
	sku, _ := domain.ParseSKU(parts[0])              // ignores error; zero SKU leaks
	cents, err := strconv.ParseInt(parts[1], 10, 64) // panics if no comma
	if err != nil {
		panic(err) // crashes CLI or HTTP handler on bad file input
	}
	money, _ := domain.NewMoney(cents, domain.CurrencyEUR)
	return sku, money
}
```

**Good**

```go
func ParsePriceRow(line string) (domain.SKU, domain.Money, error) {
	rawSKU, rawCents, ok := strings.Cut(line, ",")
	if !ok {
		return domain.SKU{}, domain.Money{}, sharedkernel.ValidationError{Field: "row", Reason: "invalid_format"}
	}
	sku, err := domain.ParseSKU(rawSKU)
	if err != nil {
		return domain.SKU{}, domain.Money{}, err
	}
	cents, err := strconv.ParseInt(strings.TrimSpace(rawCents), 10, 64)
	if err != nil {
		return domain.SKU{}, domain.Money{}, sharedkernel.ValidationError{Field: "amount", Reason: "not_a_number"}
	}
	money, err := domain.NewMoney(cents, domain.CurrencyEUR)
	if err != nil {
		return domain.SKU{}, domain.Money{}, err
	}
	return sku, money, nil
}
```

## BP-03 Preserve causes with error wrapping and clean messages

The error chain lets on-call engineers inspect root causes with `errors.Is` and `errors.As` (`errorlint`). Wrap causes with `%w` or store them for `Unwrap() error`. Error strings are lowercase with no trailing punctuation and never embed `%#v` or `%+v` dumps. Never compare or substring-match `err.Error()` to decide control flow.

Intentional parse-to-code conversions (`ParseOrderID`, `ParsePriceRow`) discard the raw parser text on purpose because `ValidationError` holds only static `Field` and `Reason` codes so secrets or PII never echo into responses (DOM-15, SEC-14).

**Bad**: drops the cause with `%v`, capitalizes and punctuates, and dumps struct internals.

```go
type RowError struct {
	Row int
	Msg string
}

func (e *RowError) Error() string {
	return fmt.Sprintf("Row %d failed: %#v.", e.Row, e.Msg)
}

func ReadPrices(r io.Reader) ([]domain.SKU, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("Failed to read file: %v.", err) // breaks errors.Is/As
	}
	_ = data
	return nil, nil
}
```

**Good**: bounded read, preserved cause via `Unwrap()`, lowercase message, no trailing period.

```go
type RowError struct {
	Row   int
	Cause error
}

func (e *RowError) Error() string {
	return fmt.Sprintf("price row %d is invalid", e.Row)
}

func (e *RowError) Unwrap() error { return e.Cause }

func ReadPrices(r io.Reader, maxBytes int64) ([]domain.SKU, error) {
	limited := io.LimitReader(r, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read price stream: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("price stream exceeds %d bytes", maxBytes)
	}
	var skus []domain.SKU
	for i, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		sku, err := domain.ParseSKU(line)
		if err != nil {
			return nil, &RowError{Row: i + 1, Cause: err}
		}
		skus = append(skus, sku)
	}
	return skus, nil
}
```

Infrastructure errors follow the same pattern: `domain.NewOrderInfraError(err)` wraps the driver error in `*sharedkernel.InfraError`, keeping `Error()` generic while exposing the driver error through `Unwrap()`.

## BP-04 Log an error once

Log an error only at the boundary that handles it (HTTP error mapper, worker dead-letter handler, CLI `main`). Code that returns an error never logs it too; otherwise one outage emits duplicate log lines across repository, use case, and handler. Log 5xx-class failures with their structured attributes and cause; expected client outcomes (`ErrOrderNotFound`, `ErrOrderInvalidTransition`) are not error-level log entries.

**Bad**: logs in the use case and returns the same error to the HTTP handler.

```go
loaded, err := uc.orders.FindByID(ctx, cmd.OrderID, cmd.Actor)
if err != nil {
	uc.logger.ErrorContext(ctx, "failed to load order", slog.Any("err", err)) // logged here
	return err                                                               // and again in WriteProblem
}
```

**Good**: propagate `err` unchanged; the HTTP boundary logs 5xx causes once (matching `httpapi.WriteProblem`).

```go
func WriteOrderFailure(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	apiErr := FromOrderError(err)
	if apiErr.Status >= http.StatusInternalServerError && logger != nil {
		logger.ErrorContext(r.Context(), "order request failed",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.String("code", apiErr.Code),
			slog.Any("err", apiErr.Unwrap()),
		)
	}
	WriteProblem(w, r, nil, apiErr)
}
```

## Pitfalls

- Checking `strings.Contains(err.Error(), "duplicate key")` instead of `var pgErr *pgconn.PgError; errors.As(err, &pgErr) && pgErr.Code == "23505"` breaks across driver versions (`errorlint`, BP-03).
- Writing `err == domain.ErrOrderNotFound` instead of `errors.Is(err, domain.ErrOrderNotFound)` misses wrapped errors (`errorlint`, BP-01, BP-03).
- Ignoring `rows.Close()` or `file.Close()` errors on write paths hides truncated flushes (BP-02, PRF-07).
- Returning `nil, nil` when `os.Open` or a query fails turns an I/O outage into an empty result set that can trigger destructive cleanup (BP-02, ADP-17).
