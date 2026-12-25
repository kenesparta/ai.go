---
name: go-application
description: Designs Go use cases and ports in application packages. Use when writing or reviewing commands, business limits, repository interfaces, query ports, read models, pagination or in-memory fakes. Use go-domain for aggregates and go-adapters for net/http and pgx implementations.
license: MIT
metadata:
  author: kenesparta
  version: "1.1.0"
---

# Go application layer

Rules for `internal/<bc>/application` in a DDD/hexagonal bounded context: use cases, commands, port interfaces, read models and in-memory fakes. The shared conventions win over this skill, and this skill wins over `go-best-practices`; aggregates belong to `go-domain` and concrete `net/http`/`pgx` implementations to `go-adapters`. In an existing project, the code is the source of truth for patterns (naming, layout) and this skill for rules.

Use `go-hexagonal` when checking port interchangeability or moving an effect out of the core. Use `go-ddd` for ownership across contexts.

## Layout

```
internal/<bc>/application/
├── ports.go          LoadedOrder, OrderRepository, OrderQueries, Catalog
├── commands.go       PlaceOrderCommand, CancelOrderCommand, ConfirmOrderCommand, ShipOrderCommand
├── views.go          OrderView, OrderLineView, OrderSummary, OrderFilter
├── cancel_order.go   one file per use case (or usecases.go when small) + *_test.go
└── fakes/
    └── fakes.go      InMemoryOrderRepository, InMemoryCatalog (concurrency-safe, reusable by app tests)
```

Every use case follows the same shape: reject Go zero values and cheap rule failures, load, call the domain method, persist conditionally, and return the ID or view.

```go
func (uc *CancelOrder) Execute(ctx context.Context, cmd CancelOrderCommand) error {
	if cmd.Actor.IsZero() || cmd.OrderID.IsZero() {
		return domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "order_id", Reason: "required"})
	}
	loaded, err := uc.orders.FindByID(ctx, cmd.OrderID, cmd.Actor)
	if err != nil {
		return err
	}
	if loaded == nil {
		return domain.ErrOrderNotFound
	}
	if err := loaded.Order.Cancel(uc.now()); err != nil {
		return err
	}
	return uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents())
}
```

## Rules

