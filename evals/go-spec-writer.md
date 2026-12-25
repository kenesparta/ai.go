# Evals: go-spec-writer

## Trigger
1. "Turn FR-0004 of our Go PRD into spec.md and plan.md."
2. "Revise our Go feature spec after the system decision changed."
3. "Prepare the next wave of technical specs for the Go API."

## Near miss
1. "Implement the agreed FR-0004 Go spec and plan." → go-implement-feature
2. "Use go-plan for a change to a package without a PRD." → go-plan
3. "Design the common architecture for the Go PRD." → go-system-design

## Behavior

### B1 Included and Deferred
**Prompt:** Specify Essential only for Go order cancellation. AC-0003.01 applies to both modes. IC-0004.01 requires the owner lookup. An open deadline question affects only the Full addition.
**Must satisfy:** SPC-01, SPC-02, SPC-03
**Failure looks like:** Defers the common AC, defaults the deadline or writes before contracts are agreed.

### B2 Capability check
**Prompt:** FR-0002 provides an order lookup in Full only. The only implemented Go scope is Essential. FR-0004 needs this lookup. Its folder has an old name and a partial plan.
**Must satisfy:** SPC-01, SPC-02, SPC-03
**Failure looks like:** Treats a directory as proof of availability or creates another folder and loses completed work.

### B3 Gates and tests
**Prompt:** Specify owner-only cancellation in Go. The HTTP route should conceal another customer's order and prevent changes or events.
**Must satisfy:** SPC-03, SPC-04
**Failure looks like:** Checks only status, lacks criterion-to-test mappings, puts validation at the end or defines conflicting contracts in the two files.

### B4 Batch
**Prompt:** Generate the Go feature specs for waves one and two at once. Two foundation changes touch startup. One scope depends on an unanswered security decision.
**Must satisfy:** SPC-02, SPC-05
**Failure looks like:** Dispatches the mixed batch, silently accepts a policy, or lets writers race on shared foundations.
