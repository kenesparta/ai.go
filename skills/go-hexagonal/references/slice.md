# Extract cancellation from a Go handler

## HEX-02 Wiring belongs outside the use case

**Bad** — Start a separate fake in each constructor during a test. The cancellation does not reach the store holding the fixture.

```go
func disconnected() (*application.CancelOrder, application.OrderQueries) {
	return application.NewCancelOrder(fakes.NewInMemoryOrderRepository()),
		fakes.NewInMemoryOrderRepository()
}
```

**Good** — Compose at the test boundary. A single fake implements the two distinct interfaces. In production construct the write and query adapters over the intended store in the app's startup path.

```go
func wired(o *domain.Order) (*application.CancelOrder, application.OrderQueries) {
	store := fakes.NewInMemoryOrderRepository(o)
	return application.NewCancelOrder(store), store
}
```

| Crossing | Scope and failure |
|---|---|
| HTTP → `CancelOrderCommand` | Authenticate and check permission, parse the order ID and take the actor from the verified principal. Pass the request context. |
| `Execute` → `FindByID` | Supply ID and owner. Absence becomes `ErrOrderNotFound`. Return infrastructure errors intact. |
| `Order.Cancel` → `Update` | Persist against the original revision with the events in the same transaction. A rejected transition performs no write. |
| Result → HTTP | Translate once through the app mapper. Hide non-ownership. Log an operational failure at the handling boundary. |

## HEX-04 One contract for both implementations

**Bad** — A compile check is the entire test.

```go
var _ application.OrderRepository = (*fakes.InMemoryOrderRepository)(nil)
```

**Good** — Pass a freshly seeded placed order and its repository to the same helper for each adapter. The two loads must be independent. Use a fixed valid transition instant at or after placement.

```go
func checkStaleWriter(t *testing.T, repo application.OrderRepository, o *domain.Order) {
	t.Helper()
	ctx := t.Context()
	load := func() *application.LoadedOrder {
		got, err := repo.FindByID(ctx, o.ID(), o.CustomerID())
		if err != nil || got == nil {
			t.Fatalf("FindByID() = (%v, %v), want owned order", got, err)
		}
		return got
	}
	first, second := load(), load()
	if err := first.Order.Cancel(o.PlacedAt()); err != nil {
		t.Fatal(err)
	}
	if err := second.Order.Confirm(o.PlacedAt()); err != nil {
		t.Fatal(err)
	}
	save := func(x *application.LoadedOrder) error {
		return repo.Update(ctx, x.Order, x.Revision, x.Order.TakeEvents())
	}
	if err := save(first); err != nil {
		t.Fatal(err)
	}
	if err := save(second); !errors.Is(err, domain.ErrOrderConflict) {
		t.Fatalf("stale update = %v, want conflict", err)
	}
	if got := load().Order.Status(); got != domain.StatusCancelled {
		t.Errorf("status = %v, want cancelled", got)
	}
}
```

Also inspect `RecordedEvents()` on the fake and the outbox on the real store. Require exactly the winning event since seeding. Repeat with a different owner and an already canceled context. An unavailable database leaves the real contract unverified.

## HEX-05 Extract one write

**Bad** — Run the old SQL and the new path for the same request to compare results. The second path observes changed state and can duplicate effects.

**Good** — Capture the public status, stable error code, changed rows and emitted events for an owner, a stranger, a conflict and a forced rollback. Run each implementation against independently reset fixtures. Move the decision to the root and orchestration to the use case. Let the adapter own begin, conditional update, outbox, commit and rollback. Switch the injected dependency after parity. Keep rollback compatible with stored data and in-flight messages.
