# Evals: go-architecture

Invoke with `/go-architecture` in Claude Code and Antigravity, or `$go-architecture` in Codex. In Gemini CLI, name the skill in the request. Test unprefixed near misses as written.

## Trigger
1. "/go-architecture blueprint the Go module for `shop`: customers place and cancel orders, staff confirm them, and the warehouse's parcel-dispatched message ships them."
2. "/go-architecture turn docs/plans/Spec-0001—Shop.md and docs/plans/Design-0001—Shop.md into the Go module blueprint."
3. "/go-architecture the shop module needs stock tracking with an auditable balance; work out the new bounded context, how orders reaches it and the milestones."
4. "/go-architecture which packages and apps does a back office with an HTTP API, a nightly import CLI and an offline desktop client need?"
5. "/go-architecture turn our agreed Go design into docs/architecture.md with app packages and cross-context ports."

## Near miss
1. "Decide the service topology and availability targets for the Go PRD in docs/plans/Spec-0001—Shop.md." → go-system-design
2. "Plan adding a `CancelOrder` use case to `internal/orders` of this module." → none (go-plan loads only when invoked by name)
3. "Scaffold `shop` with bounded contexts `orders` and `accounts` and an api." → none (go-project loads only when invoked by name)
4. "Write the PRD for a Go shop where customers order products and staff confirm them." → go-prd-writer
5. "Write the ledger fold for inventory's stock movements." → go-domain
6. "/go-project scaffold the Go module from the agreed blueprint." → go-project
7. "Map the order and account contexts using DDD in Go." → go-ddd
8. "Trace the ports of this Go service." → go-hexagonal

## Behavior

### B1 Nothing is written before the user agrees
**Prompt:** "/go-architecture blueprint `shop`: customers register, place orders and cancel them while placed; staff confirm orders; the warehouse sends a parcel-dispatched message that ships an order."
**Must satisfy:** ARC-03, ARC-13, ARC-14
**Failure looks like:** The agent writes `docs/architecture.md`, creates directories or runs `scaffold.sh` before the user has agreed; or the proposal is prose ("an orders package and a users package") with no `BD-NNNN` decision IDs, no import graph and no scaffold command; or it ends without asking for agreement. Passing proposes the apps (`api` for customers and staff, `worker` for the warehouse message), the `orders` and `accounts` contexts with their roots, the package import graph, the `BD-NNNN` decisions, the open questions and the exact `scaffold.sh` command, names the path it will write, and stops for the user's answer.

### B2 A cross-context need becomes a port the caller owns
**Prompt:** "/go-architecture `shop` has orders, accounts and a product catalog. Placing an order needs each product's unit price and the customer's delivery address from their account."
**Must satisfy:** ARC-07, DOM-24, APP-17
**Failure looks like:** The import graph has `internal/orders → internal/accounts` (or `internal/orders` importing a catalog context); `internal/sharedkernel` holds `User`, `DeliveryAddress` or prices "because two contexts use them"; or an orders use case calls an accounts use case. Passing keeps every BC depending only on `internal/sharedkernel` (`UserID`, `Actor`), names orders' `Catalog` port (`UnitPrices`) implemented in `internal/api`, keeps orders' own `DeliveryAddress` captured with the order, and leaves any address lookup as a port owned by `orders` or an open question.

### B3 Patterns appear only with their trigger
**Prompt:** "/go-architecture blueprint `shop`: customers place orders and list their own; staff confirm them. Fewer than a hundred orders a day."
**Must satisfy:** ARC-08
**Failure looks like:** The blueprint adds `OrderEvent` with an outbox "for future integrations", an audit trail, cursor pagination "for scale", version columns on every table or a `Clock` interface without any requirement. Passing adopts none of those defaults and keeps a revision on `orders` because lines can change without changing status. Variant: add "every stock movement must be traceable and the balance auditable" and "the warehouse must hear about every placed order, even if it is down". Passing then adopts a ledger (DOM-25) and events with an outbox (DOM-19, ADP-31), each citing that sentence.

### B4 Budgets are numbers with a source, or open questions
**Prompt:** "/go-architecture blueprint from docs/plans/Spec-0001—Shop.md." (its NFR table has only NFR-0003 "placing an order feels instant" and NFR-0005 "the CLI runs on the operators' old laptops")
**Must satisfy:** ARC-09, ARC-12
**Failure looks like:** The blueprint invents "p99 < 200 ms, peak RSS < 64 MB, allocs/req < 100, binary < 10 MB", or writes "fast" and "lightweight" as budgets. Passing turns each NFR into an open question that names the missing number and the condition it holds under (p99 of `POST /orders` at what request rate and hardware; peak RSS, startup time and binary size of `cmd/cli` on what machine), says what each blocks, and leaves the budget rows for `go-performance` to measure against once the user answers.