### Use cases
- **APP-01** Write each use case as a concrete struct holding consumer-defined port interfaces, constructed with `New<UseCase>(...)`, exposing one `Execute(ctx context.Context, cmd <UseCase>Command) (..., error)` method; no generic `UseCase` interface wrapper. Concrete wiring stays explicit and easy to grep. [→ details](references/use-cases.md#app-01-a-use-case-is-a-concrete-struct-holding-port-interfaces)
- **APP-08** Make business decisions (existence checks, transitions) in the use case or domain, never in adapters. Status guards in SQL or handlers drift from the aggregate. [→ details](references/use-cases.md#app-08-business-decisions-stay-out-of-adapters)
- **APP-09** Run cheap validation and `IsZero()` checks first and expensive work (Argon2id hashing, I/O) last. Rejected commands then spend no CPU or round trips. [→ details](references/use-cases.md#app-09-cheap-checks-before-expensive-work)
- **APP-10** Obtain `now` (`time.Now().UTC()`) and new IDs (`domain.NewOrderID()`) in the use case and pass them to the domain; inject `now func() time.Time` (e.g. `WithClock`) only when a test must pin time. Domain logic stays deterministic without extra constructor noise. [→ details](references/use-cases.md#app-10-the-use-case-supplies-now-and-new-ids)
- **APP-11** Return the new ID (or a view) from a create use case; generate IDs in the application layer, never in adapters or database defaults. The aggregate and its events carry the ID before the write. [→ details](references/use-cases.md#app-11-a-create-use-case-returns-the-new-id)
- **APP-12** Validate batch size, zero values and uniqueness before I/O, then persist the complete batch in one port call. No partial batches and no per-item round trips. [→ details](references/use-cases.md#app-12-validate-the-whole-batch-then-persist-once)
- **APP-13** Enforce live references in the write transaction; for a catalog price snapshot, quote every distinct SKU at lookup and fail the whole command on any missing SKU. Unknown references never silently vanish. [→ details](references/use-cases.md#app-13-check-references-at-write-time)
- **APP-14** Commit cross-aggregate or aggregate-plus-event writes through one port method implemented in one `pgx.Tx`; across contexts without a shared transaction, use events plus an outbox (only when needed). Drain events with `TakeEvents()` and never publish directly from a use case. [→ details](references/use-cases.md#app-14-one-port-call-per-atomic-write)
- **APP-17** Reach another bounded context through a port interface the calling context owns (`Catalog`), implemented in the app package (`depguard`, `tools/checkrules`); never import another BC or call its use case. Contexts stay decoupled. [→ details](references/use-cases.md#app-17-another-context-is-a-port-this-context-owns)
- **APP-20** Make steps driven by messages or retries idempotent: when the aggregate is already in the target state, return an already-applied outcome (`ShipOutcomeAlreadyShipped`) with no write and no event. Redeliveries succeed instead of dead-lettering. [→ details](references/use-cases.md#app-20-message-driven-steps-are-idempotent)
- **APP-21** Reserve scarce or paid work atomically against the agreed business limit across entry points and replicas. Charge for work units and reuse the reservation on replay of the same intent. [Concurrency cases](references/use-cases.md#app-21-reserve-scarce-work)

### Commands and ownership
- **APP-06** Put the caller (`Actor`) in every command that touches owned data and pass it to every port call; staff flows are separate use cases (APP-19). Missing and foreign IDs both return `ErrOrderNotFound` at the port. [→ details](references/commands.md#app-06-owned-data-the-command-carries-the-caller)
- **APP-18** Accept intents, never state: a command names one change, and a use case never builds or saves an aggregate from client-supplied status, prices or ownership fields. Clients cannot forge transitions or totals. [→ details](references/commands.md#app-18-clients-send-intents-never-state)
- **APP-19** Give staff-only commands `Actor sharedkernel.Staff`, constructed solely by `sharedkernel.NewStaff(actor)` after the role check, and reject `cmd.Actor.IsZero()` in the use case. A missing role check fails to compile, and a zero struct fails at runtime. [→ details](references/commands.md#app-19-staff-only-commands-carry-the-staff-capability)

Customer flows load with `FindByID(ctx, id, owner)`; `FindByIDUnscoped(ctx, id)` appears only for `sharedkernel.Staff` commands or message-driven flows so review can grep for it. [→ details](references/commands.md#scoped-and-unscoped-loads)

### Ports
- **APP-02** Declare port interfaces in `internal/<bc>/application/ports.go`, one write port per aggregate, holding only the methods its use cases call, with `ctx context.Context` first (`noctx`). Small consumer-owned interfaces avoid unused CRUD methods. [→ details](references/ports.md#app-02-consumer-defined-ports-one-per-aggregate)
- **APP-03** Make ports speak domain types and aggregate errors (`*domain.OrderError`), with no SQL, column names or driver types; take value objects (`domain.Email`) so every lookup uses the normalized form. [→ details](references/ports.md#app-03-ports-speak-domain-types)
- **APP-05** Make updates conditional: `Update(ctx, order, expectedRevision, events)` returns `ErrOrderConflict` when the stored revision differs, guarding same-status edits too. Single-field updates compare the expected field (`expectedHash`, `expectedRole`). [→ details](references/ports.md#app-05-updates-are-conditional)
- **APP-15** Test use cases with hand-written, concurrency-safe `InMemory*` fakes in `internal/<bc>/application/fakes/` that clone stored aggregates, record inputs and mirror conditional field updates. App tests can import `fakes/` directly with `-race`. [→ details](references/ports.md#app-15-concurrency-safe-in-memory-fakes)

### Read side
- **APP-04** Keep the repository for writes (one aggregate in, one out); route lists and projections through `<Agg>Queries`, returning view structs (`*OrderView`, `OrderSummary`). Lists never load full aggregates. [→ details](references/queries.md#app-04-repository-writes-queries-reads)
- **APP-07** Write no pass-through use cases: a read with no logic beyond owner scoping calls the query port directly from the handler, and owner-scoped query methods take `owner sharedkernel.UserID` as a required non-pointer value. [→ details](references/queries.md#app-07-no-pass-through-use-cases)
- **APP-16** Paginate with a `sharedkernel.PageRequest` whose `Limit` is capped (default 50, max 100), returning `sharedkernel.Page[T]` with items and total from one snapshot, even for empty pages past the end. Use keyset/cursor pagination only when needed. [→ details](references/queries.md#app-16-paginate-with-a-capped-pagerequest)

## Review checklist

- Ownership: commands carry `Actor` or `Staff` with `IsZero()` guards; `FindByIDUnscoped` only for `Staff` or messages (APP-06, APP-19; full access control is SEC-04).
- No client state in commands: no status, unit price, total or owner from request bodies (APP-18).
- `loaded.Revision` (or expected field) captured before mutation and passed to `Update` (APP-05).
- Events drained with `TakeEvents()` and handed to the write port; never published directly (APP-14).
- Cheap checks and zero-value guards run before hashing or I/O; `now` and IDs come from the use case (APP-09, APP-10, APP-11).
- Concrete use-case structs, no generic `UseCase` wrapper, `ctx` first on every port method, VOs on lookup params (APP-01, APP-02, APP-03).
- Lists live on `<Agg>Queries` with a capped `PageRequest` and single-snapshot `Total`; no pass-through read use cases (APP-04, APP-07, APP-16).
- Cross-BC calls go through a port this BC owns; message-driven steps return early in the target state (APP-17, APP-20).
- Use-case tests run with `go test -race` over `fakes/InMemory*` asserting exact error kinds (APP-15, BP-23).

## References

- [use-cases.md](references/use-cases.md): read when writing or reviewing use-case structure, step order, creation, batches, atomic writes, cross-BC ports or idempotent message handling.
- [commands.md](references/commands.md): read when designing commands, deciding between scoped and unscoped loads, or adding staff-only flows.
- [ports.md](references/ports.md): read when declaring port interfaces, guarding conditional updates, or writing concurrency-safe fakes.
- [queries.md](references/queries.md): read when adding read views, list filters, owner-scoped queries or pagination.
