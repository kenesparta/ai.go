# Lifecycles

State machines on aggregates: `Order` moves `StatusPlaced` → `StatusConfirmed` → `StatusShipped`, and `StatusPlaced` or `StatusConfirmed` → `StatusCancelled`.

Contents:

- [DOM-20 One exported method per step and one unexported advanceTo](#dom-20-one-exported-method-per-step-and-one-unexported-advanceto)
- [DOM-21 A rejected call leaves the aggregate unchanged](#dom-21-a-rejected-call-leaves-the-aggregate-unchanged)
- [Pitfalls](#pitfalls)

## DOM-20 One exported method per step and one unexported advanceTo

Model each business transition as its own exported method taking that step's required data (`Confirm(now)`, `Ship(now)`, `Cancel(now)`). Centralize the allowed state graph in one unexported `advanceTo(next OrderStatus) error` method. Never export `SetStatus(OrderStatus)` or a generic `Advance(OrderStatus)`: generic transitions cannot enforce step-specific inputs (`shippedAt`) and push sequence rules out to callers and handlers.

**Bad**: generic `Advance` skips step-specific data and lets any caller jump states.

```go
func (o *Order) Advance(next OrderStatus) error {
	// Who sets shippedAt? Which event is recorded? Every caller has to guess.
	o.status = next
	return nil
}
```

**Good**: dedicated step methods delegating sequence validation to unexported `advanceTo` (`internal/orders/domain/order.go`).

```go
func (o *Order) Confirm(now time.Time) error {
	if now.IsZero() {
		return NewOrderValidationError(sharedkernel.ValidationError{Field: "occurred_at", Reason: "required"})
	}
	if err := o.advanceTo(StatusConfirmed); err != nil {
		return err
	}
	o.events = append(o.events, OrderConfirmed{OrderID: o.id, OccurredAt: now.UTC()})
	return nil
}

func (o *Order) advanceTo(next OrderStatus) error {
	valid := false
	switch o.status {
	case StatusPlaced:
		valid = next == StatusConfirmed || next == StatusCancelled
	case StatusConfirmed:
		valid = next == StatusShipped || next == StatusCancelled
	case StatusShipped, StatusCancelled:
		valid = false
	}
	if !valid {
		return NewOrderTransitionError(o.status, next)
	}
	o.status = next
	return nil
}
```

## DOM-21 A rejected call leaves the aggregate unchanged

Validate every precondition before the first field write, and only append events or update fields after `advanceTo` succeeds. For multi-field mutations (`ChangeQuantity`), build and validate a candidate copy before swapping `o.lines`.

Prove lifecycle integrity with two tests (`tools/checkrules` verifies every ≥3-state `*Status` enum is covered by BC tests):
1. A table test covering every `(state × transition)` pair asserting exact error kind (`errors.Is(err, domain.ErrOrderInvalidTransition)`), unchanged status and fields, and zero newly recorded events.
2. A seeded reference-model test applying random step sequences against an independent transition table (BP-28).

**Bad**: mutates `o.shippedAt` before checking whether the transition is legal.

```go
func (o *Order) Ship(now time.Time) error {
	utcNow := now.UTC()
	o.shippedAt = &utcNow // leaves shippedAt set if advanceTo rejects StatusPlaced
	if err := o.advanceTo(StatusShipped); err != nil {
		return err
	}
	o.events = append(o.events, OrderShipped{OrderID: o.id, OccurredAt: utcNow})
	return nil
}
```

**Good**: validates input and `advanceTo` before writing `o.shippedAt`, paired with a full transition-matrix test (`internal/orders/domain/order_test.go`).

```go
func (o *Order) Ship(now time.Time) error {
	if now.IsZero() {
		return NewOrderValidationError(sharedkernel.ValidationError{Field: "shipped_at", Reason: "required"})
	}
	if err := o.advanceTo(StatusShipped); err != nil {
		return err
	}
	utcNow := now.UTC()
	o.shippedAt = &utcNow
	o.events = append(o.events, OrderShipped{OrderID: o.id, OccurredAt: utcNow})
	return nil
}
```

```go
func TestOrderStateTransitionMatrix(t *testing.T) {
	statuses := []domain.OrderStatus{
		domain.StatusPlaced, domain.StatusConfirmed, domain.StatusShipped, domain.StatusCancelled,
	}
	for _, from := range statuses {
		t.Run(string(from)+"_ship", func(t *testing.T) {
			o := orderIn(t, from)
			beforeShipped := o.ShippedAt()
			err := o.Ship(fixedNow.Add(5 * time.Minute))
			if from == domain.StatusConfirmed {
				if err != nil || o.Status() != domain.StatusShipped || len(o.TakeEvents()) != 1 {
					t.Fatalf("Ship() from confirmed = (%s, %v), want shipped + 1 event", o.Status(), err)
				}
				return
			}
			if !errors.Is(err, domain.ErrOrderInvalidTransition) {
				t.Fatalf("Ship() from %s err = %v, want ErrOrderInvalidTransition", from, err)
			}
			if o.Status() != from || (beforeShipped == nil) != (o.ShippedAt() == nil) || len(o.TakeEvents()) != 0 {
				t.Fatalf("rejected Ship() from %s mutated aggregate or emitted events", from)
			}
		})
	}
}
```

## Pitfalls

- Checking `o.status == StatusPlaced` inside `Confirm` while also maintaining a second switch in `Cancel` splits the state graph across methods; keep the transition table in `advanceTo` alone (DOM-20).
- Mutating `o.lines[idx]` in place before checking `validateLines` leaves the aggregate holding an overflowing total when validation fails (DOM-21).
- Testing only the happy path (`Placed → Confirmed → Shipped`) misses forbidden shortcuts like `Placed → Shipped` or `Cancelled → Confirmed` (DOM-21, BP-28).
- Forgetting to drain `o.TakeEvents()` in the fixture `orderIn(t, status)` causes transition assertions to count setup events instead of step events (DOM-21, DOM-19).