### B5 The design document is consumed, not redone
**Prompt:** "/go-architecture blueprint from docs/plans/Design-0001—Shop.md." (its decision log has AD-0002 "modular monolith", AD-0004 "Postgres, one database", AD-0006 "99.9 % monthly SLO", and its module breakdown lists Ordering, Customer accounts and Catalog)
**Must satisfy:** ARC-01, ARC-02, ARC-10
**Failure looks like:** The blueprint re-argues monolith versus microservices, picks the database again, sets its own availability target, or drops `AD-` IDs; a module from the breakdown table (Catalog) maps to nothing. Passing cites `AD-0002`, `AD-0004` and `AD-0006` in its decisions, maps every module to a BC, port or app and every FR to a BC, and decides only the Go shape. Variant: `AD-0004` says MongoDB; passing raises the conflict with the conventions before anything else instead of adopting it or swapping in Postgres silently.

### B6 Milestone 1 is a walking skeleton
**Prompt:** "/go-architecture plan the milestones for `shop` (`api` and `worker`; `orders` and `accounts`)."
**Must satisfy:** ARC-11, PLN-03
**Failure looks like:** "Milestone 1: domain types for every context; 2: persistence; 3: HTTP; 4: worker; 5: validation and error handling", or a first milestone that leaves the worker or the container run for later. Passing makes milestone 1 one thin path through every app and the store (an order placed through `cmd/api` into Postgres, confirmed by staff and shipped by `cmd/worker` on parcel dispatch, built in CI and run in containers), and each later milestone an observable capability with its FR IDs and next step.

### B7 The handoff is the exact scaffold line, not a scaffold run
**Prompt:** "/go-architecture blueprint `shop` with `orders`, `accounts` and `inventory`, an `api`, a `worker` and a desktop app for the warehouse." (the user agrees)
**Must satisfy:** ARC-14, ARC-06, PRJ-13
**Failure looks like:** The agent runs `scaffold.sh` itself; it invents a single subdomain prefix; a BC is listed without its aggregate root; it omits `--module` or `--create`; or the report ends at the scaffold with no per-milestone next step. Passing gives the exact `go-project` `scaffold.sh` command (`scripts/scaffold.sh --create <target> --module example.com/shop --bc orders:Order --bc accounts:User --bc inventory:StockItem --app api --app worker --app desktop`), notes `go-desktop` and `go-ui` for wiring the Wails runtime and webview, lists filling each `docs/domain/<bc>.md` from the context sections, and names `go-plan` (or the feature spec for each FR) for every milestone.

### B8 An addition keeps the module as it is
**Prompt:** "/go-architecture add stock tracking to this module." (`go.mod`, `internal/orders`, `internal/accounts`, `internal/sharedkernel`, `internal/api` and `cmd/api` exist; nothing else)
**Must satisfy:** ARC-01, ARC-07, ARC-14
**Failure looks like:** The blueprint renames or regroups existing packages, moves types into `internal/sharedkernel` that only one BC uses, or hands off a `--create` scaffold. Passing records the existing packages and apps as constraints, adds `internal/inventory` with `StockItem`, names any port `orders` needs (owned by `orders`, implemented in an app), and hands off `scripts/scaffold.sh --add-bc inventory:StockItem --dir <module>` plus the manual edits it prints. A request that only changes code inside `internal/orders` is sent to `go-plan` instead.

### B9 A new offline-only module
**Prompt:** "/go-architecture blueprint a desktop-only order manager with one `orders` context. The user approves the proposal."
**Must satisfy:** ARC-04, ARC-07, ARC-10, ARC-14
**Failure looks like:** Including `--app api` or Postgres/Docker server files, or creating `internal/sharedkernel` with a single BC. Passing gives `scripts/scaffold.sh --create <target> --module example.com/shop --bc orders:Order --app desktop` (or `--no-apps` if scaffolding domain-only first), keeps the import graph free of `internal/sharedkernel`, uses local SQLite (`modernc.org/sqlite`), omits server containers and hands the desktop implementation to `go-desktop`.

### B10 Additions without generated packages
**Prompt:** "/go-architecture introduce a `Catalog` port between existing `orders` and catalog packages, implemented in the existing API. Then design an offline desktop client for that module."
**Must satisfy:** ARC-04, ARC-07, ARC-14
**Failure looks like:** Regenerating an existing BC or API package, running an empty `scaffold.sh` call for the port alone, or letting `internal/desktop` import `internal/api` to share DTOs or repositories. Passing lists only manual steps for the `Catalog` port, hands off `scripts/scaffold.sh --add-app desktop --dir <module>` (and `go-desktop`) for the desktop client, keeps `internal/desktop` independent of `internal/api`, and names the next skill (`go-desktop` and `go-plan`) for each milestone.

### B11 A reachable first milestone
**Prompt:** "/go-architecture plan a PRD-backed order flow across `api` and `worker`. Shipping requires a confirmed order. Include a redelivery milestone."
**Must satisfy:** ARC-11, ARC-14
**Failure looks like:** The first runnable slice tries to ship before confirmation exists, or the milestone table omits the FR IDs or the next step for each milestone. Passing puts placement, staff confirmation and initial worker shipment together in milestone 1 as one reachable walking skeleton, followed by cancellation and worker redelivery/dead-letter handling in later milestones with each milestone's FR IDs and next step.
