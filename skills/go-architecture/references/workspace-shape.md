# Module shape

Which app packages exist, where bounded contexts (BCs) and their aggregates are drawn, how subdomains group them, and how packages import each other. The directory layout itself is in conventions §2; this file is about choosing what goes into it. Every example blueprints `shop`.

Contents:

1. [ARC-04 One app per stated need](#arc-04-one-app-per-stated-need)
2. [ARC-05 Contexts follow language and invariants](#arc-05-contexts-follow-language-and-invariants)
3. [ARC-06 Subdomains are business areas](#arc-06-subdomains-are-business-areas)
4. [ARC-07 No import edge between contexts](#arc-07-no-import-edge-between-contexts)
5. [Pitfalls](#pitfalls)

---

## ARC-04 One app per stated need

An app is an entry point (`cmd/<app>/main.go` calling `internal/<app>`): who or what starts the work. Each app wires its own adapters over the same BC use cases. An import from `internal/cli` or `internal/desktop` into `internal/api` to reuse a repository or DTO fails `depguard` and `go run ./tools/checkrules`. An unused app costs CI time, dependencies and a deployment path.

| App | Packages | Started by | Skill for its code |
|---|---|---|---|
| `api` | `cmd/api`, `internal/api` | HTTP clients: a browser, a mobile app, another service | `go-adapters`, `go-security` |
| `worker` | `cmd/worker`, `internal/worker` | messages and scheduled jobs | `go-adapters` |
| `cli` | `cmd/cli`, `internal/cli` | operators and batch runs (imports, exports, maintenance) | `go-adapters` |
| `desktop` | `cmd/desktop`, `internal/desktop` | a person at a local Wails UI, often offline | `go-desktop`, `go-ui` |

A product with no domain (a converter, a linter, a small one-off tool) is one flat module or `cmd/<tool>/main.go` + `internal/`, and only `go-best-practices` and the tooling baseline apply. Say so instead of drawing bounded contexts.

**Bad**: every app kind added "for later".

```text
Apps: api, worker, cli, desktop. A worker and a CLI are always useful later.
```

**Good**: each app names the need that starts it.

```text
| App    | Need                                                                | Decision |
| api    | customers place and cancel orders, staff confirm (FR-0001..FR-0004) | BD-0001  |
| worker | the warehouse's parcel-dispatched message ships an order (FR-0007)  | BD-0002  |
No cli: the inputs name no operator task. No desktop: every client is a browser.
```

## ARC-05 Contexts follow language and invariants

A BC (`internal/<bc>/{domain,application}`) is the boundary inside which each domain word has one meaning and the invariants that must hold together live. Draw it from the vocabulary and invariants in the inputs, then name its aggregate roots: each root is one consistency boundary (DOM-13). The first root of each context is what `go-project` scaffolds (`orders:Order`); additional roots follow `go-domain`.

Signals of a boundary: the same word means different things ("customer" is a `User` with credentials in `accounts` and a `CustomerID sharedkernel.UserID` on `Order` in `orders`), invariants never need to hold in one transaction, or parts change for different stakeholders at different cadences. Not a signal: a SQL table, a UI screen, a CRUD resource or a technical layer.

Start with fewer contexts: splitting a package later is cheaper than living with a boundary that cuts an invariant in half. Record only invariants the inputs state, and turn every gap into an open question (ARC-12). Each context's section seeds its `docs/domain/<bc>.md` after scaffolding (PRJ-14).

**Bad**: a context per table or screen, plus invented rules.

```text
Contexts: orders, order-lines, addresses, users, roles, prices
orders: an order has at most 20 lines and expires after 7 days
```

**Good**: contexts from language and invariants, gaps recorded as questions.

```text
orders    root Order; OrderLine is a child keyed by SKU
          invariants: at least one line, at most 50, no duplicate SKU, quantity 1..=1000,
          lines editable only while placed
          lifecycle: placed → confirmed → shipped; placed or confirmed → cancelled
accounts  root User: email unique; a disabled user cannot log in; roles Customer, Staff, Admin
"Customer": a User in accounts, a CustomerID (sharedkernel.UserID) in orders.
Open: may staff cancel a confirmed order, or only the customer a placed one?
```

## ARC-06 Subdomains are business areas

A subdomain is an area of the business (sales, warehousing), not a technical layer and not one context renamed. With two or more subdomains, BC trees are grouped one level deep as `internal/<subdomain>/<bc>/{domain,application}` (PRJ-13), updating `depguard` and `tools/checkrules`, and `scaffold.sh` takes `--bc <subdomain>/<bc>:<Root>` in create mode (or `--add-bc <bc>:<Root> --subdomain <area>` in add mode). With one business area, or when the inputs describe none, `internal/<bc>` stays flat.

**Bad**: groups named for layers, or a single subdomain group mixed with flat BCs.

```bash
--bc core/orders:Order --bc core/accounts:User --bc support/inventory:StockItem
--bc sales/orders:Order --bc accounts:User
```

**Good**: flat for one area; grouped once the inputs describe two or more business areas.

```bash
--bc orders:Order --bc accounts:User --bc inventory:StockItem
--bc sales/orders:Order --bc warehousing/inventory:StockItem --bc identity/accounts:User
```

## ARC-07 No import edge between contexts

Apps import contexts; a context's `domain` and `application` packages import only `internal/sharedkernel` and allowed pure packages (DOM-01, DOM-24). `depguard` and `tools/checkrules` reject context-to-context imports. When one context needs something another owns, the blueprint names how it gets it:

- **A port the caller owns**, when the caller needs an answer synchronously (APP-17). The interface lives in `internal/<bc>/application/ports.go`, speaks the caller's own types, and an app package (`internal/api` or `internal/worker`) implements it over the other context's store or use cases.
- **An event**, when another context only needs to react and losing the fact is not acceptable (ARC-08). The app package's outbox relay or consumer calls the reacting context's use case.
- **Its own local model, captured when the fact happens**, when the value must stay independent of later edits: `orders` holds its own `DeliveryAddress` snapshot on `Order` (DOM-24, DOM-17).

`internal/sharedkernel` holds only types shared by two or more contexts, and exists only once a second context needs it (conventions §2): `ValidationError`, `InfraError`, `UserID`, `Role`, `Actor`, `Staff`, `PageRequest`, `Page[T]`. An entity owned by one context (`User`) never moves there to avoid a port.

**Bad**: contexts import each other, and `internal/sharedkernel` absorbs an entity.

```text
internal/orders    → internal/accounts       (imports User for delivery address)
internal/inventory → internal/orders         (imports OrderLine to reserve stock)
internal/sharedkernel: UserID, Actor, User, DeliveryAddress, Money
```

**Good**: edges only from apps; each cross-context need has a named mechanism.

```text
internal/api    → internal/orders, internal/accounts, internal/sharedkernel
internal/worker → internal/orders, internal/inventory, internal/sharedkernel
internal/orders, internal/accounts, internal/inventory → internal/sharedkernel only
internal/sharedkernel: ValidationError, InfraError, UserID, Role, Actor, Staff, PageRequest, Page[T]

| Need                               | Mechanism                              | Owned by          | Implemented in           |
| orders prices the requested lines  | port Catalog.UnitPrices                | orders            | internal/api (PgCatalog) |
| inventory reacts to placed orders  | OrderPlaced event, outbox (BD-0006)    | orders records it | internal/worker consumer |
| orders ships to an address         | DeliveryAddress captured on PlaceOrder | orders            | —                        |
```

## Pitfalls

- `internal/inventory` importing `internal/orders` to reuse `SKU` instead of defining its own value object. Breaks ARC-07 (DOM-24).
- An `orders` use case calling an `accounts` use case directly. Breaks ARC-07 (APP-17).
- `internal/sharedkernel` created for a single context, or holding `Money` because a future context "might" share it. Breaks ARC-07.
- One context per aggregate, splitting one business invariant across two packages and two transactions. Breaks ARC-05.
- Adding `cmd/worker` "for background jobs" with no job named in the inputs. Breaks ARC-04.
- `internal/desktop` importing `internal/api` to share DTOs or Postgres repositories instead of wiring its own adapters over the use cases. Breaks ARC-04.
- A subdomain named after the single context inside it (`--bc orders/orders:Order`). Breaks ARC-06.
