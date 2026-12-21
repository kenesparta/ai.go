# Entities and aggregates

Entity and aggregate-root design: encapsulation, creation vs rehydration, invariants, time/ID injection, children and strict error reporting.

Contents:

- [DOM-09 Unexported fields getters and pointer-receiver verbs](#dom-09-unexported-fields-getters-and-pointer-receiver-verbs)
- [DOM-10 Create with domain verbs and rehydrate with FromPersistence](#dom-10-create-with-domain-verbs-and-rehydrate-with-frompersistence)
- [DOM-11 Cross-field invariants live in the aggregate](#dom-11-cross-field-invariants-live-in-the-aggregate)
- [DOM-12 Clock and new IDs are parameters](#dom-12-clock-and-new-ids-are-parameters)
- [DOM-22 Children change only through the aggregate root](#dom-22-children-change-only-through-the-aggregate-root)
- [DOM-23 Invalid operations return errors never silent no-ops](#dom-23-invalid-operations-return-errors-never-silent-no-ops)
- [Pitfalls](#pitfalls)

## DOM-09 Unexported fields getters and pointer-receiver verbs

Keep all entity and aggregate fields unexported so external packages cannot break invariants. Expose read accessors named after the field with no `Get` prefix (`Status()`, `Lines()`, `PlacedAt()`), and never expose setters (`SetStatus`). Every state change is a pointer-receiver domain verb returning `error` (`func (o *Order) Confirm(now time.Time) error`) that rejects invalid source states.

**Bad**: exported fields and setters let any adapter put `Order` in an impossible state.

```go
type Order struct {
	Status OrderStatus
	Lines  []OrderLine
}

func (o *Order) SetStatus(s OrderStatus) { o.Status = s }
```

**Good**: unexported fields, getters without `Get`, and defensive copies (`internal/orders/domain/order.go`).

```go
type Order struct {
	id         OrderID
	customerID sharedkernel.UserID
	status     OrderStatus
	address    DeliveryAddress
	lines      []OrderLine
	placedAt   time.Time
	shippedAt  *time.Time
	events     []OrderEvent
}

func (o *Order) Status() OrderStatus { return o.status }
func (o *Order) Lines() []OrderLine  { return slices.Clone(o.lines) }
```

## DOM-10 Create with domain verbs and rehydrate with FromPersistence

There are exactly two ways to build an aggregate:

1. **Creation** via a named domain verb (`PlaceOrder`, `RegisterUser`): enforces creation invariants, initializes the opening state, and records the opening event (if the aggregate uses events).
2. **Rehydration** via `<Agg>FromPersistence` (`OrderFromPersistence`, `UserFromPersistence`): accepts already-validated VOs, enforces cross-field structural invariants (mixed currency, overflowing total, `StatusShipped` vs `shippedAt != nil`), never runs clock or policy checks, never records events, and returns `ErrOrderCorrupt` (mapped to HTTP 500, never 422) on broken rows.

**Bad**: one shared `NewOrder` constructor either skips creation rules or re-runs them when loading stored rows.

```go
func NewOrder(id OrderID, customerID sharedkernel.UserID, status OrderStatus, lines []OrderLine) *Order {
	return &Order{id: id, customerID: customerID, status: status, lines: lines}
}
```

**Good**: distinct `PlaceOrder` and `OrderFromPersistence` (`internal/orders/domain/order.go`).

```go
func OrderFromPersistence(
	id OrderID,
	customerID sharedkernel.UserID,
	status OrderStatus,
	address DeliveryAddress,
	lines []OrderLine,
	placedAt time.Time,
	shippedAt *time.Time,
) (*Order, error) {
	if id.IsZero() || customerID.IsZero() || !status.IsValid() || address.IsZero() || placedAt.IsZero() {
		return nil, NewOrderCorruptError("missing required order field")
	}
	if (status == StatusShipped) != (shippedAt != nil) {
		return nil, NewOrderCorruptError("shipped_at disagrees with status")
	}
	cloned, err := validateLines(lines)
	if err != nil {
		return nil, NewOrderCorruptError(err.Error())
	}
	var shipCopy *time.Time
	if shippedAt != nil {
		t := shippedAt.UTC()
		shipCopy = &t
	}
	return &Order{
		id: id, customerID: customerID, status: status,
		address: address, lines: cloned, placedAt: placedAt.UTC(), shippedAt: shipCopy,
	}, nil
}
```

## DOM-11 Cross-field invariants live in the aggregate

Every invariant relating multiple fields or child lines (non-empty lines, `<= MaxOrderLines`, unique SKUs, single currency, representable `int64` total) lives inside the aggregate's factory and transitions, never only in an HTTP handler or use case. A use case may pre-check batch size and SKU uniqueness before catalog I/O (APP-12), while the aggregate still enforces the invariant unconditionally.

**Bad**: checks line count in the HTTP handler so a worker or second caller can build an empty order.

```go
// In an HTTP handler:
if len(req.Lines) == 0 || len(req.Lines) > domain.MaxOrderLines {
	WriteProblem(w, r, logger, errBadRequest)
	return
}
// domain.PlaceOrder never re-checks len(lines), duplicate SKUs or total overflow.
```

**Good**: `validateLines` runs inside `PlaceOrder`, `OrderFromPersistence`, and `ChangeQuantity`.

```go
func validateLines(lines []OrderLine) ([]OrderLine, error) {
	if len(lines) == 0 {
		return nil, ErrOrderEmpty
	}
	if len(lines) > MaxOrderLines {
		return nil, ErrOrderTooManyLines
	}
	seen := make(map[SKU]struct{}, len(lines))
	total, err := NewMoney(0, lines[0].unitPrice.Currency())
	if err != nil {
		return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "currency", Reason: "invalid_value"})
	}
	for _, line := range lines {
		if _, dup := seen[line.sku]; dup {
			return nil, ErrOrderDuplicateLine
		}
		seen[line.sku] = struct{}{}
		sub, err := line.Subtotal()
		if err != nil {
			return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "amount", Reason: "overflow"})
		}
		total, err = total.Add(sub)
		if err != nil {
			return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "amount", Reason: "invalid_total"})
		}
	}
	_ = total
	return slices.Clone(lines), nil
}
```

## DOM-12 Clock and new IDs are parameters

Domain functions and methods never call `time.Now()`, `rand.*` or `New<Agg>ID()` (`tools/checkrules` rejects `time.Now()` inside `internal/<bc>/domain/` outside ID constructors). The use case obtains `time.Now().UTC()` and `domain.NewOrderID()` and passes them in (APP-10); domain constructors normalize timestamps with `.UTC()` and reject zero `time.Time{}`.

**Bad**: calling `NewOrderID()` and `time.Now()` inside `PlaceOrder` breaks deterministic domain tests.

```go
func PlaceOrder(customerID sharedkernel.UserID, address DeliveryAddress, lines []OrderLine) (*Order, error) {
	id := NewOrderID()
	now := time.Now().UTC() // fails tools/checkrules (DOM-12)
	// ...
	return &Order{id: id, placedAt: now}, nil
}
```

**Good**: `id` and `now` are explicit parameters (`internal/orders/domain/order.go`).

```go
func PlaceOrder(
	id OrderID,
	customerID sharedkernel.UserID,
	address DeliveryAddress,
	lines []OrderLine,
	now time.Time,
) (*Order, error) {
	if id.IsZero() || now.IsZero() {
		return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "order", Reason: "required"})
	}
	// ...
	return &Order{id: id, customerID: customerID, address: address, placedAt: now.UTC()}, nil
}
```

## DOM-22 Children change only through the aggregate root

Expose child collections via defensive copies (`slices.Clone(o.lines)`) or read-only lookups, never by returning the backing slice directly. Every child mutation enters through a root method keyed by the child's natural identity (`SKU` for `OrderLine`) that enforces editability and restores all collection invariants before mutating `o.lines`.

**Bad**: returning `o.lines` directly or accepting a mutated child from outside the root.

```go
func (o *Order) Lines() []OrderLine { return o.lines } // caller can overwrite o.lines[0]

func (o *Order) ReplaceLines(lines []OrderLine) { o.lines = lines } // skips validation
```

**Good**: root owns `RemoveLine` and `ChangeQuantity`, cloning before mutating (`internal/orders/domain/order.go`).

```go
func (o *Order) RemoveLine(sku SKU) error {
	if o.status != StatusPlaced {
		return ErrOrderNotEditable
	}
	idx := slices.IndexFunc(o.lines, func(l OrderLine) bool { return l.sku == sku })
	if idx < 0 {
		return ErrOrderLineNotFound
	}
	if len(o.lines) == 1 {
		return ErrOrderEmpty
	}
	o.lines = slices.Delete(slices.Clone(o.lines), idx, idx+1)
	return nil
}
```

## DOM-23 Invalid operations return errors never silent no-ops

Never silently ignore an unknown child, coerce bad input to a fallback, or return `nil` on a repeated transition. Calling `ChangeQuantity` for a missing SKU returns `ErrOrderLineNotFound`. Calling `Confirm` on an already confirmed order returns `ErrOrderInvalidTransition`. Idempotency for message-driven retries (`ShipOrder` returning `ShipOutcomeAlreadyShipped`) lives in the use case (APP-20, in the `go-application` skill); the domain method `o.Ship(now)` still rejects repeating a shipment.

**Bad**: silently swallows unknown SKUs and repeat confirmations.

```go
func (o *Order) ChangeQuantity(sku SKU, qty Quantity) error {
	for i := range o.lines {
		if o.lines[i].sku == sku {
			o.lines[i].quantity = qty
			return nil
		}
	}
	return nil // unknown SKU silently ignored
}

func (o *Order) Confirm(now time.Time) error {
	if o.status == StatusConfirmed {
		return nil // caller thinks confirmation just happened
	}
	return o.advanceTo(StatusConfirmed)
}
```

**Good**: returns `ErrOrderLineNotFound` and `ErrOrderInvalidTransition`, leaving idempotency to `ShipOrder.Execute`.

```go
// In domain.Order.Confirm:
if err := o.advanceTo(StatusConfirmed); err != nil {
	return err // rejects StatusConfirmed -> StatusConfirmed with ErrOrderInvalidTransition
}

// In application.ShipOrder.Execute (message-driven idempotency, APP-20):
if loaded.Order.Status() == domain.StatusShipped {
	return ShipOutcomeAlreadyShipped, nil
}
```

## Pitfalls

- Returning `o.shippedAt` directly lets callers mutate `*o.shippedAt`; return a copy of the `time.Time` pointer (`t := *o.shippedAt; return &t`) (DOM-09, BP-17).
- Building a shared `BaseEntity` struct with timestamps and `DeletedAt` forces columns onto aggregates that do not need them; declare fields explicitly per aggregate (DOM-09).
- Storing caller-supplied `lines` without `slices.Clone(lines)` allows callers to mutate the slice after `PlaceOrder` returns (DOM-22, BP-17).
- Returning `ErrOrderValidation` instead of `ErrOrderCorrupt` from `OrderFromPersistence` turns a database corruption bug into an HTTP 422 client error (DOM-10, DOM-15).
