# Domain events (only when needed)

Add domain events only when a real consumer exists (an outbox feeding a worker/broker, another bounded context reacting asynchronously, or an audit trail). Without a consumer, transitions record nothing and repository write methods accept only the aggregate.

Contents:

- [DOM-19 Sealed domain events drained once with TakeEvents](#dom-19-sealed-domain-events-drained-once-with-takeevents)
- [Pitfalls](#pitfalls)

## DOM-19 Sealed domain events drained once with TakeEvents

- Define one sealed interface per aggregate (`type OrderEvent interface { orderEvent() }`) with one exported struct per domain fact carrying that step's data (`OrderPlaced`, `OrderConfirmed`, `OrderShipped`, `OrderCancelled`).
- Creation verbs and transitions append events only after all checks pass. `OrderFromPersistence` never records events, and entities never store publishers, channels or callback functions.
- The use case drains recorded events with `TakeEvents() []OrderEvent`, which resets `o.events = nil` so each event leaves the aggregate exactly once, and passes them to `orders.Insert(ctx, order, events)` or `orders.Update(ctx, order, expectedRevision, events)`. The adapter persists the aggregate row and outbox rows in one `pgx.Tx` (ADP-31, in the `go-adapters` skill).
- Events carry no `json:` or `db:` struct tags (`tools/checkrules`). Adapters project domain events into versioned outbox payload DTOs.
- When an outbox exists, the use case never publishes directly to a broker.

**Bad**: JSON tags on domain events, callback publisher on the entity, and events fired during rehydration.

```go
type OrderPlaced struct {
	OrderID string `json:"order_id"` // wire tags forbidden in domain (DOM-01, DOM-19)
}

type Order struct {
	id      OrderID
	publish func(OrderEvent) // entity must never hold observers or publishers
}

func OrderFromPersistence(id OrderID, publish func(OrderEvent)) *Order {
	o := &Order{id: id, publish: publish}
	publish(OrderPlaced{OrderID: id.String()}) // fires fake event on every database load
	return o
}
```

**Good**: sealed interface without tags and single-drain `TakeEvents()` (`internal/orders/domain/events.go` and `order.go`).

```go
type OrderEvent interface {
	orderEvent()
}

type OrderPlaced struct {
	OrderID    OrderID
	CustomerID sharedkernel.UserID
	OccurredAt time.Time
}

func (OrderPlaced) orderEvent() {}

type OrderShipped struct {
	OrderID    OrderID
	OccurredAt time.Time
}

func (OrderShipped) orderEvent() {}

// TakeEvents drains and clears recorded domain events so each leaves once.
func (o *Order) TakeEvents() []OrderEvent {
	if len(o.events) == 0 {
		return nil
	}
	drained := o.events
	o.events = nil
	return drained
}

// In application.ConfirmOrder.Execute:
if err := loaded.Order.Confirm(uc.now()); err != nil {
	return err
}
return uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents())
```

## Pitfalls

- Returning `slices.Clone(o.events)` without setting `o.events = nil` in `TakeEvents()` publishes every event twice on subsequent updates (DOM-19).
- Recording events in transitions when no use case drains or persists them leaves dead event code implying a consumer that does not exist (DOM-19).
- Publishing directly to a message broker inside a use case before or after `Update` risks ghost events on rollback or dropped events on crash (DOM-19, ADP-31).
- Calling `TakeEvents()` and discarding the slice inside a production use case silently drops outbox facts; discard events only in test fixtures (`_ = o.TakeEvents()`) (DOM-19).
