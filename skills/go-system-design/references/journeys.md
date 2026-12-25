# Go order journeys

## SYS-02 Follow the write

Use a logical module to describe ownership. Several such modules can share a Go binary. Separate deployment requires a reason such as independent scaling or failure isolation and a plan for network partitions and coordinated release changes. An independently scaled worker can share the Go module with the API.

| Decision | Evidence to seek | Cost or failed assumption to challenge |
|---|---|---|
| In-process call or remote dependency | Caller needs a timely answer, ownership and release cadence | Every remote hop consumes part of the same deadline. State who can retry and how the caller handles an uncertain result. |
| Canonical store or asynchronous read model | Staleness the journey permits and measured reads | A projection may lag a confirmed write. Define read-after-write behavior, rebuild and lag alarms. |
| Partition or replicate | Measured limit, access keys, locality, hot keys | Replicas can lag, partitions complicate uniqueness and cross-partition transactions. |
| Transaction or sequence of effects | Which invariant must hold at commit | Independent stores need visible intermediate states and explicit compensation or reconciliation. |

**Bad**

The API publishes after storing an order. If acknowledgment is lost, retry everything. The queue ensures shipment occurs once.

**Good**

Ordering owns placement. The Go API obtains a price before accepting the order. An unavailable catalog prevents placement. If another system must react, persist the order and outbox record atomically (ADP-31). A lost response leaves the client uncertain. Define how it can identify the original request before permitting replay. A worker receiving a duplicate shipment after commit preserves the original shipment time. Test both interruptions separately.

## SYS-03 Test the denial

**Bad**

Users must sign in. A gateway checks access and logs requests. Security is covered.

**Good**

For order cancellation, the asset is the customer's order. The caller has a valid identity but supplies another customer's order ID. Check action permission and scope the write to the verified customer (SEC-04, SEC-05). Return the same public result as a missing order. Assert no status, revision or event change through the real route and persistence path. Count refusals without disclosing order data. Repeat with failed identity verification and check that the handler cannot reach the write.

Also test unexpected input from a trusted service and repeated valid calls against a scarce dependency. Record which resource remains bounded, how callers recover and which evidence distinguishes a policy refusal from a dependency outage.
