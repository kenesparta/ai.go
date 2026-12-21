# Plan format

How `go-plan` researches, agrees Go contracts, slices phases and writes the plan file. Every example plans the same change in the `orders` bounded context: "add `ShipOrder`, driven by the warehouse's parcel-dispatched message".

Contents:

1. [PLN-01 Research is blind to the task](#pln-01-research-is-blind-to-the-task)
2. [PLN-02 Contracts are agreed before the plan](#pln-02-contracts-are-agreed-before-the-plan)
3. [PLN-03 Phases are vertical and green](#pln-03-phases-are-vertical-and-green)
4. [PLN-04 The plan file is the state](#pln-04-the-plan-file-is-the-state)
5. [PLN-05 One plan file, one shape](#pln-05-one-plan-file-one-shape)
6. [Plan file template](#plan-file-template)
7. [Pitfalls](#pitfalls)

---

## PLN-01 Research is blind to the task

A researcher who knows the goal reports what fits its guess of the solution instead of what the codebase actually contains. Give each read-only researcher an area and concrete questions, never the task. Ask for file paths, signatures and conventions, not file dumps. Typical areas: the BC's `domain` and `application` packages, `ports.go`, adapters in `internal/{api,worker,cli,desktop}`, `migrations/`, `docs/domain/<bc>.md` when present, and `AGENTS.md` for the module's gate commands.

Every researcher also reports code that is **not** a pattern to copy: a workaround, a `TODO` or "for now" comment (BP-31), a `//nolint` whose reason excuses a design bug (BP-20), or a violation of a skill rule (a handler checking aggregate status, an unconditional `UPDATE` missing revision checks). Name each finding with its file path and the rule it breaks. The plan then builds on the skill rule rather than the workaround, and either schedules fixing the old code as its own step or raises it as an open question so the bug stops spreading.

Delegation pays when the areas are several and separable and each report comes back compact: a change crossing domain, ports, adapters and migrations. A change confined to one or two files costs more to brief than to read, so read those files directly. Either way, and when subagents are unavailable, write the findings down before designing anything.

**Bad**: the researcher is told the task and asked to design the solution.

```text
We're adding a ShipOrder use case driven by a warehouse message.
Look through internal/orders and internal/worker, figure out where it
should go, and paste the relevant files.
```

**Good**: three read-only researchers, each given an area and questions only.

```text
1. Read internal/orders/domain and docs/domain/orders.md. Report how
   Order transitions are written (method signature, *OrderError kinds,
   where the status sequence lives), how OrderStatus is spelled and
   parsed, and which test fixtures exist. Paths and signatures only.
2. Read internal/orders/application/ports.go and internal/api/pgstore.
   Report every OrderRepository method with its signature, the WHERE
   clause each adapter runs, and how a row becomes *domain.Order. List
   separately any write that is not conditional on expectedRevision.
3. Read internal/worker (or report that it does not exist) and migrations/.
   Report how messages are consumed, acked, retried and dead-lettered,
   and how migration files are named.
```

## PLN-02 Contracts are agreed before the plan

Most of the gap between expected and generated code sits in public contracts. Propose them in chat, in concrete Go terms, and write no plan file until the user agrees. List only the kinds that change: packages and files, interface and function signatures, error kinds/codes, migrations and test names. Omit unchanged kinds.

**Bad**: prose intentions, and the plan file written straight away.

```text
Plan: add a ship use case, a repository method and a worker handler,
then handle errors. Writing docs/plans/2026-03-02-ship-order.md now.
```

**Good**: exact Go contracts, then a request for agreement.

```text
Proposed contracts for ShipOrder:
- Packages and files: internal/orders/domain/order.go;
  internal/orders/application/usecases.go (or ship_order.go);
  internal/worker/consumer/parcel_dispatched.go (new)
- Domain: func (o *Order) Ship(now time.Time) error;
  domain.StatusShipped ("shipped"); shippedAt *time.Time checked against
  status by OrderFromPersistence
- Use case: ShipOrderCommand { OrderID domain.OrderID; ShippedAt time.Time };
  ShipOutcome (ShipOutcomeApplied, ShipOutcomeAlreadyShipped);
  func (uc *ShipOrder) Execute(ctx context.Context, cmd ShipOrderCommand) (ShipOutcome, error)
  — returns ShipOutcomeApplied on first write, ShipOutcomeAlreadyShipped with no write on redelivery
- Port: OrderRepository.FindByIDUnscoped(ctx context.Context, id domain.OrderID) (*LoadedOrder, error)
  — LoadedOrder { Order *domain.Order; Revision int64 } supplies expectedRevision to Update
- Migration: migrations/<timestamp>_orders_shipped_at.sql adds shipped_at timestamptz NULL
  with CHECK ((status = 'shipped') = (shipped_at IS NOT NULL))
- Tests: TestOrder_ShipSetsShippedAt, TestShipOrder_RedeliveryWritesNothing,
  TestOrder_UnconfirmedCannotShip, TestPgOrderRepository_ShipPersistsAndDetectsConflict
Agree, or tell me what to change. I will write docs/plans/2026-03-02-ship-order.md once you agree.
```

## PLN-03 Phases are vertical and green

Each phase cuts through every layer it needs and leaves the **whole module** green: run the project's documented check command in `AGENTS.md`, or the full Go gate (`test -z "$(gofmt -l .)"`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...`). Running `go test` on only one package misses broken callers, worker tests, lint failures or `tools/checkrules` regressions. Phase 1 produces something observable: a test, an endpoint or a consumed message demonstrating the change end to end. An aggregate's invariants land in the phase that adds the aggregate or transition, never in a trailing "validation" phase.

**Bad**: horizontal layers, with invariants deferred to the end.

```markdown
## Phase 1: Types
- [ ] Add StatusShipped and ShipOrderCommand
## Phase 2: Persistence
- [ ] Repository method and migration
## Phase 3: Worker
- [ ] Consume the parcel-dispatched message
## Phase 4: Validation and error handling
- [ ] Reject shipping unconfirmed orders, make redelivery idempotent
```

**Good**: each phase is a vertical slice with its invariants and full module gate.

```markdown
## Phase 1: Ship an order from one message
A parcel-dispatched message marks a confirmed order shipped in Postgres.
- [ ] Order.Ship with transition guard, shippedAt invariant and full state × transition table test
- [ ] ShipOrder returning ShipOutcomeAlreadyShipped with no write on redelivery (TestShipOrder_RedeliveryWritesNothing)
- [ ] Migration, revision-guarded Update and shipped_at mapping with testcontainers-go round trip
- [ ] Worker consumer: decode, run ShipOrder, ack after commit
- [ ] Gate: gofmt -l, go vet ./..., golangci-lint run, go run ./tools/checkrules, go test -race ./...
## Phase 2: Failing messages
- [ ] Retry a failed delivery with bounded backoff, at most 5 attempts
- [ ] Dead-letter after the final attempt; never requeue forever
- [ ] Gate: gofmt -l, go vet ./..., golangci-lint run, go run ./tools/checkrules, go test -race ./...
```

## PLN-04 The plan file is the state

Progress lives in the checklists, so any agent in any session resumes from the plan file alone. The current phase is the first phase with an unchecked item. Tick each task when its code and tests are done. Keep completed tasks ticked across interruptions or gate failures. Tick the separate gate item only after the full module gate passes. Implement one phase per request and stop.

**Bad**: progress kept in prose that goes stale, forcing the next session to guess.

```markdown
**Status:** phase 2 mostly done (see chat), worker still flaky

## Phase 2: Failing messages
- Retry with backoff, at most 5 attempts
- Dead-letter after the last attempt
```

**Good**: the checklist alone shows exactly where to resume (phase 2, the dead-letter task).

```markdown
## Phase 1: Ship an order from one message
- [x] Order.Ship with transition guard, shippedAt invariant and full state × transition table test
- [x] ShipOrder returning ShipOutcomeAlreadyShipped with no write on redelivery (TestShipOrder_RedeliveryWritesNothing)
- [x] Migration, revision-guarded Update and shipped_at mapping with testcontainers-go round trip
- [x] Worker consumer: decode, run ShipOrder, ack after commit
- [x] Gate: gofmt -l, go vet ./..., golangci-lint run, go run ./tools/checkrules, go test -race ./...
## Phase 2: Failing messages
- [x] Retry a failed delivery with bounded backoff, at most 5 attempts
- [ ] Dead-letter after the final attempt; never requeue forever
- [ ] Gate: gofmt -l, go vet ./..., golangci-lint run, go run ./tools/checkrules, go test -race ./...
```

## PLN-05 One plan file, one shape

The plan lives at `docs/plans/<YYYY-MM-DD>-<slug>.md`, inside the module's allowed markdown layout (PRJ-10). It has three sections: Goal, Context and Phases. Context links the docs and code the implementer must read, states the exact gate commands, and records every decision agreed with the user so no later session re-asks them. Each phase has a short observable description, its public contracts and a checklist ending with the Go gate.

**Bad**: a scratch file in the wrong directory with no contracts, links or gate.

```markdown
<!-- .agents/plans/ship.md -->
# shipping
add shipping. use the worker. check with user about retries?
1. domain stuff
2. db
3. worker
```

**Good**: the standard shape, filled in (full template below).

```markdown
<!-- docs/plans/2026-03-02-ship-order.md -->
# Ship orders from the warehouse message
## Goal
Confirmed orders become shipped when the warehouse reports a dispatched parcel.
## Context
- Read first: docs/domain/orders.md, internal/orders/domain/order.go, internal/orders/application/ports.go
- Commands: test -z "$(gofmt -l .)" && go vet ./... && golangci-lint run && go run ./tools/checkrules && go test -race ./...
- Agreed with the user: redelivery returns ShipOutcomeAlreadyShipped without a write; dead-letter after 5 attempts
## Phases
### Phase 1: Ship an order from one message
Contracts: Order.Ship(now time.Time) error; ShipOrderCommand { OrderID, ShippedAt };
OrderRepository.FindByIDUnscoped; migrations/<timestamp>_orders_shipped_at.sql
- [ ] …
- [ ] Gate: run the complete module checks listed in Context and tick only when they pass.
```

## Plan file template

```markdown
# <Title: the change, in the domain's words>

## Goal
<One or two sentences: what is true when the plan is done.>

## Context
- Read first: <docs/domain/<bc>.md, the files and packages research found>
- Commands: <the project's check command from AGENTS.md, or the full Go gate>
- Agreed with the user: <each decision from the contract discussion>

## Phases

### Phase 1: <observable outcome>
<What a user or test can see working at the end of this phase.>

**Contracts** (only the kinds that change)
- Packages and files: <internal/<bc>/…, internal/<app>/…, cmd/<app>/…>
- Signatures: <interface methods, use-case Execute, domain methods>
- Errors: <new or changed <Agg>ErrorKind values and Code() strings>
- Migrations: <file name and schema change>
- Tests: <Test* function names>

- [ ] <slice item: code plus its tests>
- [ ] Gate: run the complete module checks listed in Context and tick this item only when they pass.

### Phase 2: <observable outcome>
…
```

## Pitfalls

- A researcher prompt that names the feature ("find where cancellation should go"). Breaks PLN-01.
- Listing `"Errors: none"` or `"Migrations: none"` in the contracts section instead of omitting unchanged kinds. Breaks PLN-02.
- Changing an agreed signature, weakening an error assertion or adding `//nolint` mid-implementation without going back to the user and updating the plan's contracts. Breaks PLN-02, PLN-04.
- A final phase called "validation", "error handling" or "tests". Breaks PLN-03.
- A phase that compiles only once the next phase lands, or a gate that runs only `go test ./internal/orders/...` instead of `./...` plus linters and `tools/checkrules`. Breaks PLN-03.
- Ticking the gate before it passes, unchecking finished tasks when the gate fails, or implementing two phases in one request. Breaks PLN-04.
- Planning a `(consumer, message_id)` dedupe table for a consumer that only calls an idempotent use case. The use case's idempotency and revision-guarded write already absorb redelivery (APP-20, ADP-20); that table belongs to writes owned by the adapter.
- Copying an issue tracker body into `docs/plans/` instead of agreed Go contracts, or putting the plan outside `docs/plans/`. Breaks PLN-05.
