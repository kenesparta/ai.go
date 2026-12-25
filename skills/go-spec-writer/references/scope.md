# Scope selection and batches

## SPC-02 Scope and providers

Collect all ACs from the stories linked to the feature in PRD §6.1 and all ICs from its own §6.2 block. Flag a Consumes block without matching ICs. Compare the exact criterion text, units and failure conditions with the proposed scope. For an agreed Essential slice, defer only criteria exclusive to omitted additions. Keep shared criteria Included. Resolve mixed criteria with the owner. The two sets must be disjoint and cover the original set exactly.

Inspect each dependency in §8 even when absent from Consumes. Find concrete evidence of each capability in code and tests, including shared startup and identity. A provider's Essential delivery may omit a Full-only contract. Defer a dependency only when all uses are Deferred. If a needed provider is missing, a single-feature specification can still document the agreed future contract when requested. Record the missing prerequisite as an implementation blocker.

**Bad**

The accounts directory exists, so the staff confirmation feature can assume staff authorization. Schedule all negative tests for the final phase.

**Good**

For owner-only cancellation, follow the real route through `CancelOrderCommand` and `OrderRepository.FindByID`. Verify that the authenticated customer's ID reaches the scoped lookup. For a non-owner, map the AC to the `domain.ErrOrderNotFound` assertion in `TestPlaceConfirmShipIdempotentAndOwnerScoping`. Require separate router and Postgres assertions for the indistinguishable HTTP refusal and unchanged data and outbox. Keep those checks with their corresponding adapters. A test of the application fake alone cannot cover them.

## SPC-05 One wave

**Bad**

Start two writers on shared setup, assume an unanswered cancellation deadline and include next wave's consumer because it already has a folder.

**Good**

1. Resolve one PRD §8 wave, expand requested names, deduplicate and reject unknown or mixed waves. Identify the earliest eligible wave when the selection spans several.
2. Check story coverage, decisions, provider evidence and conflicting files once. Mark pending shared foundations for serial planning in dependency order. Hold features with missing capabilities, ambiguous scope or unanswered Included policy. Keep independent features eligible.
3. Present the destinations, existing files, criterion split, technical defaults and blocked items in one batch proposal. Use agreed defaults only for omitted implementation details. Preserve existing pairs unless their revision is authorized.
4. After agreement, prepare independent pairs separately, in parallel when available. Give each writer the same constraints, precise IDs, scope and exclusive destination. Validate each pair and report generated, deferred, skipped or failed by ID with reasons and any applied defaults.
