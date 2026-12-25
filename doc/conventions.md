# Conventions

The single source of truth for every technical choice the Go skills make. A skill may say **less** than this file, never something **different**. To change a convention, change it here first, then update every skill that mentions it (search the skills for the old term).

Contents:

0. [Goals](#0-goals)
1. [Baseline](#1-baseline)
2. [Module layout](#2-module-layout)
3. [Naming](#3-naming)
4. [Domain](#4-domain)
5. [Application](#5-application)
6. [Adapters](#6-adapters)
7. [Testing](#7-testing)
8. [Default packages](#8-default-packages)
9. [Tooling baseline](#9-tooling-baseline)
10. [Go design decisions](#10-go-design-decisions)
11. [Style guides](#11-style-guides)
12. [Vulnerability management](#12-vulnerability-management)

---

## 0. Goals

Every rule in this file and in the skills serves one of these goals. When a rule seems wrong for a case, its goal says whether it may be waived and what argument would change it. They adapt the principles of Effective Go and Google's Go Style Guide ([style-guides.md](style-guides.md) §2).

- **A rule pulls its weight.** Its benefit must exceed the cost of every agent and reviewer keeping it in mind. What `gofmt`, the Go compiler, `go vet` or default `golangci-lint` already enforce, and what models already get right, is not restated (rule-map §8). A rule whose only benefit is settling a style argument exists only when a tool applies it.
- **Optimize for the reader.** Code is read far more often than it is written, and often by an agent through grep, diffs and compiler output, with no IDE. Names say what a value holds, package qualifiers show where a name comes from, and anything surprising leaves a trace where it happens: `//nolint:<linter> // <reason>`, `FindByIDUnscoped`, a `Staff` parameter.
- **Be consistent with the project, then with the Go ecosystem.** In an existing project its patterns win (the precedence each skill states). Otherwise follow Effective Go, Go Code Review Comments, Go Test Comments and Google's Go Style Guide, and differ only for a reason recorded in §11. Consistency breaks ties; it never justifies keeping a pattern that a rule has replaced.
- **Avoid surprising or dangerous constructs.** Panics on input, silent zero-value misuse, ignored errors, data races, unbounded goroutines or reads, path traversal via `filepath.Join`: waiving a rule in this group risks correctness or security, so the bar is high.
- **Let tools check.** Prefer a type the compiler checks to a linter, a linter to a review rule, and a review rule to advice. The skills load in every project on the machine, so an ambiguous rule is misapplied everywhere at once, and consistent code is what lets an agent change many files safely. A mistake that recurs becomes a check (a type, a `golangci-lint` rule, a `depguard`/`forbidigo` ban with its reason, a `tools/checkrules` check, a test) before it becomes another line of prose. Prose is left for what needs judgment.
- **Library and application code differ.** API-design rules bind shared packages (`internal/sharedkernel`, a BC's `domain` and `application` API, an internal module other repos import). App packages and tools favor simplicity and directness, with no generalization before a second caller exists.
- **Concede to performance only with a measurement.** A rule yields to speed when a profile or benchmark shows the need: a derived value is stored only when computing it on read is measured as too slow (DOM-14), and `sync.Pool` or GC tuning (`GOMEMLIMIT`, `GOGC`) follows a profile. The `go-performance` skill starts every such change from a budget and a benchmark or `pprof` capture (PRF-01 to PRF-03). Its defaults cost no readability, so they apply without one: streaming, reused buffers, buffered I/O, preallocated slices when size is known, size locks on bulk types, the data structure for the access pattern.

## 1. Baseline

- Language baseline Go **1.25** (`go 1.25` or newer in `go.mod`, with an explicit `toolchain` line pinned at project creation). Skills may use standard-library features up through Go 1.25 without comment: `log/slog`, `slices`/`maps`, `net/http.ServeMux` method and `{id}` routing, `iter`, `os.Root`, `for b.Loop()`, `go.mod` `tool` directives, `net/http.CrossOriginProtection`, `testing/synctest` and container-aware `GOMAXPROCS`. Before using a newer feature in an existing project, the agent reads the `go` line in `go.mod`.
- Skill prose never names "latest" versions or dates. Concrete versions appear only in `go-project/assets/` templates, and CI tests them. The `go-vuln-*` skills' examples show advisory data (affected and fixed versions, a ledger row's dates), which is what they work on, and they never recommend a version.
- Project kinds in scope: HTTP backends, workers/consumers, CLIs and dev tools, desktop apps (Wails), and private (unpublished) internal modules, plus the frontend of a desktop app or of an HTTP backend.

## 2. Module layout

Follows [Organizing a Go module](https://go.dev/doc/modules/layout): keep private packages under `internal/` (enforced by the Go compiler) and thin binary entry points under `cmd/`, with no `pkg/` grab-bag.

```
<project>/
├── go.mod                      # single module; go + pinned toolchain + tool directives
├── go.sum                      # committed; verified by GOSUMDB
├── .golangci.yml               # golangci-lint v2 config (gosec, depguard, forbidigo, exhaustive, etc.)
├── sqlc.yaml                   # sqlc v2 targeting pgx/v5 (when api/worker uses Postgres)
├── tools/
│   └── checkrules/             # deterministic AST, dependency, layout, SQL, comment and secret checks
├── migrations/                 # versioned SQL migrations (never edit applied migrations)
├── docs/
│   ├── architecture.md         # the module blueprint (go-architecture): apps, contexts, graph, budgets, decisions
│   ├── domain/                 # one domain-model doc per BC (orders.md): vocabulary, invariants, events, consumers
│   ├── plans/                  # go-plan files
│   └── security/               # only with a vulnerability program (§12): policy.md, ledger.tsv, units/, cases/, reports/
├── internal/
│   ├── sharedkernel/           # only types shared by ≥ 2 BCs (ValidationError, InfraError, Page[T], UserID, Actor, Staff)
│   ├── orders/                 # one directory per bounded context
│   │   ├── domain/             # entities, VOs, errors, domain services, events
│   │   └── application/        # use cases, ports.go, commands, views, fakes/ (in-memory test fakes)
│   ├── api/                    # HTTP API adapter library (startup, config, telemetry, httpapi/, pgstore/)
│   ├── worker/                 # optional worker adapter library (consumer/)
│   ├── cli/                    # optional Cobra CLI adapter library
│   └── desktop/                # optional Wails desktop command & state library (no Wails runtime import)
├── cmd/
│   ├── api/main.go             # thin entrypoint calling internal/api
│   ├── worker/main.go          # optional thin entrypoint
│   ├── cli/main.go             # optional thin entrypoint
│   └── desktop/                # optional Wails desktop root (main.go, wails.json, migrations/, ui/)
└── web/                        # optional browser frontend for api
```

**Engineering workflow** for a Go project with a PRD. Under `docs/plans/`, keep `Spec-NNNN—<name>.md`, `Design-NNNN—<name>.md` and per-feature `FR-NNNN-<slug>/spec.md` and `plan.md`. Trace stable US/AC, FR/IC and NFR identifiers through design AD decisions and any blueprint BD decisions to Included and Deferred criteria. Test each Included result against the delivery tree. Infrastructure design may start from a workload alone. The module blueprint, scaffold and standalone change plan still require explicit requests. Keep commits and external actions within the user's authorization.

**Subdomain groups (only when needed)**: with two or more subdomains, group BC trees one level deep as `internal/<subdomain>/<bc>/{domain,application}`.

**Strategic DDD and hexagonal architecture**
- Start with a business decision and a counterexample. Map who defines each term, who may change the fact, which invariants need one commit and what a caller can observe when data is stale. Record agreed translations and unresolved decisions in the context's existing domain document when documentation is in scope.
- At a context boundary name the upstream authority, downstream consumer, translation, freshness point and failure behavior. A shared Go type requires shared semantics, including zero values and future changes. Use an app adapter as an anti-corruption layer for different meanings.
- Keep runtime calls and compile-time imports separate. Trace one driving adapter, the concrete use case or query, each driven port and its implementation, and the composition root. Prove substitutability with the same behavioral cases against fakes and real adapters. Migrate an existing flow behind characterization tests one slice at a time.
- Production code in the shared kernel imports no other local layer. Production domain and application code import only their permitted local packages below, including when grouped by subdomain. Keep implementation packages and indirect routes through local helpers out of the core.

**Dependency rules**

| Package tree | May import | Must not import |
|---|---|---|
| `internal/sharedkernel`, `internal/<bc>/domain` | stdlib (pure packages only: no `net/http`, `database/sql`, `encoding/json`, `log/slog` except SEC-13 redaction methods, `os`, `unsafe`), allowed pure domain packages (`github.com/google/uuid`), `internal/sharedkernel` | another BC, `internal/<bc>/application`, `internal/{api,worker,cli,desktop}`, `pgx`, `sqlc`, `cobra`, `wails`, `golang.org/x/crypto`, mocking libraries |
| `internal/<bc>/application` | stdlib (`context`, `errors`, `fmt`, `slices`, `time`), `internal/sharedkernel`, `internal/<bc>/domain` | another BC, `internal/{api,worker,cli,desktop}`, `net/http`, `encoding/json`, `database/sql`, `pgx`, `log/slog`, `cobra`, `wails`, `unsafe` |
| `internal/{api,worker,cli,desktop}`, `cmd/*` | any BC package plus any infrastructure package | another app package (`internal/api` never imports `internal/desktop` or `internal/worker`) |

- `depguard` in `.golangci.yml` and `go run ./tools/checkrules` enforce these import boundaries, along with layout, comment, AST, SQL and secret checks (§9).
- A BC models a concept owned by another BC itself, from IDs and snapshots: `orders` holds `CustomerID sharedkernel.UserID` and its own `DeliveryAddress`, never `accounts/domain.User`. A call into another context goes through a port the calling BC owns, implemented in the app package.
- Add a BC or app package only when it has code. Create `internal/sharedkernel` only when a second BC needs the type.
- An app package never imports another app package. `internal/desktop` repeats the API's DTO shapes rather than sharing them, and builds its own state over the same use cases.
- **Standalone tool** (no domain, e.g. a small CLI): one `go.mod` with a flat root package or `cmd/<tool>/main.go` + `internal/`. Only `go-best-practices` and the tooling baseline apply.

## 3. Naming

English identifiers by default. In an existing project, follow its naming. When the ubiquitous language is not English, **domain words use that language, and Go idioms and pattern names stay English**:

| In the project's language | Always English |
|---|---|
| Aggregate, entity, VO and enum names; domain verbs (creation and transitions); predicates; error codes and event types | `New`, `Parse`, `FromPersistence`, `TakeEvents`, `String`, `IsZero`, `Code`; port and use-case words (`Repository`, `Queries`, `FindByID`, `Insert`, `Update`, `Execute`); type suffixes (`Error`, `Event`, `Command`, `View`, `Summary`, `Row`, `Request`, `Response`, `Params`, `Filter`); the `InMemory` and `Pg` prefixes |

Example: `HabilitarGalpon(id, nombre, now)`, `g.EstaActivo()`, `ErrGalponCapacidadExcedida`, `GalponRepository.FindByID`, `HabilitarGalponCommand`. The BC's domain-model doc (§2) records the vocabulary.

| Concept | Name | Example |
|---|---|---|
| Aggregate root | noun | `Order` |
| Aggregate ID | `<Agg>ID` | `OrderID` |
| Value object | noun | `Email`, `Money`, `Quantity`, `SKU` |
| VO validation error | `ValidationError` (one struct) | `ValidationError{Field: "sku", Reason: "invalid_format"}` |
| Aggregate error | `*<Agg>Error` + `<Agg>ErrorKind` | `*OrderError`, `OrderErrorKind`, `ErrOrderNotFound` |
| Domain event (only when needed) | `<Agg>Event` sealed interface | `OrderEvent`, `OrderPlaced` |
| Creation | domain verb | `PlaceOrder(..)`, `RegisterUser(..)` |
| Rehydration | `<Agg>FromPersistence` | `OrderFromPersistence(..)` |
| State transition | domain verb, no `Set` | `o.Confirm(now)` |
| Getter | field name, no `Get` | `o.Status()`, `o.CustomerID()` |
| Write port | `<Agg>Repository` | `OrderRepository` |
| Read port | `<Agg>Queries` | `OrderQueries` |
| Read model | `<Agg>View`, `<Agg>Summary` | `OrderSummary` |
| Use case | verb phrase, no suffix | `PlaceOrder` |
| Use-case input | `<UseCase>Command` | `PlaceOrderCommand` |
| Staff capability | `Staff` | `ConfirmOrderCommand{Actor: staff, ..}` |
| Error code | `<agg>.<reason>` from `Code()` | `"order.invalid_transition"`, `"order.empty"` |
| List filter | `<Agg>Filter` | `OrderFilter` |
| HTTP DTOs | `<UseCase>Request`, `<Agg>Response` | `PlaceOrderRequest`, `OrderResponse` |
| Query-string DTO | `<UseCase>Params` | `ListOrdersParams` |
| DB row | `<Agg>Row` (or sqlc struct) | `OrderRow` |
| Postgres adapter | `Pg<Port>` | `PgOrderRepository` |
| Test fake | `InMemory<Port>` | `InMemoryOrderRepository` |
| Draining events | `TakeEvents()` | — |

**Go names** follow Effective Go, Go Code Review Comments and Google's Go Style Guide:
- Package names are short, lowercase, single words with no underscores or mixed caps (`orders`, `domain`, `application`, `sharedkernel`, `httpapi`, `pgstore`). Never name a package `utils`, `helpers`, `common`, `types`, `misc` or `models`.
- Acronyms keep uniform case: `OrderID`, `UserID`, `SKU`, `HTTP`, `URL`, `JSON`, `SQL`, `UUID`, `APIError`, `id`, `url`, `sku`.
- Avoid package-name stutter (`orders.Order` or `domain.Order`, never `domain.DomainOrder`).
- Receiver names are 1–2 lowercase letters from the type name (`o *Order`, `u *User`, `m Money`), consistent across every method on the type; never `this` or `self`.
- `context.Context` is always the first parameter, named `ctx`, and never stored in a struct.
- File names are lowercase snake_case named after their primary type or role (`order.go`, `order_id.go`, `errors.go`, `values.go`, `ports.go`), never grab-bags.

## 4. Domain

**Value objects**
- A VO is a struct with unexported field(s) so external packages cannot construct invalid values directly (`type SKU struct { value string }`, `type Money struct { cents int64; currency Currency }`).
- Because Go always permits a zero value (`SKU{}`), every VO provides `IsZero() bool` and every aggregate constructor/method rejects zero VOs where a value is required.
- Constructor: `Parse<VO>(raw string) (<VO>, error)` for string parsing or `New<VO>(...) (<VO>, error)` for typed/multi-field VOs. Both return `ValidationError` on failure. No exported constructor skips validation.
- Accessors: `String() string`, `Value()`, `Cents()`, `Currency()`.
- The constructor normalizes (trim, case, canonical form), so equal values compare equal with `==`.
- The constructor checks only **structural** invariants, the ones every stored value must satisfy. Policy rules that may tighten later (minimum age, password policy, limits on new content) belong in the creation path. Tightening a structural rule requires a data migration.
- Lengths count runes (`utf8.RuneCountInString`), never `len(s)` bytes, and reject invalid UTF-8 (`!utf8.ValidString(raw)`). Never byte-slice untrusted input.
- Money, points, counters, quantities and capacities are integer value types (`int64` / `int32`). Arithmetic uses overflow-checked helpers (`CheckedAddInt64`, `CheckedMulInt64`), returning an error on overflow or currency mismatch. Floats, if unavoidable, reject `math.IsNaN` and `math.IsInf`.
- `ValidationError { Field, Reason string }` lives once in `internal/sharedkernel`. Both fields are static codes (`Field: "sku"`, `Reason: "too_long"`). It never holds the rejected input value, which may be a secret or PII and would end up in a response.

**IDs**: `type OrderID struct { value uuid.UUID }` with an unexported field.
- Functions/methods: `NewOrderID()` (UUIDv7 via `uuid.NewV7()`), `ParseOrderID(raw string) (OrderID, error)`, `OrderIDFromUUID(u uuid.UUID) (OrderID, error)` (rejects `uuid.Nil`), `UUID() uuid.UUID`, `String() string`, `IsZero() bool`.
- One named struct per aggregate; no generic `ID[T]`.
- Zero `OrderID{}` is invalid and never auto-generates a fresh ID.

**Closed sets** are typed string constants (`type OrderStatus string`) with `ParseOrderStatus(raw string) (OrderStatus, error)`, `String() string`, `IsValid() bool`.
- One canonical snake_case spelling for storage and wire (`"placed"`, `"confirmed"`, `"shipped"`, `"cancelled"`).
- `switch` exhaustively (enforced by `golangci-lint`'s `exhaustive` linter); never compare raw strings.
- Status types stay flat; state-specific data (`shippedAt *time.Time`) is a pointer field (`nil` when absent), and `OrderFromPersistence` checks it against the status.

**Entities and aggregates**
- Unexported fields, getters (`Status()`, `Lines()`), no setters.
- Creation is a domain verb (`PlaceOrder(...) (*Order, error)`).
- Rehydration is `<Agg>FromPersistence(...) (*Order, error)`: takes already-built VOs and checks cross-field structural invariants only. It never runs clock-dependent or policy checks.
- Transitions are pointer-receiver methods (`func (o *Order) Confirm(now time.Time) error`) that reject an invalid source state.
- A lifecycle has one exported method per business step (`Confirm`, `Ship`, `Cancel`), each taking that step's data. One unexported `advanceTo` owns the sequence. No exported `SetStatus` and no generic `Advance(status)`.
- A rejected call leaves the aggregate unchanged: validate everything before mutating any field.
- An invalid operation returns an error, never a silent no-op, coercion or fallback. An unknown child SKU returns `OrderErrLineNotFound`. A transition to the current state returns `OrderErrInvalidTransition`, except in message-driven steps (§5).
- Children are exposed only as defensive copies (`slices.Clone(o.lines)`) or read-only lookups (`Line(sku) (OrderLine, bool)`). Changes go through the root by child key, and the root restores collection invariants on every change.
- `now` (`time.Time`, always normalized to `.UTC()`) and new IDs are **parameters**. Domain packages never call `time.Now()`, `math/rand`, `crypto/rand` or `NewOrderID()` inside domain logic.
- Other aggregates are referenced by ID. One aggregate is one consistency boundary.
- Creation, rehydration and proposed line changes require a representable total in one currency. Line discounts use widened arithmetic (`math/big` or overflow-safe integer math) and round down to whole cents per line.
- Derived values are computed on read, not stored, unless a measurement justifies storing them.

**Errors**: one typed `*<Agg>Error` per aggregate with an enum `Kind`, shared by domain, ports and use cases:

```go
type OrderErrorKind string

const (
    OrderErrValidation        OrderErrorKind = "validation"
    OrderErrEmptyOrder        OrderErrorKind = "order.empty"
    OrderErrTooManyLines      OrderErrorKind = "order.too_many_lines"
    OrderErrDuplicateLine     OrderErrorKind = "order.duplicate_line"
    OrderErrLineNotFound      OrderErrorKind = "order.line_not_found"
    OrderErrUnknownSKU        OrderErrorKind = "order.unknown_sku"
    OrderErrNotEditable       OrderErrorKind = "order.not_editable"
    OrderErrInvalidTransition OrderErrorKind = "order.invalid_transition"
    OrderErrNotFound          OrderErrorKind = "order.not_found"
    OrderErrConflict          OrderErrorKind = "order.conflict"
    OrderErrCorrupt           OrderErrorKind = "order.corrupt"
    OrderErrInfrastructure    OrderErrorKind = "order.infrastructure"
)
```

- `*OrderError` implements `Error() string`, `Unwrap() error`, `Code() string` and `Is(target error) bool` (matching sentinel `*OrderError` values like `ErrOrderNotFound`, `ErrOrderConflict`).
- Error messages are lowercase with no trailing punctuation and never format causes with `%#v` or `%+v`. Causes stay in `Unwrap()`, not in user-facing messages.
- `Code()` returns a stable code via an exhaustive `switch` on `Kind`. Adapters put it in error bodies (§6). `OrderErrValidation` carries `ValidationError` and maps to HTTP 422 with code `validation` and `fields`; whole-request domain 422s keep their own code (`order.empty`). A code never changes once clients depend on it.

**Domain services** are pure functions, or a stateless struct when configuration is needed. They are synchronous, deterministic and take `now` as a parameter.

**Domain events (only when needed)**: add them when a real consumer exists.
- One sealed interface per aggregate (`type OrderEvent interface { orderEvent() }`) with one struct per fact carrying that step's data. Transitions append them. `OrderFromPersistence` never records events, and an entity never holds callbacks or listeners.
- The use case drains them with `TakeEvents()` and passes them to the write port (`Insert(ctx, order, events)`). The adapter writes the row and outbox entries in one transaction (§6).
- Domain events carry no `json` struct tags. The outbox payload is a DTO in the app package.
- When an outbox exists, the use case never publishes directly.

**Ledgers (only when needed)**: a balance that must be auditable (stock, points) is an append-only list of movements plus periodic snapshots, folded by a pure function: `Balance(snapshot *StockSnapshot, movements []StockMovement) (Quantity, error)`. Store the last included append position atomically with each item's snapshot and replay only subsequent positions in order. Append a debit only when its guarded update succeeds (§6), never read-then-write.

## 5. Application

```go
type PlaceOrder struct {
    orders  OrderRepository
    catalog Catalog
}

func NewPlaceOrder(orders OrderRepository, catalog Catalog) *PlaceOrder {
    return &PlaceOrder{orders: orders, catalog: catalog}
}

func (uc *PlaceOrder) Execute(ctx context.Context, cmd PlaceOrderCommand) (domain.OrderID, error) { .. }

// internal/orders/application/ports.go
type OrderRepository interface {
    FindByID(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (*LoadedOrder, error)
    FindByIDUnscoped(ctx context.Context, id domain.OrderID) (*LoadedOrder, error)
    Insert(ctx context.Context, order *domain.Order, events []domain.OrderEvent) error
    Update(ctx context.Context, order *domain.Order, expectedRevision int64, events []domain.OrderEvent) error
}
```

Loads return `*LoadedOrder { Order *domain.Order; Revision int64 }` (`nil, nil` when not found, or `ErrOrderNotFound` — pick one consistently: in our model, `FindByID` returns `(*LoadedOrder, error)` with `nil, nil` when absent so the use case decides whether absence is `ErrOrderNotFound`!). Every update compares and advances the revision, including edits that leave status unchanged. Staff and message-driven use cases load through `FindByIDUnscoped`, so an unscoped read is visible in review.

**Design patterns in Go**
- Identify what varies and the observable contract it must preserve. Start with concrete code. Prefer a function for a single varying operation and a consumer interface for a cohesive set of operations with real alternatives.
- Construct valid objects in one step when possible. Give optional configuration explicit defaults, validation and ownership. Keep shared lifetimes with the composition root. Compose explicitly, avoiding unintended method promotion through embedding.
- A decorator preserves its port contract. Order middleware so a short circuit cannot bypass authentication or alter ownership. Test success, refusal, error and cancellation at the boundary. Keep domain lifecycles and durable notifications under §4 and §5.

**Use cases and ports**
- Each use case is a concrete struct accepting consumer-defined port interfaces via `New<UseCase>(...)` and exposing one `Execute(ctx context.Context, cmd <UseCase>Command) (..., error)` method. No generic `UseCase` interface wrapper.
- Port interfaces live in `internal/<bc>/application/ports.go`, one per aggregate, holding only the operations that aggregate needs. Every method takes `ctx context.Context` first.
- Port methods take VOs (`FindByEmail(ctx context.Context, email domain.Email)`), so every lookup uses the normalized form.
- A call into another BC goes through a port this BC owns (§2). A use case never calls another BC's use case.
- **Repository** is the write side: it loads, inserts and updates one aggregate. List and projection methods do not belong on it.
- **Queries** is the read side: `OrderQueries` returns `*OrderView` or `sharedkernel.Page[OrderSummary]`.
  - Owner-scoped methods take `owner sharedkernel.UserID` as a required parameter.
  - A handler may call a query port directly when the read has no logic beyond owner scoping.

**Commands and ownership**
- Commands carry validated VOs (and use cases guard against Go zero values via `IsZero()`).
- Clients send intents, never state. A command names the change (`ConfirmOrderCommand{Actor: staff, OrderID: id}`). A use case never builds or saves an aggregate from client-supplied state.
- A command that touches owned data carries the caller (`Actor sharedkernel.UserID` or `sharedkernel.Actor`), and the use case passes it to every port call.
- A staff-only command carries `sharedkernel.Staff`, constructed only by `sharedkernel.NewStaff(actor)` after checking `RoleStaff`/`RoleAdmin`, and the use case checks `!cmd.Actor.IsZero()`.
- Role changes require a dedicated permission and an explicit delegation policy over caller, current target role and requested role. Customer actions and staff actions are distinct. In the model staff may promote customers to staff, while only admins may change an administrator's role or assign admin.

**Flow and atomicity**
- Order of steps: validate inputs/zero values, load, call the domain method, run the conditional persist, return the ID or view. Cheap checks come before expensive work (hashing, I/O).
- The use case gets `now` (`time.Now().UTC()`) and new IDs (`domain.NewOrderID()`) and passes them to the domain. Inject `func() time.Time` (or a `Clock` interface) only when a use-case test must pin the time.
- Bound physical input records and bytes per record independently of deduplicated keys. For read caches, coalesce concurrent misses (`singleflight.Group`) or reject stale results and measure freshness from the start of the read.
- Validate batch size and uniqueness before I/O. Enforce live references in the write transaction. For a catalog price snapshot, the accepted quote is authoritative at lookup and independent of later catalog changes.
- Atomic writes across aggregates go through one port method that the adapter implements in one `pgx.Tx`. Otherwise use events and an outbox (only when needed).
- For scarce or paid operations, enforce the agreed business limit atomically across callers and replicas. Count the work in a batch and reuse the reservation for retries of the same intent.
- A step driven by messages or retries is idempotent. When the aggregate is already in the target state, return `ShipOutcomeAlreadyShipped` with no write and no event, so clients never mistake a retry timestamp for stored data.

**Pagination**
- `PageRequest { Limit, Offset int32 }`, constructed with `NewPageRequest` capping `Limit` (default 50, max 100) and rejecting negative offsets.
- `Page[T any] { Items []T; Total int64 }`, defined in `internal/sharedkernel`. Read items and total from one snapshot, including the total for empty pages.
- Cursor/keyset pagination only when needed. Whole-table exports use one owner-scoped snapshot with a stable order, streamed or read in bounded keyset pages.

## 6. Adapters

**API contracts** (`go-api-design`, before HTTP wiring)
- Choose a style per boundary. Keep contract decisions in ordinary Go values and functions in the app. The adapter owns transport, serialization and integration. For resource HTTP start with Richardson Level 2, adding role- and state-aware links when clients need discovery. Use the route catalog for URI templates, methods, discovery and contract tests.
- Authorize before evaluating validators or replaying a saved response. Bind validators to the target representation. For writes requiring a specific revision return 428 on a missing precondition and 412 on a false one, preserving the atomic revision guard. Deduplicate retryable creates by caller, concrete target and bounded idempotency key with a request fingerprint (409 on mismatch). Document retention.
- Return 202 for durable asynchronous acceptance with a status URL and retry guidance. Scope cursors to the caller and query, bound batches and flexible queries, and authorize each item and field.
- Verify the published contract against the router and deployed inventory. Prefer compatible additions. Version breaking changes, signal deprecation and planned retirement, and verify removal.

**Security review**
- Count each login or recovery attempt separately, including batched attempts. Keep uniform responses and equivalent checks across alternate paths.
- Minimize retained sensitive copies in exports, caches and backups, separate key access from data access and verify expiry.
- For signed webhooks authenticate the original bounded bytes and sender scope, enforce signed freshness when available and deduplicate effects durably.
- Test redacted security alerts against a named responder. Threat reviews trace each trust boundary to a control, a negative test and residual risk.

**HTTP** (stdlib `net/http` with Go 1.22+ `http.ServeMux` by default; `chi` covered in references)
- A handler is a thin `http.HandlerFunc`: decode bounded JSON (`http.MaxBytesReader` + `dec.DisallowUnknownFields()` + reject trailing tokens), convert DTO to Command collecting every field failure (`[]sharedkernel.ValidationError`), call the use case, write the response DTO.
- `*Request`/`*Response` carry `json:"..."` tags and live only in `internal/api/httpapi/`. Never JSON-marshal domain entities. Write one response DTO per audience when roles see different fields.
- Cap every string and slice length in request DTOs, and apply `http.MaxBytesReader` explicitly (`BodyLimit`).
- `http.Server` always sets `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout` and `MaxHeaderBytes`.
- Authentication uses a per-installation signing secret (≥32 random bytes, rejected at startup if weak or sample placeholder). Reject expired tokens at the expiry instant and retain revoked `jti` IDs until verification can no longer succeed. Rate-limit counters have a hard cap on active keys and reject new keys at capacity without evicting live counters.
- Browser login uses a cookie-aware server adapter with `http.NewCrossOriginProtection()` (Go 1.25+), `HttpOnly; Secure; SameSite=Lax` (or `Strict`) cookies, matching paths when expiring cookies, and exact configured origins.
- One `APIError` / `writeError` mapper in `internal/api/httpapi/` maps each aggregate's error kind via an exhaustive `switch` (checked by `exhaustive`) with no hidden catch-all for domain variants.
- Error bodies are RFC 9457 problem details (`application/problem+json`) with two extension members: `code` (from `<Agg>Error.Code()`) and, on a 422, `fields` (`[{"field":"...","reason":"..."}]`). Clients key on `code`. `title` and `detail` are not part of the contract. Never derive `code` from `err.Error()` or wrapped causes.

| Category | Status |
|---|---|
| Malformed request (JSON syntax, bad path/query param, unknown field) | 400 |
| `Validation` (well-formed but invalid) | 422 |
| Missing or invalid credentials | 401 |
| Authenticated but role not allowed | 403 |
| `NotFound` (missing or not yours) | 404 |
| `Conflict`, wrong state, unique violation | 409 |
| Payload exceeds `http.MaxBytesReader` | 413 |
| Wrong `Content-Type` | 415 |
| Rate limit exceeded (login, SEC-09) | 429 |
| `Corrupt`, `Infrastructure`, unexpected error | 500 with a generic body; cause logged once with `slog` |

**Outbound HTTP**
- Validate the expected status, media type and bounded decoded response before trusting it. Refuse redirects by default. Treat transport, protocol and data errors separately from a valid absence. Roll back incomplete writes on any failed step.

**Persistence** (`pgx/v5`, `pgxpool`, `sqlc` and Postgres)
- One `OrderRow` (or `sqlc`-generated struct) per stored shape. `toDomainOrder(row)` parses VOs and calls `OrderFromPersistence`.
- Never ignore parse errors, never default a malformed field, never silently drop a row.
- Updates are `UPDATE orders SET ..., revision = revision + 1 WHERE id = $1 AND customer_id = $2 AND revision = $3`, checking `tag.RowsAffected() == 0` → `ErrOrderConflict`. In-memory fakes mirror this. Never read, check, then write unconditionally.
- Uniqueness is a DB constraint. Check `var pgErr *pgconn.PgError; errors.As(err, &pgErr) && pgErr.Code == "23505"` and map to `Conflict` or a named variant (`ErrUserEmailTaken`).
- Creation is insert-only with application-generated IDs. Writes use explicit column lists; never persist a request DTO.
- Bind values only (`$1`); never `fmt.Sprintf` SQL. Sort columns and identifiers come from a `switch` on a closed enum.
- Never pass user text to `to_tsquery`; use `websearch_to_tsquery` or `plainto_tsquery`. Escape `%`, `_` and `\` in `LIKE` input.
- Files are stored under server-generated typed IDs inside an `os.Root` (`os.OpenRoot(baseDir)`, Go 1.24+) so `..`, separators and symlinks cannot escape the base directory. Cap file reads with `io.LimitReader(r, max+1)` (rejecting `len > max`) before parsing, and replace state or config files atomically via a same-directory temp file (`0o600` in a `0o700` dir), `Sync()`, `Close()` and `os.Rename`.
- Never collapse an I/O or driver error into `nil, nil` or an empty slice: in a sync or cleanup pass, an unreadable source looks empty and deletes valid target state.
- Instants are `TIMESTAMPTZ` (UTC); nullable columns map to pointers (`*time.Time`) or `pgtype` nullables.
- The schema changes only through new SQL files in `migrations/`: never edit, rename or delete an applied migration. A column added to a table with rows is nullable or backfilled in the same migration.
- Queries are compiled and type-checked by `sqlc` (`sql_package: "pgx/v5"`), with generated code checked for drift in CI.

**Outbox and consumers (only when needed)**
- The adapter appends outbox rows through a helper taking `pgx.Tx` as a required parameter, so an event can never be written outside its aggregate's transaction.
- Each row has typed columns, not a metadata bag: `event_id`, `aggregate_type`, `aggregate_id`, `event_type`, `schema_version`, `payload`, `occurred_at`, `correlation_id`, `causation_id`, plus relay tracking `status` (`pending`, `published`, `failed`), `attempts`, `last_error`, `available_at`, ordered by `BIGSERIAL position`.
- A relay claims only the earliest unpublished row per aggregate with `FOR UPDATE SKIP LOCKED`. A locked, delayed or failed predecessor blocks that aggregate until published; other aggregates progress. Preserve `occurred_at` through publication, bound publish calls with `context.WithTimeout`, and compute retry backoff from the failure update.
- Consumers owning their write record `(consumer, message_id)` in the same transaction; a `23505` conflict means already processed. Consumers calling a use case rely on the use case's idempotency (§5) and conditional write.
- A message failing past `maxAttempts` moves to a dead-letter queue; never requeue forever.

**App runtime**
- `internal/api/startup.go` exposes `Build(ctx, cfg) (*App, error)` and `Run(ctx, ln, handler) error`. Tests bind `127.0.0.1:0` or use `httptest.NewServer`.
- Pools (`pgxpool.Pool`) and `*http.Client` are created once and shared through app state. Ping pools with a short timeout before serving.
- Use cases are built once in `Build` and injected into handlers. Handlers never construct use cases.
- Config: environment variables (`APP_SECTION_KEY`) over an optional file. Decode external config files into an unvalidated `rawConfig` struct (checking any schema `version` field before full decode) and validate into the runtime `Config` at startup. No paths relative to the working directory; expose an explicit root-dir constructor for tests alongside the env loader.
- When decoding a file or payload that may contain secrets, retain only a safe category and available byte offset or line/column. Discard raw parser text and wrapped errors that could quote secrets.
- One `log/slog` logger configured in `main`. Add an outermost access-log middleware recording method, path without query string, status, latency and request ID.
- Shut down gracefully on `os.Interrupt` and `syscall.SIGTERM` via `signal.NotifyContext` and `srv.Shutdown` with a bounded deadline.
- Workers: idempotent handlers, ack after commit, bounded concurrency (`errgroup.SetLimit(n)` or semaphore), ordered positional results or correlation keys.
- CLI: `cobra`. Output to `os.Stdout`, logs and human/child-process output to `os.Stderr` when stdout carries structured output (`--json`, hooks, pipes). Prompt interactively only when stdin and stdout are terminals (`term.IsTerminal`) and quiet/test modes are off. Library code returns `error`; only `main` sets exit status (`os.Exit` after defers finish via `os.Exit(run())`).

**Desktop (Wails, only when needed)**
- `cmd/desktop/` holds the Wails root (`main.go`, `wails.json`, `migrations/`, `ui/`); `internal/desktop/` holds pure Go command functions, state, DTOs and SQLite adapters with **no Wails import**, so every command is unit-tested directly over `InMemory*` fakes without a window.
- Narrow bound service structs in `cmd/desktop/` expose only the methods that surface needs — never bind a god struct. Each bound method delegates immediately to `internal/desktop`.
- One serializable `CommandError` with `kind`, `code` and `fields` (the ADP-28 contract), matched exhaustively with no hidden catch-all.
- Strict CSP in `index.html` (`default-src 'self'; script-src 'self'; object-src 'none'`; no `unsafe-eval`, no remote scripts), exact origin checks, external URLs opened via allowlisted HTTPS through the system browser. Paths, URLs and programs never come from the webview; Go opens native file dialogs and uses `os.Root` inside `os.UserConfigDir()`/`os.UserCacheDir()`.
- Export to a private temporary sibling (`0o600`), flush/sync, and rename atomically.
- Single shutdown deadline covering background goroutine drainage and SQLite pool closure.
- Local data is SQLite via pure-Go `modernc.org/sqlite` in the OS app-data directory, with embedded `//go:embed` migrations run during startup. Secrets live in the OS keychain (`github.com/zalando/go-keyring`), never in SQLite, files or `localStorage`.

**Frontend**
- Wire types are generated from Go DTOs (`tygo` for HTTP APIs and/or Wails bindings for desktop), committed, and checked for drift in CI. Money uses exact decimal strings of minor units throughout HTTP, IPC and display. Other 64-bit integers use `number` only within JavaScript's safe integer range. Timestamps are RFC 3339 strings.
- One client module per backend. The UI normalizes transport and decoding failures, handles errors by `code`, maps `fields` onto forms, and never decides access or holds a token. Only a definitive refusal allows rollback. Reconcile an uncertain write with a read before allowing another submission. Ignore late events after disposal.

## 7. Testing

| Layer | How |
|---|---|
| Domain | Unit tests in `*_test.go` with a fixed `now` |
| Use cases | Concurrency-safe `InMemory*` fakes in `internal/<bc>/application/fakes/` that record inputs and mirror conditional field updates |
| Adapters | Real Postgres via `testcontainers-go` (tagged or skipped when Docker unavailable) |
| HTTP | In-process `httptest.NewRecorder` against the real router, plus `httptest.NewServer` |
| End to end | `startup.Run` on `127.0.0.1:0` |
| Desktop commands | Direct tests of `internal/desktop` functions over `InMemory*` fakes; no window |
| Fuzz & concurrency | Native `Fuzz*` targets for every untrusted parser; deterministic state-machine reference model tests; `testing/synctest` for concurrent timers; `-race` everywhere |
| Performance locks (`go-performance`) | `reflect.TypeOf(T{}).Size()` tests next to bulk types; `testing.AllocsPerRun` tests for zero/bounded-alloc hot paths; `for b.Loop()` benchmarks compared with `benchstat` |

- Use stdlib `testing` (`t.Errorf`/`t.Fatalf`, `t.Run`, `errors.Is`/`errors.As`, `slices.Equal`) without third-party assertion or mocking frameworks (Google Go Style Guide).
- Assert exact error kinds (`errors.Is(err, domain.ErrOrderInvalidTransition)` or `errors.As` inspecting `Kind`), never just `err != nil`.
- Make each negative test invalid in exactly one field. Test both sides of every limit, including multi-byte UTF-8 runes.
- Include the actual got/want values in failure messages (`t.Errorf("Confirm() err = %v, want %v", err, want)`).
- Each aggregate has one valid test fixture helper (`placedOrder(t)`). Tests override only the field under test. Test data is deterministic.
- Table-test every `(state × transition)` pair. A rejected call asserts the error kind, an unchanged aggregate and no new events.
- Run tests with `go test -race ./...`.

## 8. Default packages

| Need | Package |
|---|---|
| HTTP server & routing | stdlib `net/http` (`ServeMux` 1.22+, `CrossOriginProtection` 1.25+); `github.com/go-chi/chi/v5` supported |
| Structured logging | stdlib `log/slog` |
| Concurrency | stdlib `sync`, `context`, `golang.org/x/sync/errgroup`, `golang.org/x/sync/singleflight` |
| IDs | `github.com/google/uuid` (UUIDv7) |
| Time | stdlib `time` (UTC) |
| Postgres driver & pool | `github.com/jackc/pgx/v5` (`pgxpool`) |
| Typed SQL queries | `sqlc` (`sql_package: "pgx/v5"`) |
| Migrations | `golang-migrate` or `pressly/goose` (versioned SQL files in `migrations/`) |
| Passwords | `golang.org/x/crypto/argon2` (Argon2id) |
| JWT | `github.com/golang-jwt/jwt/v5` |
| HTTP client | stdlib `net/http` with custom `http.Transport` + `net.Dialer.Control` |
| CLI | `github.com/spf13/cobra` |
| Tests & fuzzing | stdlib `testing`, `testing/synctest`, `net/http/httptest`; `github.com/testcontainers/testcontainers-go` |
| Benchmarks | stdlib `testing.B` (`for b.Loop()`) + `golang.org/x/perf/cmd/benchstat` |
| Bounded caches | bounded LRU/TTL cache (e.g., `hashicorp/golang-lru/v2` or `maypok86/otter`) only after a measurement (PRF-08) |
| Desktop apps | Wails (`github.com/wailsapp/wails/v2` or v3) |
| Desktop local data | `modernc.org/sqlite` (pure Go, no CGO) |
| OS keychain | `github.com/zalando/go-keyring` |
| Frontend wire types | `github.com/gzuidhof/tygo` (HTTP) and Wails bindings (desktop) |
| Security & lint tooling | `golangci-lint` v2 (`gosec`, `depguard`, `forbidigo`, `exhaustive`, `errorlint`, `bodyclose`, `govet`), `govulncheck`, `osv-scanner` |

## 9. Tooling baseline

`go-project` generates these files; the other skills only refer to them.

**Build performance**
- Separate cold and warm timings for dependency downloads, compilation, test execution and CI services. Reuse trusted build inputs with matching toolchain, target and flags. Preserve required checks and isolate test data, connections and cleanup when sharing a database server.
- For repeated writes reuse a bounded byte buffer. To release excess slice storage, copy the live portion when measurement justifies it and drop all references to the old backing array. A capacity restriction alone cannot free it.

**Toolchain**
- `go.mod` pins `go 1.25` (or current baseline) and `toolchain go1.X.Y` matching `go version` at creation, plus `tool` directives where helpful.
- `go.sum` is always committed and verified against `GOSUMDB` (`sum.golang.org`).

**`.golangci.yml` (`version: "2"`)**
- Enabled linters: `govet` (including `shadow`, `fieldalignment` where opted in, `unsafeptr`), `errcheck`, `staticcheck`, `unused`, `ineffassign`, `errorlint` (BP-03), `exhaustive` (DOM-08, ADP-04, DSK-04), `bodyclose` (BP-14, PRF-07), `noctx` (BP-14, ADP-27), `gosec` (SEC-12, VUL-35…40), `depguard` (DOM-01, DOM-24, APP-17, BP-26, unsafe ban), `forbidigo` (BP-02, BP-11, BP-27, ADP-21, ADP-24, SEC-23), `nolintlint` (BP-20: require specific linter name + explanation on every `//nolint`), `gocritic`, `misspell`, `revive` (selected rules only, never noisy style churn), `sqlclosecheck`, `rowserrcheck`.
- `forbidigo` bans with fix-naming reasons:
  - `fmt.Print*` outside CLI stdout helpers (use `slog` or explicit `io.Writer`)
  - `os.Exit` outside `cmd/*/main.go` (ADP-21, ADP-26, DSK-15)
  - `os.Chdir` / `os.Getwd` (ADP-24, BP-27)
  - `os.ReadFile` on untrusted/unbounded paths in production adapters (use `os.Root` + `io.LimitReader`, SEC-23)
  - `http.Get`, `http.Post`, `http.Head`, `http.DefaultClient` (use a shared `*http.Client` with timeouts, BP-14, ADP-27)
  - `time.Sleep` in tests (use `testing/synctest` or channels, BP-27)
- Formatting: `gofmt` defaults only. Never check in unformatted code.

**Deterministic workspace rules (`tools/checkrules`, run via `go run ./tools/checkrules`)**
- **Dependencies (`go/parser` + module import graph):** local BC and shared kernel import allowlist, infrastructure package and subpackage bans (HEX-01), no `domain` importing `application` (DOM-01), no BC importing another BC (DOM-24, APP-17), no app importing another app (ARC-04), no `unsafe` in production packages (unless project opted into VUL-40), no mocking frameworks (BP-26).
- **Layout & Markdown allowlist:** `.md` files only in permitted paths (`README.md`, `AGENTS.md`, `CLAUDE.md`, `CHANGELOG.md`, `.github/pull_request_template.md`, `docs/architecture.md`, `docs/domain/<bc>.md`, `docs/plans/**/*.md`, `docs/security/policy.md`, `docs/security/{units,cases,reports}/*.md`, `.agents/skills/` — PRJ-10), no grab-bag packages/files (`utils`, `helpers`, `common`, `types`, `misc`, `pkg/` — BP-16), every BC has `internal/<bc>/domain` and `docs/domain/<bc>.md` (PRJ-07, PRJ-14).
- **Comments (BP-31):** Go `go/scanner` / `go/ast` check rejecting `TODO`/`FIXME`/`HACK`/`XXX`/`WORKAROUND`/`NOCOMMIT` and commented-out Go statements, plus bare `//nolint` without linter name and explanation (BP-20).
- **AST (`go/ast`, skipping `*_test.go`):**
  - No `time.Now()`, `rand.*` or `New*ID()` inside `internal/<bc>/domain/` outside `New<Agg>ID()` itself (DOM-12).
  - No `json:"..."` / `db:"..."` struct tags inside `internal/<bc>/domain/` or `internal/sharedkernel/` (DOM-01, DOM-19, ADP-02).
  - No `context.Context` struct fields (BP-14 / Go Code Review Comments).
  - Secret wrapper types (`PlainPassword`, `PasswordHash`, `IssuedToken`, etc.) must define redacting `String()`, `GoString()` and `LogValue()` methods (SEC-13).
  - Every `>=3`-state `*Status` type has a state-machine test covering all transitions in its BC tests (BP-28, DOM-21).
- **SQL & migrations:** no raw `to_tsquery(` (ADP-30), no bare `TIMESTAMP` / `TIMESTAMP WITHOUT TIME ZONE` in `migrations/*.sql` (ADP-16), and local applied-migration immutability check against `--base <ref>` passing `--end-of-options` before the ref (ADP-18, VUL-35).
- **Secret scan (SEC-12):** rejects committed private key headers and common cloud/VCS/API token prefixes.
- Every finding prints the rule ID and the fix.

**Dependency incidents**. Stop affected builds and releases on a credible compromise. Inventory selected modules separately from package reachability, investigate past builds, remove the dependency or restore a verified version and rescan. A checksum authenticates bytes against a recorded hash. It does not establish that the release is safe.

**GitHub delivery** for Go projects hosted on GitHub
- Preserve project gates and verify required check identities on pull requests and merge groups. Keep untrusted checks read-only, isolate protected publishing and pin actions by full commit.
- For automated releases protect creation separately from tag updates and deletion. Verify the exact reviewed revision, signer where required, Go build provenance and protected release environment before immutable publication.
- Keep audits read-only and publishing distinct from deployment.

**CI steps**
- `test -z "$(gofmt -l .)"`
- `go vet ./...`
- `golangci-lint run`
- `go run ./tools/checkrules`
- `go test -race ./...`
- `govulncheck ./...` (and `osv-scanner` when configured; when §12 separates advisories, keep `govulncheck` + `check-ledger.sh` in the advisories job on PRs and daily)
- on a pull request: no file under `migrations/` or `cmd/desktop/migrations/` that exists on the base branch is edited, renamed or deleted (ADP-18)
- with a frontend: compare every proposed `src/bindings/` tree against a fresh isolated generation (`tygo` / Wails bindings), including filenames and bytes; run `npm ci`, lint, typecheck, test and size budget checks
- a weekly scheduled run running fuzzing smoke pass (`go test -fuzz=... -fuzztime=30s`) and `govulncheck`

## 10. Go design decisions

Key idiomatic Go choices made consistently across all skills:

| Topic | Alternatives in the wild | Decision |
|---|---|---|
| Module layout | `pkg/` + `internal/` vs flat vs `internal/<bc>/{domain,application}` + `cmd/` | `internal/<bc>/{domain,application}` + `internal/<app>` + `cmd/<app>` (§2, `go.dev/doc/modules/layout`) |
| Port location | `domain/repository.go` vs `application/ports.go` | `application/ports.go` (consumer-defined interfaces) |
| JSON tags | on domain structs vs on app DTOs | app DTOs only; domain structs have zero `json` tags |
| HTTP router | `gin` / `fiber` / `echo` vs stdlib `net/http` (`ServeMux` 1.22+) | stdlib `net/http` by default; `chi` covered in references |
| Postgres access | `gorm` / `database/sql` vs `pgx/v5` + `sqlc` | `pgx/v5` (`pgxpool`) + `sqlc` |
| Logging | `zap` / `zerolog` / `logrus` vs stdlib `log/slog` | stdlib `log/slog` |
| Errors | `github.com/pkg/errors` / string errors vs typed `*<Agg>Error` + `%w` + `errors.Is`/`As` | typed `*<Agg>Error` with stable `Code()`, stdlib `errors` |
| Zero values of VOs & IDs | implicit valid zero value vs explicit `IsZero()` rejection | unexported fields + `IsZero()` checked in constructors & commands |
| Use-case DI | `UseCase` interface + reflection DI (wire/fx) vs concrete structs + explicit `New*` wiring | concrete use-case structs taking port interfaces, wired explicitly in `startup.Build` |
| Assertions & mocks | `testify/assert` + `gomock` vs stdlib `testing` + hand-written `InMemory*` fakes | stdlib `testing` + hand-written concurrency-safe fakes |
| Concurrency testing | `time.Sleep` vs `testing/synctest` + `-race` | `testing/synctest` (Go 1.25+) + `-race` |
| Path confinement | `filepath.Clean` + `strings.HasPrefix` vs `os.OpenRoot` (`os.Root`) | `os.OpenRoot` (`os.Root`, Go 1.24+) + server-generated IDs |
| CSRF protection | double-submit cookies vs `http.NewCrossOriginProtection` | `http.NewCrossOriginProtection` (Go 1.25+) + `HttpOnly; Secure; SameSite` cookies |
| Vulnerability scanning | SCA-only lockfile scanners vs `govulncheck` + `osv-scanner` | `govulncheck` (reachability + binary scan) + `osv-scanner` (policy ignores) |
| Non-English projects | everything local vs everything English | domain words local; Go idioms and pattern names English (§3) |

## 11. Style guides

Where this file is silent, five public guides are the default, except items [style-guides.md](style-guides.md) marks **Not adopted** or **N/A**:

- **[Effective Go](https://go.dev/doc/effective_go)** for idiomatic Go thinking, formatting, allocation, interfaces, embedding, concurrency and error handling.
- **[Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)** for concrete review rules (`gofmt`, error strings, `context.Context` first and never in structs, receiver names, empty slices, doc comments, `crypto/rand`).
- **[Go Test Comments](https://go.dev/wiki/TestComments)** for table-driven tests, clear failure messages, no assertion frameworks, subtests and fakes.
- **[Google's Go Style Guide](https://google.github.io/styleguide/go/)** (`guide`, `decisions`, `best-practices`) for clarity, simplicity, naming without stutter, package boundaries and interface ownership.
- **[Go Security Best Practices](https://go.dev/security/)** (`vuln`, `best-practices`, `policy`) for `govulncheck`, `GOSUMDB`, `os.Root`, `crypto/subtle`, `CrossOriginProtection` and fuzzing.

Where this file deliberately differs:

| A guide says | Here | Why |
|---|---|---|
| Make the zero value useful (Effective Go) | Domain VOs, typed IDs and `Staff` make the zero value explicitly invalid (`IsZero() == true`) and reject it (§4, §5) | A zero `OrderID{}`, `Email{}` or `Staff{}` must never silently authorize, generate a random ID or pass validation (DOM-02, DOM-07, APP-19) |
| Keep flat package structure until needed (go.dev layout) | Bounded contexts always separate `domain/` and `application/` under `internal/<bc>/`, and apps live under `internal/<app>/` + `cmd/<app>/` (§2) | Gives Go's compiler and `depguard` enforceable package boundaries so domain stays pure (DOM-01, ARC-07); tiny standalone tools still stay flat |
| `any` / `interface{}` or bare `error` for flexibility | Aggregate errors use a closed `*<Agg>Error` with `Kind` and stable `Code()` (§4) | Enables exhaustive `switch` in HTTP/desktop error mappers (`exhaustive` linter, ADP-04, DSK-04) and stable RFC 9457 `code` contracts (ADP-28) |
| Package-level `init()` for driver/handler registration | No hidden `init()` side effects or global mutable state (`http.DefaultServeMux`, `http.DefaultClient`) | Explicit wiring in `startup.Build` keeps tests isolated and parallel-safe (ADP-22, ADP-23, BP-27) |
| Custom `json.Marshaler` on domain types | Domain types have no `json` tags or marshalers; app DTOs own wire serialization (§2, §6) | The domain must not move when a wire format does (DOM-01, ADP-02) |

## 12. Vulnerability management

The `go-vuln-*` skills run a vulnerability program for a Go repository: findings from any scanner (`govulncheck`, `osv-scanner`, `gosec`, Dependabot, secret scanners, pentests) go into one ledger. They are triaged and fixed in remediation units, and proved fixed in what is deployed. Everything below applies only once a project has such a program; the `go-vuln-onboarding` skill creates it.

**Files** (`docs/security/`, all committed)

| File | Holds |
|---|---|
| `policy.md` | scope, the shipped artifacts (binary, builder host, `GOOS`/`GOARCH`, `CGO_ENABLED`, build tags, release invocation, exposure class), owners, the SLA table, who may accept risk |
| `ledger.tsv` | one row per finding: the program's state |
| `govulncheck-ignore.toml` | optional CI ignore list for `govulncheck` post-filtering (since `govulncheck` has no native ignore flag); every entry is `{ id = "GO-…", reason = "<U-NNNN or C-NNNN>: <why>" }` |
| `units/U-NNNN.md` | one remediation unit: its findings, verdict and evidence, fix, gate result, deploy and verification |
| `cases/C-NNNN.md` | one decision that is not a fix: risk acceptance, false-positive dispute, scope change, SLA extension |
| `reports/<YYYY-MM-DD>.md` | a status report or audit evidence pack, generated from the ledger |

An optional root `osv-scanner.toml` (when `osv-scanner` is used) holds `[[IgnoredVulns]]` tables whose `reason` also cites the matching `U-NNNN` or `C-NNNN`.

**Ledger** (`ledger.tsv`): tab-separated, a header row, valid calendar dates (`YYYY-MM-DD`, review due on `review_by`, including a scheduled false-positive review), `-` for an empty field. Its 14 columns, in order: `advisory`, `aliases`, `module`, `versions`, `location`, `scanners`, `first_seen`, `status`, `justification`, `priority`, `unit`, `case`, `review_by`, `note`.

- **Key**: `advisory` + `module` + `location`. `advisory` is the Go Vulnerability Database ID (`GO-YYYY-NNNN`) when one exists, otherwise the `GHSA-`, the `CVE-` or the scanner's report ID. For code and secret hits qualify a shared rule with a stable, non-sensitive occurrence ID (`gosec:G304#id`). Preserve it across line moves. Keep OWASP, ASVS and other control labels in the note as classification only. Preserve these notes on reimport. Other IDs for the same finding go in `aliases`. Any shared primary or alias in the same module and location identifies one finding. `location` is the `go.mod` path (`go.mod`, `tools/go.mod`) for a dependency finding and the source file for a code or secret finding. Store workspace-relative paths with forward slashes and no empty, dot or parent segments. Every ignore in `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml` cites the case or unit supporting the matching ledger decision.
- **Statuses** (a closed set): `new` (no verdict yet), `affected`, `in-progress`, `fixed-pending-deploy`, `fixed`, `not-affected`, `accepted`, `false-positive`.
- **Recurrence**: when a fresh scan of the current revision reports a `fixed` finding again, reopen its row as `new` for triage. Keep `first_seen` and a reference to the previous fix. A deployment rollback with the fix still in source returns the row to `fixed-pending-deploy`.
- **Reassessment**: reopen decisions when a change to the build tags, Go toolchain version, module version, source or deployment invalidates their evidence. Review every due decision, including disputes, even when the scanner is silent. Preserve the original `first_seen`, which cannot be in the future. An ignored decision must have an existing supporting unit or case file.
- **Deployment**: a change stays `in-progress` until merge and `fixed-pending-deploy` until verified in every affected environment. Only then mark a removal, upgrade or code fix `fixed`, or a newly excluded build tag or inline mitigation `not-affected` with its evidence and review date. A scanner falling silent cannot prove deployment.
- **Justifications** for `not-affected` (CISA VEX / OpenVEX): `component_not_present`, `vulnerable_code_not_present`, `vulnerable_code_not_in_execute_path`, `vulnerable_code_cannot_be_controlled_by_adversary`, `inline_mitigations_already_exist`.
- **Priorities**: `P1` to `P4`. **IDs**: `U-NNNN` for units and `C-NNNN` for cases, numbered in order and never reused.
- **Build & tool exposure** is assessed separately from runtime exposure. Replay the exact release build (`GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags`, package path `./cmd/<app>`) on a matching builder. Compare runtime package graphs (`go list -deps ./cmd/<app>`) against test/tool graphs (`go.mod` `tool` directives, `*_test.go` imports) and standard-library toolchain advisories (`go version` / `toolchain`).
- **Own-code fixes** require release evidence tying every running binary's `vcs.revision` (`go version -m`) or image digest to the tested change and its passing regression test.
- **Outbound addresses** (VUL-36) use a conservative public-unicast policy inside `net.Dialer.Control` using `net/netip.Addr`: reject loopback, private, link-local, multicast, unspecified, CGNAT (`100.64.0.0/10`), documentation, benchmarking, reserved ranges, IPv4-mapped IPv6 (`addr.Unmap()`) and well-known NAT64 (`64:ff9b::/96`), reviewed against the IANA address registries.

**Tools**: `govulncheck ./...` (call-graph symbol reachability against `vuln.go.dev`, with `-format json` / `-format openvex` / `-show traces`) and `osv-scanner` (module inventory + `osv-scanner.toml`) are the default scanners. Any other scanner's export is input to the ledger. `go list -deps` and `go mod why -m` support release-specific presence checks; `go version -m <binary>` and `govulncheck -mode binary <binary>` verify deployed Go binaries directly (with CycloneDX/SPDX SBOMs as an alternative). Upgrade trials preserve pre-existing changes to `go.mod` and `go.sum`. The ledger checker parses TOML ignore files with Python 3.11+ `tomllib` and fails if it cannot validate them.

**Who decides**: the agent prepares decisions and people make them. Accepting a risk, setting the SLA policy, changing the scope, pushing, merging and deploying all need a person to ask for them (VUL-04, VUL-21).
