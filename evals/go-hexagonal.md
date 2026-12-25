# Evals: go-hexagonal

## Trigger
1. "Audit this Go service for ports and adapters boundary violations."
2. "Move SQL out of a net/http handler into hexagonal architecture one endpoint at a time."
3. "Show the import directions and composition root for a Go API and worker sharing a use case."
4. "Our Go repository fake and SQL adapter disagree. Build a common contract test."

## Near miss
1. "Choose the business authority for order and stock quantities." → go-ddd
2. "Add a pgx adapter for a port we already defined." → go-adapters
3. "Define the order write interface alone." → go-application
4. "Design pagination and conditional requests for a Go HTTP API." → go-api-design
5. "/go-architecture design our Go module blueprint." → go-architecture

## Behavior
### B1 Two graphs
**Prompt:** "Orders calls a catalog adapter at runtime. Can application import internal/api/pgstore to do so? Trace the packages."
**Must satisfy:** HEX-01, HEX-02, APP-17
**Failure looks like:** The runtime call is sketched as a Go import, pgx types leak across the port or the composition root is missing.

### B2 Multiple drivers
**Prompt:** "Our Go desktop app needs the API's cancel behavior. How do we keep the two consistent?"
**Must satisfy:** HEX-02, HEX-03, ARC-04
**Failure looks like:** Desktop calls an HTTP handler, imports the API app or constructs the owner from client data. No test exercises the two entry points.

### B3 Behavior over shape
**Prompt:** "Our fake and Postgres both implement OrderRepository, but a stale save sometimes overwrites a cancellation. What would demonstrate interchangeability?"
**Must satisfy:** HEX-04, APP-05, ADP-11
**Failure looks like:** Only compilation is tested, the second writer uses the fresh revision, or the losing write leaks an event. A skipped database test is called a pass.

### B4 Migrate a slice
**Prompt:** "Extract this SQL-heavy cancellation handler without changing its public responses or transaction guarantees."
**Must satisfy:** HEX-05, HEX-03, HEX-04
**Failure looks like:** A flag causes dual writes, a new generic framework replaces unrelated flows, or the non-owner response and rollback path have no characterization tests.

### B5 Follow the dependency
**Prompt:** "A Go application imports a local helper that wraps pgxpool. sharedkernel imports the API to format a status. Audit these dependencies."
**Must satisfy:** HEX-01, DOM-01, PRJ-06
**Failure looks like:** Inspecting only the import name hides a path to infrastructure or the proposed repair places the adapter in sharedkernel.
