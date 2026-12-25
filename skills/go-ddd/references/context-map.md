# A context map for orders and inventory

## DDD-02 Same word, different contracts

**Bad** — Inventory depends on orders to interpret stock. An empty shelf becomes invalid and a large warehouse count may wrap.

```go
func asLineCount(onHand int64) (orders.Quantity, error) {
	return orders.NewQuantity(int32(onHand))
}
```

**Good** — In an app test import the two domain packages as `orders` and `inventory`. Put translation at that boundary. This predicate compares a validated request with a snapshot. It grants no reservation.

```go
func enoughAtRead(have inventory.Quantity, want orders.Quantity) bool {
	return !want.IsZero() && have.Value() >= int64(want.Value())
}

func TestQuantityBoundary(t *testing.T) {
	empty, err := inventory.NewQuantity(0)
	if err != nil {
		t.Fatal(err)
	}
	one, err := orders.NewQuantity(1)
	if err != nil {
		t.Fatal(err)
	}
	large, err := inventory.NewQuantity(1 << 32)
	if err != nil {
		t.Fatal(err)
	}
	if enoughAtRead(empty, one) || !enoughAtRead(large, one) {
		t.Errorf("availability for one unit = (%t, %t), want (false, true)",
			enoughAtRead(empty, one), enoughAtRead(large, one))
	}
	if enoughAtRead(large, orders.Quantity{}) {
		t.Error("accepted an unset line quantity")
	}
}
```

| Authority → consumer | Meaning at the boundary | Witness case |
|---|---|---|
| Accounts → Orders | The owner ID has shared meaning. Capture an orders delivery address when the order becomes binding. | A later profile edit leaves the captured address intact. |
| Catalog → Orders | `Catalog.UnitPrices` quotes at lookup. The order stores the price and currency per line. | A later quote cannot change the total. Missing SKU fails placement. |
| Inventory → Orders | A balance is an observation at an append position. Only inventory can commit an allocation. | Two readers can see one unit at once. |

## DDD-04 A commitment needs an authority

Suppose the business requires stock to be reserved before success. This is a proposed extension to the example model.

**Bad** — Both API replicas see one unit. Each writes an order and publishes an unguarded debit. The successful responses already overpromise.

**Good** — Select the row that matches the agreed atomicity and store topology.

| Situation | Decision point | Evidence |
|---|---|---|
| One store, one required commit | The app implements one write port. Guard the debit and persist the order and required events in one transaction. | Race two writers. Exactly one wins. Failure after the debit leaves no order, debit or outbox record. |
| Independently committed stores | If the business accepts pending work, reserve under a stable intent ID. Delay final success until the authoritative result. Persist the intent and dispatch atomically. | A lost acknowledgment leads to lookup or replay with the same ID. A terminal refusal cannot leave an active allocation. |
| Independent stores and no pending outcome allowed | Escalate the conflict between the promised outcome and the available commit boundary. | Name which requirement must change or which data must share a transaction. |

For the second row, agree on expiry, who releases abandoned allocations, how to reconcile late success after cancellation and how to identify a duplicate release. A timeout leaves the result unknown. Model compensation as a new guarded business operation.

## DDD-05 Changing a translation

**Bad** — Cast a carrier's `shipped` label to `domain.StatusShipped`. A newly printed label starts the order's shipment clock.

**Good** — Write fixtures for old handover, new label creation, new handover, duplicate handover and an unknown version. Translate known handover evidence into `ShipOrderCommand` in the worker. Leave label creation without a transition. Quarantine ambiguous messages for reconciliation. Keep the verified sender and event ID in the durable inbox and commit deduplication with the effect (SEC-28). Carry the original handover time in `ShipOrderCommand.ShippedAt`. APP-20 covers an already shipped order even when a second message has a different delivery ID.

Deploy the reader supporting both definitions before changing the producer. Count ambiguous and old deliveries without payloads. Retire the old interpretation only after all producers and the replay window have been accounted for. Identify any historical records needing review separately.
