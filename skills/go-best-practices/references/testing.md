# Testing

Contents:

- [BP-23 Assert exact error kinds with stdlib testing](#bp-23-assert-exact-error-kinds-with-stdlib-testing)
- [BP-24 One invalid field and both sides of every limit](#bp-24-one-invalid-field-and-both-sides-of-every-limit)
- [BP-25 State the rule and prove tests can fail](#bp-25-state-the-rule-and-prove-tests-can-fail)
- [BP-26 Hand-written concurrency-safe fakes](#bp-26-hand-written-concurrency-safe-fakes)
- [BP-27 Inject time and paths and test timers with synctest](#bp-27-inject-time-and-paths-and-test-timers-with-synctest)
- [BP-28 Fuzz parsers and verify lifecycles against a model](#bp-28-fuzz-parsers-and-verify-lifecycles-against-a-model)
- [BP-29 One valid fixture per aggregate](#bp-29-one-valid-fixture-per-aggregate)
- [Pitfalls](#pitfalls)

## BP-23 Assert exact error kinds with stdlib testing

Use stdlib `testing` (`t.Errorf`, `t.Fatalf`, `t.Run`) without third-party assertion frameworks. Never check only `err != nil`: assert the exact error kind via `errors.Is` or `errors.As` and print both got and want values (`"Ship() err = %v, want %v"`).

**Bad**

```go
func TestPlacedOrderCannotShip(t *testing.T) {
	o := orderIn(t, domain.StatusPlaced)
	if err := o.Ship(fixedNow); err == nil {
		t.Fatal("expected error") // passes on ErrOrderValidation or any unrelated bug
	}
}
```

**Good**

```go
func TestPlacedOrderCannotShip(t *testing.T) {
	o := orderIn(t, domain.StatusPlaced)
	err := o.Ship(fixedNow)
	if !errors.Is(err, domain.ErrOrderInvalidTransition) {
		t.Fatalf("Ship() err = %v, want %v", err, domain.ErrOrderInvalidTransition)
	}
}

func TestQuantityRejectsZero(t *testing.T) {
	_, err := domain.NewQuantity(0)
	var ve sharedkernel.ValidationError
	if !errors.As(err, &ve) || ve.Field != "quantity" || ve.Reason != "out_of_range" {
		t.Fatalf("NewQuantity(0) err = %v, want ValidationError(quantity, out_of_range)", err)
	}
}
```

## BP-24 One invalid field and both sides of every limit

A negative test that invalidates several fields at once keeps passing even if one check is deleted. Keep every other field valid, test both sides of every limit (`0`/`1` and `1000`/`1001`), and test string lengths with multi-byte UTF-8 runes so byte-counting bugs fail.

**Bad**

```go
func TestRejectsBadAddress(t *testing.T) {
	if _, err := domain.NewDeliveryAddress("", "", ""); err == nil { // deleting city check still passes
		t.Fatal("expected error")
	}
	if _, err := domain.NewDeliveryAddress(strings.Repeat("a", 500), "Lima", "15001"); err == nil {
		t.Fatal("expected error") // ASCII only, far past boundary
	}
}
```

**Good**

```go
func TestStreetBoundaryUsesRunes(t *testing.T) {
	atLimit := strings.Repeat("ñ", domain.MaxStreetRunes)
	if _, err := domain.NewDeliveryAddress(atLimit, "Lima", "15001"); err != nil {
		t.Fatalf("at limit (%d runes) err = %v, want nil", domain.MaxStreetRunes, err)
	}
	_, err := domain.NewDeliveryAddress(atLimit+"ñ", "Lima", "15001")
	var ve sharedkernel.ValidationError
	if !errors.As(err, &ve) || ve.Field != "street" || ve.Reason != "too_long" {
		t.Fatalf("over limit err = %v, want ValidationError(street, too_long)", err)
	}
}
```

## BP-25 State the rule and prove tests can fail

Write assertions from the requirement, not from whatever today's implementation happens to output. Run `go test -race ./...` on every change, and mentally or locally verify that a one-line bug (allowing a forbidden transition, flipping `>` to `>=`) turns the test red.

**Bad**: the assertion sits inside `if err != nil`, so a buggy `Ship` returning `nil` passes silently.

```go
func TestRejectsShippingPlacedOrder(t *testing.T) {
	o := orderIn(t, domain.StatusPlaced)
	if err := o.Ship(fixedNow); err != nil {
		if !errors.Is(err, domain.ErrOrderInvalidTransition) {
			t.Errorf("got %v", err)
		}
	}
}
```

**Good**: the Good test in BP-23 fails immediately if `advanceTo` wrongly allows `StatusPlaced -> StatusShipped`.

## BP-26 Hand-written concurrency-safe fakes

Put hand-written fakes (`InMemoryOrderRepository`, `InMemoryCatalog`) under `internal/<bc>/application/fakes/`. Guard shared state with `sync.Mutex`, clone stored aggregates so tests cannot bypass repository semantics, and record outputs (`RecordedEvents()`) so tests assert outcomes instead of call order. `depguard` bans `go.uber.org/mock` and `github.com/stretchr/testify/mock`; never leave panicking stubs.

**Bad**

```go
type stubOrders struct{}

func (stubOrders) FindByID(context.Context, domain.OrderID, sharedkernel.UserID) (*application.LoadedOrder, error) {
	panic("not implemented")
}
func (stubOrders) Insert(context.Context, *domain.Order, []domain.OrderEvent) error {
	return nil // records nothing
}
```

**Good**: uses the model's concurrency-safe fakes and asserts persisted state and recorded events.

```go
func TestPlaceOrderRecordsEvent(t *testing.T) {
	sku, _ := domain.ParseSKU("BOOK-1")
	qty, _ := domain.NewQuantity(2)
	price, _ := domain.NewMoney(1200, domain.CurrencyEUR)
	repo := fakes.NewInMemoryOrderRepository()
	cat := fakes.NewInMemoryCatalog(map[domain.SKU]domain.Money{sku: price})

	uc := application.NewPlaceOrder(repo, cat).WithClock(func() time.Time { return fixedNow })
	id, err := uc.Execute(context.Background(), application.PlaceOrderCommand{
		Actor:   sharedkernel.NewUserID(),
		Address: validAddress(t),
		Lines:   []application.RequestedLine{{SKU: sku, Quantity: qty}},
	})
	if err != nil {
		t.Fatalf("Execute() err = %v", err)
	}
	events := repo.RecordedEvents()
	if len(events) != 1 {
		t.Fatalf("len(RecordedEvents()) = %d, want 1", len(events))
	}
	placed, ok := events[0].(domain.OrderPlaced)
	if !ok || placed.OrderID != id {
		t.Fatalf("event[0] = %#v, want OrderPlaced(%s)", events[0], id)
	}
}
```

## BP-27 Inject time and paths and test timers with synctest

Code that calls `time.Now()`, `os.Getwd()`, or mutates global env vars cannot be tested reliably in parallel (`forbidigo` bans `os.Chdir`/`os.Getwd` and `time.Sleep` in tests). Pass `now time.Time`, explicit root paths (`t.TempDir()`), and config values into constructors (use `t.Setenv` only in non-parallel env-loader tests). For concurrent timers, deadlines and retries, use `testing/synctest` so virtual time advances instantaneously with zero flake.

**Bad**

```go
func IsOverdue(o *domain.Order) bool {
	return o.Status() == domain.StatusPlaced && time.Since(o.PlacedAt()) > 7*24*time.Hour
}
```

**Good**: deterministic `now` injection, plus `testing/synctest` for real timer logic.

```go
func IsOverdue(o *domain.Order, now time.Time) bool {
	return o.Status() == domain.StatusPlaced && now.Sub(o.PlacedAt()) > 7*24*time.Hour
}

func TestDeadlineCancelsWaiter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		time.Sleep(5 * time.Second) // virtual clock inside synctest bubble
		synctest.Wait()
		if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			t.Fatalf("ctx.Err() = %v, want DeadlineExceeded", ctx.Err())
		}
	})
}
```

## BP-28 Fuzz parsers and verify lifecycles against a model

Hand-picked cases miss edge inputs. Add a native `func Fuzz*(f *testing.F)` target for every parser of untrusted input asserting no panics and idempotent round-trips. For every ≥3-state `*Status` lifecycle, add a seeded reference-model test checking arbitrary step sequences against an independent transition table (`tools/checkrules` checks test coverage of every ≥3-state `*Status` type).

**Bad**: tests only one clean ASCII SKU.

```go
func TestParseSKU(t *testing.T) {
	if _, err := domain.ParseSKU("BOOK-1"); err != nil {
		t.Fatalf("ParseSKU() err = %v", err)
	}
}
```

**Good**: native fuzz target and seeded lifecycle model from `internal/orders/domain/order_test.go`.

```go
func FuzzParseSKU(f *testing.F) {
	f.Add("BOOK-1")
	f.Add("  abc-123  ")
	f.Add("")
	f.Fuzz(func(t *testing.T, raw string) {
		sku, err := domain.ParseSKU(raw)
		if err != nil {
			return
		}
		if sku.IsZero() {
			t.Fatalf("ParseSKU(%q) returned zero SKU", raw)
		}
		again, err := domain.ParseSKU(sku.String())
		if err != nil || again != sku {
			t.Fatalf("ParseSKU not idempotent for %q", raw)
		}
	})
}
```

```go
func TestOrderLifecycleReferenceModel(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 99))
	for range 200 {
		o := orderIn(t, domain.StatusPlaced)
		model := domain.StatusPlaced
		for stepIdx := range 8 {
			at := fixedNow.Add(time.Duration(stepIdx+1) * time.Minute)
			var err error
			var wantOK bool
			var next domain.OrderStatus
			switch rng.IntN(3) {
			case 0:
				err, wantOK, next = o.Confirm(at), model == domain.StatusPlaced, domain.StatusConfirmed
			case 1:
				err, wantOK, next = o.Ship(at), model == domain.StatusConfirmed, domain.StatusShipped
			case 2:
				err, wantOK, next = o.Cancel(at), model == domain.StatusPlaced || model == domain.StatusConfirmed, domain.StatusCancelled
			}
			if wantOK && err != nil {
				t.Fatalf("valid transition from %s failed: %v", model, err)
			}
			if wantOK {
				model = next
			} else if !errors.Is(err, domain.ErrOrderInvalidTransition) {
				t.Fatalf("invalid transition from %s err = %v", model, err)
			}
			if o.Status() != model {
				t.Fatalf("Status() = %s, want %s", o.Status(), model)
			}
		}
	}
}
```

## BP-29 One valid fixture per aggregate

Keep one deterministic fixture helper per aggregate (`orderIn(t, status)`, `validAddress(t)`, `validLine(t, ...)`) marked with `t.Helper()` and a fixed `fixedNow`. Each test changes only the one input it cares about; never use unseeded randomness or `time.Now()`.

**Bad**: repeats full construction inline and uses the wall clock as a seed.

```go
func TestCannotShipCancelled(t *testing.T) {
	now := time.Now()
	qty, _ := domain.NewQuantity(int32(now.Nanosecond()%9 + 1)) // non-deterministic
	sku, _ := domain.ParseSKU("X1")
	price, _ := domain.NewMoney(99, domain.CurrencyUSD)
	line, _ := domain.NewOrderLine(sku, qty, price)
	addr, _ := domain.NewDeliveryAddress("a", "b", "c")
	o, _ := domain.PlaceOrder(domain.NewOrderID(), sharedkernel.NewUserID(), addr, []domain.OrderLine{line}, now)
	_ = o.Cancel(now)
	if !errors.Is(o.Ship(now), domain.ErrOrderInvalidTransition) {
		t.Fatal("expected transition error")
	}
}
```

**Good**: reuses the single fixture helper and deterministic `fixedNow`.

```go
func TestCannotShipCancelled(t *testing.T) {
	o := orderIn(t, domain.StatusCancelled)
	if err := o.Ship(fixedNow); !errors.Is(err, domain.ErrOrderInvalidTransition) {
		t.Fatalf("Ship() err = %v, want %v", err, domain.ErrOrderInvalidTransition)
	}
}
```

## Pitfalls

- Asserting `err.Error() == "order not found"` couples tests to prose instead of `errors.Is` or `Code()` (BP-23, BP-25).
- Omitting `t.Helper()` on fixture functions reports failure line numbers inside the helper instead of the failing test (BP-29).
- Building a reference model by calling the production method under test mirrors every bug; write the transition table independently (BP-28).
- Running `go test ./...` without `-race` misses concurrent map writes and unsynchronized fake access (BP-25, BP-26).
- Calling `t.Parallel()` in a test that uses `t.Setenv` panics at runtime; inject a config struct instead (BP-27).
