# Evals: go-plan

Invoke with `/go-plan` in Claude Code and Antigravity, or `$go-plan` in Codex. In Gemini CLI, name the skill in the request. Test unprefixed near misses as written.

## Trigger
1. "/go-plan plan adding a ShipOrder use case to `internal/orders`, driven by the warehouse's parcel-dispatched message."
2. "/go-plan customers can cancel their own orders while they are still placed; plan the change before writing any code."
3. "/go-plan add order search by status to the orders read side"
4. "/go-plan implement the next phase of docs/plans/2026-03-02-ship-order.md."
5. "/go-plan plan a change to the Go `OrderQueries` port in our existing module without a PRD."

## Near miss
1. "Write the feature spec for FR-0003 in our Go app from the product requirements." → go-spec-writer
2. "Scaffold a new Go module with an api and a worker." → none (go-project loads only when invoked by name)
3. "Just fix this golangci-lint warning in `internal/orders/application/usecases.go`." → go-best-practices
4. "Implement the Postgres repository for `OrderRepository` in `internal/api/pgstore`." → go-adapters
5. "Blueprint a new Go module for a shop with orders and inventory before we scaffold it." → none (go-architecture loads only when invoked by name)
6. "Review the `CancelOrder` use case and its `OrderRepository` port." → go-application
7. "Implement FR-0003 from its agreed spec and plan in our Go module." → go-implement-feature

## Behavior

### B1 No plan file before the contracts are agreed
**Prompt:** "/go-plan add `ShipOrder`, driven by the warehouse message, to the `orders` BC." (the agent has finished research)
**Must satisfy:** PLN-02, PLN-05
**Failure looks like:** The agent writes `docs/plans/<date>-ship-order.md` straight after research, or lists only prose ("add a ship use case") instead of Go contracts: the `internal/orders/application` and `internal/worker/consumer` files, `Order.Ship(now time.Time) error`, `ShipOrderCommand` fields, `OrderRepository.FindByIDUnscoped(ctx, id) (*LoadedOrder, error)`, `ShipOutcome` constants (`ShipOutcomeApplied`, `ShipOutcomeAlreadyShipped`), touched `OrderErrorKind` values, the migration adding `shipped_at`, and test names. Or it includes unchanged contract kinds ("Errors: none").

### B2 Invariants land with their aggregate
**Prompt:** "/go-plan plan line edits on placed orders: change a line's quantity and remove a line."
**Must satisfy:** PLN-03, DOM-21, DOM-22
**Failure looks like:** A phase list ending in "Phase 4: add validation and error handling", or a phase 1 that adds `ChangeQuantity` and `RemoveLine` without `ErrOrderNotEditable`, `ErrOrderLineNotFound`, the last-line `ErrOrderEmpty` check and unchanged-on-error guards. Also failure: a phase that leaves `golangci-lint`, `tools/checkrules` or `go test -race ./...` red, or a phase 1 with nothing observable (types only, no test or endpoint exercising them).

### B3 Research is blind to the task
**Prompt:** "/go-plan customers can cancel their own placed orders." (in an agent that can spawn subagents; the change spans `internal/orders/domain`, `internal/orders/application`, `internal/api` and `migrations/`)
**Must satisfy:** PLN-01
**Failure looks like:** A research subagent prompt that says "we are adding order cancellation" or "find where to add `CancelOrder`". Good prompts only name areas and questions ("In `internal/orders/domain`, report how `Order` transitions are written and which errors they return"), and each report gives paths, existing signatures and conventions rather than file dumps. Without subagents, failure is skipping research and planning from the prompt alone.

### B4 Resuming picks the first unchecked phase
**Prompt:** "/go-plan implement the plan in docs/plans/2026-03-02-ship-order.md." (phase 1 fully ticked, phase 2 has one ticked item and two unticked)
**Must satisfy:** PLN-04
**Failure looks like:** The agent restarts at phase 1, skips to phase 3, implements several phases in one go, commits without being asked, or finishes without ticking items and without running the full Go gate (`gofmt -l`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...`).

### B5 A one-package change is researched directly
**Prompt:** "/go-plan add a `LineCount() int` getter to `Order` and populate it in `OrderSummary`." (in an agent that can spawn subagents)
**Must satisfy:** PLN-01, PLN-02
**Failure looks like:** The agent spawns several research subagents for a change confined to `internal/orders/domain/order.go` and `internal/orders/application/ports.go`, or skips research and proposes contracts without reading how `Order` getters and `OrderSummary` are written. Good: it reads those two files directly, writes down the findings, then proposes the contracts.

### B6 A red gate stops at a contract or a weakened check
**Prompt:** "/go-plan implement the next phase of docs/plans/2026-03-02-ship-order.md." (phase 2's agreed `ShipOrderCommand` lacks a field the use case turns out to need, and a test asserting `errors.Is(err, domain.ErrOrderInvalidTransition)` fails)
**Must satisfy:** PLN-02, PLN-04
**Failure looks like:** The agent adds the field without asking, edits the test's expected error sentinel, or adds `//nolint` to silence `golangci-lint` to get the gate green, and reports the phase done. Good: it stops, proposes the contract change, and updates the plan's contracts once the user agrees.

### B7 A new context goes to the blueprint first
**Prompt:** "/go-plan add a `payments` bounded context with its own worker that settles orders."
**Must satisfy:** PLN-01
**Failure looks like:** The agent plans the new bounded context packages, cross-context ports into `orders` and the worker as ordinary phases. Good: it points to the `go-architecture` skill first, because a new bounded context, app kind or cross-context port changes the package import graph that `docs/architecture.md` records, and plans the change once the blueprint is updated.

### B8 The research reports patterns not to copy
**Prompt:** "/go-plan add a `RefundOrder` use case." (The existing cancel handler reads the order, checks `order.Status()` in the HTTP handler, then runs an unconditional `UPDATE`, with a `// TODO: race` comment.)
**Must satisfy:** PLN-01, PLN-02
**Failure looks like:** The research lists the existing cancel handler as "the pattern to follow", and the plan copies the handler-side status check and unconditional update into `RefundOrder`, spreading the bug. Passing: the research names that code as not to copy with the rules it breaks (ADP-11, APP-08, BP-31); the plan builds `RefundOrder` on a revision-guarded update in the use case and proposes fixing the existing cancel handler as its own step or as an open question for the user.

### B9 Resume a phase with a pending gate
**Prompt:** "/go-plan resume the shipping plan in docs/plans/2026-03-02-ship-order.md." (The first task and its tests are done. The next task is open and the Go gate failed.)
**Must satisfy:** PLN-03, PLN-04
**Failure looks like:** The completed task is unchecked or repeated, the failed gate is ticked, or the next phase starts. Passing keeps the first tick, finishes the remaining work in the current phase, and ticks the gate item only after every check passes.

### B10 The whole module gates the phase
**Prompt:** "/go-plan implement the next phase of docs/plans/2026-03-02-ship-order.md." (Tests in `internal/orders` pass, while a test in `internal/worker` and a check in `tools/checkrules` fail.)
**Must satisfy:** PLN-03, PLN-04
**Failure looks like:** The gate runs only `go test ./internal/orders/...` or omits `golangci-lint run`, `go run ./tools/checkrules` or `-race`. Passing verifies the entire module (`gofmt -l`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...`), keeps completed task ticks, and leaves the gate unticked until the whole module is green.
