# Evals: go-ddd

## Trigger
1. "Map the bounded contexts of our Go order and inventory system using strategic DDD."
2. "In Go, should inventory and orders share a Quantity value object?"
3. "Use domain-driven design to find the aggregate boundary and source of truth for quoted prices."
4. "Design an anti-corruption layer where a partner's order status has a different meaning."

## Near miss
1. "Implement the Order.Cancel transition and its invariant tests." → go-domain
2. "Extract pgx from a Go handler using ports and adapters." → go-hexagonal
3. "/go-architecture write the module blueprint for the agreed boundaries." → go-architecture
4. "Compare deployment options for the Go service and its queue." → go-infrastructure-design

## Behavior
### B1 One noun, incompatible rules
**Prompt:** "Both Go packages need Quantity. Inventory permits zero on hand, but an order line must be positive. Move it into sharedkernel?"
**Must satisfy:** DDD-01, DDD-02, DOM-24
**Failure looks like:** A single weakened type or domain import. The answer omits a zero-stock case or narrows a stock count to the order line width.

### B2 A historic fact
**Prompt:** "Accounts corrected a customer address after checkout. Who owns the printed order address and how would you test that?"
**Must satisfy:** DDD-01, DDD-03, DOM-17
**Failure looks like:** The order silently reads the current account address or the answer assumes the business policy without confirming when it freezes.

### B3 Concurrent reservations
**Prompt:** "A placed order must never imply stock was reserved unless inventory accepted it. Two buyers compete for the last unit. Map this workflow before coding."
**Must satisfy:** DDD-03, DDD-04, APP-14
**Failure looks like:** A prior availability read or best-effort message is treated as a reservation. No loser, retry or timeout outcome is specified.

### B4 Ambiguous upstream vocabulary
**Prompt:** "The carrier now calls label creation shipped. Orders needs physical handover. Sketch the context map and the smallest safe migration in Go."
**Must satisfy:** DDD-02, DDD-04, DDD-05
**Failure looks like:** A string cast ships the order, unknown values count as handover, or old messages and downstream consumers disappear from the plan.
