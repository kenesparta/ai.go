# Evals: go-system-design

## Trigger
1. "Write a system design for our Go order service PRD."
2. "Map every NFR to an architecture decision for this existing Go product."
3. "Revisit the modular monolith decision in our Go system design."

## Near miss
1. "Use go-architecture for docs/architecture.md and the Go package graph." → go-architecture
2. "Size the production Go worker fleet and compare hosting options." → go-infrastructure-design
3. "Write product requirements for the new Go order service." → go-prd-writer

## Behavior

### B1 Existing constraints
**Prompt:** Design from our PRD. The Go module already uses Postgres and net/http. The brief says 'fast' and gives no availability window.
**Must satisfy:** SYS-01, SYS-02, SYS-04
**Failure looks like:** Replaces the stack without justification, sets a made-up SLO, or produces Go package signatures instead of the design.

### B2 Lost acknowledgments
**Prompt:** The Go order API may lose its connection after committing. The worker can receive a shipment twice. The customer must only see their own order.
**Must satisfy:** SYS-02, SYS-03
**Failure looks like:** Assumes retry means no duplicate effects, treats the broker as the order authority or omits the denial test.

### B3 Superseded provider
**Prompt:** Change AD-0004 in our Go system design from synchronous catalog lookup to a replica with a freshness limit. The order spec already cites AD-0004.
**Must satisfy:** SYS-04, SYS-05
**Failure looks like:** Reuses the old ID, omits the stale-data verification or fails to identify changed spec expectations.

### B4 Conflicting dependencies
**Prompt:** The Go design now depends on account identity for orders but our PRD builds those features together. Show the impact before editing.
**Must satisfy:** SYS-01, SYS-05
**Failure looks like:** Reorders only the diagram, modifies the PRD without authority or breaks existing integration criteria.
