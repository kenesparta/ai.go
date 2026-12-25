# Behavioral choices in Go

| Pattern | Go shape and deciding question |
|---|---|
| Strategy | Does one calculation vary independently? Accept a typed function or a cohesive policy interface. |
| Template Method | Does one invariant sequence have a variable step? Let a regular function own the sequence and call a typed hook for that step. Keep validation and commit outside hooks. |
| Chain of Responsibility | Can a request terminate early at several checks? Compose `http.Handler` middleware and test the order and single response. |
| Command | Must a validated intent move between drivers? Use a typed command and a concrete use case (APP-01, APP-18). Recheck authority when executing deferred work. |
| State | Does behavior depend on a finite lifecycle? Model the closed set, legal verbs and transition table (DOM-20). |
| Observer | Can an observation disappear if the process stops? Local callbacks suit optional instrumentation. A durable reaction needs a recorded fact. |
| Mediator | Are several participants coordinating one decision? Put that orchestration in the owning use case. Keep dependencies visible. |
| Iterator | Can a caller consume items lazily? Prefer range or `iter.Seq2` for streaming, expose errors and stop when yield returns false. Release resources on early exit. |
| Memento | Does an operation need a recoverable snapshot? Save immutable values with the revision. Restore through validated rehydration and guard concurrent writes. |
| Visitor | Many operations over a stable sealed set? Use exhaustive type switches over concrete event types, with explicit unknown handling and a test per variant. |
| Interpreter | Is there a real small language? Use a bounded parser with typed operators and limits on nesting and work. Use a typed filter for fixed queries. |

## PAT-03 Strategy as a function

**Bad** — A boolean selects the same pair of policies throughout several loops. A new policy requires editing every loop.

```go
func net(o *domain.Order, promo bool, discounts []domain.LineDiscount) (domain.Money, error) {
	if promo {
		return domain.DiscountedTotal(o, discounts)
	}
	return o.Total(), nil
}
```

**Good** — Select once when constructing a quote for valid orders. One strategy returns the ordinary total. The other captures an owned discount schedule. Both preserve the unit and the domain error contract.

```go
func regular(o *domain.Order) (domain.Money, error) {
	return o.Total(), nil
}

func promotion(discounts []domain.LineDiscount) func(*domain.Order) (domain.Money, error) {
	schedule := slices.Clone(discounts)
	return func(o *domain.Order) (domain.Money, error) {
		return domain.DiscountedTotal(o, schedule)
	}
}

func quote(o *domain.Order, price func(*domain.Order) (domain.Money, error)) (domain.Money, error) {
	if o == nil || price == nil {
		return domain.Money{}, domain.NewOrderValidationError(
			sharedkernel.ValidationError{Field: "quote", Reason: "required"})
	}
	return price(o)
}
```

Pass `regular` or `promotion(discounts)` at the caller. Test an odd cent total, changed source slice, duplicate discount SKU and missing SKU. If the only difference is the percentage, keep that as data in `LineDiscount` and call `DiscountedTotal` directly.

## PAT-06 State and delivery

**Bad** — Let customer-provided state select a handler from a mutable registry. Fire a goroutine inside `Ship` to publish a notification. A rollback now leaves an external claim of shipment.

**Good** — The use case passes an intent to the aggregate. The root either rejects it without mutation or records a typed event. When external delivery is required the write adapter persists changes and outbox together (ADP-31). Relay after commit. Exercise duplicate delivery and a crash after publish but before acknowledgment. A retry of an already applied shipment must preserve the original instant and emit nothing (APP-20). A repeated delivery of the existing event is a separate problem. Commit the stable message ID and consumer identity with the local effect. For external effects, forward a stable idempotency key when supported and reconcile unknown outcomes before resending. Without receiver cooperation a crash can still lead to duplicate delivery.
