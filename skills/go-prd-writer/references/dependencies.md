# Feature dependencies

## REQ-04 Build waves

The table lists prerequisites by ID. Every dependency is required. For interchangeable providers select the agreed primary provider and record alternatives in the feature detail. Include setup dependencies such as identity even when there is no consumed product datum.

For the offline Go helper, keep the template headers, leading pipes and plain feature IDs. Write dependencies as comma-separated IDs or `None`. Use priorities 1 through 3. The helper derives order from the edges, ignoring the draft Order column. For a different document format, check the same properties below directly.

1. Ensure every feature has one row. Reject missing IDs and self-dependencies. Every Consumes edge needs a matching Provides entry, integration criterion and dependency.
2. Emit the lowest-numbered feature whose dependencies have all been emitted, then recompute the ready set. If work remains and none is ready, follow the blocked edges to show the cycle. Reconcile it before changing the table.
3. Give roots wave 1. Assign every other feature one more than the greatest wave of its prerequisites. Within a wave sort by priority of the essential scope, then by ID. A high priority cannot move a consumer ahead of its provider.
4. Draw one provider-to-consumer arrow per dependency and include isolated nodes. Compare the full edge set. Serialize greenfield foundations that touch the same Go module or startup wiring in table order, even within one wave.

**Bad**

A staff confirmation and order placement are both high priority, so both ship before account identity. A diagram shows identity as an upstream provider, but the table omits that edge.

**Good**

| Feature | Depends on | Wave | Checked interaction |
|---|---|---|---|
| FR-0001 Account identity | None | 1 | Signed-in customer and staff identities are distinguishable. |
| FR-0002 Place order | FR-0001 | 2 | IC-0002.01 associates the order with the verified customer. |
| FR-0003 Confirm order | FR-0001, FR-0002 | 3 | IC-0003.01 rejects a customer acting as staff. IC-0003.02 confirms a placed order once. |

When an edge changes, recalculate all downstream waves and identify affected feature plans. A new edge need not change the wave number to change the required provider contract.
