---
name: go-domain
description: Models Go domain invariants. Use when implementing or reviewing aggregates, entities, value objects, typed IDs, domain events, state transitions or FromPersistence in internal domain packages. Use go-application for use cases and ports.
license: MIT
metadata:
  author: kenesparta
  version: "1.1.0"
---

# Go domain layer

Rules for `internal/<bc>/domain` and `internal/sharedkernel`: value objects (VOs), typed IDs, closed-set enums, entities, aggregates, aggregate errors, domain services, and events and ledgers when a requirement calls for them. Precedence: the shared conventions win over this skill, and this skill wins over `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

Use `go-ddd` to resolve vocabulary, ownership or consistency boundaries before implementing the agreed model.

Examples use the `orders`, `accounts` and `inventory` bounded contexts: `Order`, `OrderLine`, `Money`, `OrderError`, `User`, `Email`, `StockItem`.

## Workflow

1. Read the bounded context's domain-model doc (`docs/domain/<bc>.md`) before changing its domain: vocabulary, invariants, events and consumers. If it does not exist, ask before inventing invariants.
2. Implement or update the domain types and unit tests (fixed `now`, exact error kinds via `errors.Is`/`errors.As`, every `(state × transition)` pair, fuzz targets for parsers). When a change adds a column or reaches HTTP/IPC, follow `go-adapters` for a new migration (never edit an applied one, ADP-18), row mapping and DTOs.
3. Update `docs/domain/<bc>.md` whenever an invariant, state, event or domain term changes.

## Rules

`golangci-lint` (`depguard`, `exhaustive`, `gosec`) and `go run ./tools/checkrules` enforce DOM-01 (pure imports, no `application` import, no `json:`/`db:` tags), DOM-08 (exhaustive status switches), DOM-12 (no `time.Now()` inside `domain/`), DOM-19 (no `json` tags on events), DOM-21 (state-machine tests for ≥3-state `*Status` types) and DOM-24 (no BC-to-BC imports).

### Boundaries

- **DOM-01** Depend only on pure stdlib packages and allowed pure domain packages (conventions §2): no `encoding/json` or `db` struct tags, `net/http`, `database/sql`, `pgx`, `log/slog` logging, `os` or `unsafe`, and never import `application` (`depguard`, `tools/checkrules`). [→ details](references/boundaries.md#dom-01-domain-depends-only-on-pure-packages)
- **DOM-24** Never import another bounded context package (`depguard`, `tools/checkrules`). Model foreign concepts locally (`CustomerID sharedkernel.UserID`, orders' own `DeliveryAddress`). [→ details](references/boundaries.md#dom-24-a-bounded-context-never-imports-another-bounded-context)
- **DOM-13** Reference other aggregates by ID. One aggregate is one consistency boundary. [→ details](references/boundaries.md#dom-13-reference-other-aggregates-by-id)
- **DOM-14** Compute derived values on read; store them only when a measurement justifies it. Stored copies drift. [→ details](references/boundaries.md#dom-14-compute-derived-values-on-read)
- **DOM-17** Snapshot data inside the aggregate when it becomes immutable (placed, invoiced, priced), and reject later edits to the snapshot. One field never holds two shapes. [→ details](references/boundaries.md#dom-17-snapshot-data-when-it-becomes-immutable)
- **DOM-18** Name types for what they hold (`PasswordHash` vs `PlainPassword`), and encode a shared concept once (`Money`). Mix-ups fail to compile. [→ details](references/boundaries.md#dom-18-name-types-for-what-they-hold)

### Value objects, IDs and closed sets

- **DOM-02** Make a VO a struct with unexported field(s), `IsZero() bool`, and validating constructors (`Parse<VO>` / `New<VO>`) returning `ValidationError`. Reject zero VOs wherever a value is required. [→ details](references/value-objects.md#dom-02-value-objects-validate-in-constructors-and-reject-zero-values)
- **DOM-03** Normalize in the VO constructor (trim, case, canonical form), so equal values compare equal with `==` and lookups see one spelling. [→ details](references/value-objects.md#dom-03-constructors-normalize-to-canonical-form)
- **DOM-04** Enforce structural invariants only in VO constructors. Policy rules that may tighten belong on the creation path, and tightening a structural rule requires a data migration. [→ details](references/value-objects.md#dom-04-constructors-enforce-structural-invariants-only)
- **DOM-05** Validate UTF-8 in character allow-lists, use Unicode classes (`unicode.IsLetter`, `\p{L}`), and reject control and bidi formatting runes. [→ details](references/value-objects.md#dom-05-character-rules-validate-utf-8-and-reject-control-and-bidi-runes)
- **DOM-06** Make money, points, counters, quantities and capacities integer value types with overflow-checked arithmetic returning `error`. A float, if unavoidable, rejects `math.IsNaN` and `math.IsInf`. [→ details](references/value-objects.md#dom-06-amounts-and-counts-use-integer-types-with-overflow-checks)
- **DOM-07** Give each aggregate one named ID struct wrapping an unexported UUIDv7, with `New<Agg>ID()`, `Parse<Agg>ID(string)`, `<Agg>IDFromUUID` and `IsZero()`. Zero IDs are invalid and never auto-generate a fresh ID. [→ details](references/value-objects.md#dom-07-one-named-id-struct-per-aggregate)
- **DOM-08** Model a closed set as a typed string constant with `Parse*` and `IsValid()`, switched exhaustively (`exhaustive`); never compare raw strings. Status types stay flat; state-specific data (`shippedAt *time.Time`) is checked in `FromPersistence`. [→ details](references/value-objects.md#dom-08-closed-sets-are-typed-constants-switched-exhaustively)

### Entities and aggregates

- **DOM-09** Keep entity fields unexported, read them through getters without `Get`, and add no setters. State changes are pointer-receiver domain verbs returning `error` that reject invalid source states. [→ details](references/entities.md#dom-09-unexported-fields-getters-and-pointer-receiver-verbs)
- **DOM-10** Create through named domain verbs (`PlaceOrder`) and rehydrate through `<Agg>FromPersistence`, which checks cross-field structural invariants only and returns `Corrupt` on broken rows. There is no third way in. [→ details](references/entities.md#dom-10-create-with-domain-verbs-and-rehydrate-with-frompersistence)
- **DOM-11** Keep every cross-field invariant in the aggregate (a factory or transition), never in adapters or callers. [→ details](references/entities.md#dom-11-cross-field-invariants-live-in-the-aggregate)
- **DOM-12** Take `now` (`time.Time`, normalized UTC) and new IDs as parameters; domain logic never calls `time.Now()`, `rand.*` or `New<Agg>ID()` (`tools/checkrules`). [→ details](references/entities.md#dom-12-clock-and-new-ids-are-parameters)
- **DOM-22** Expose children only via defensive copies (`slices.Clone`) or read-only lookups. Changes go through the root by child key, and the root restores collection invariants on every change. [→ details](references/entities.md#dom-22-children-change-only-through-the-aggregate-root)
- **DOM-23** Return an error for an invalid operation, never a silent no-op, coercion or fallback. A transition to the current state returns `Err<Agg>InvalidTransition`, except in message-driven steps (APP-20). [→ details](references/entities.md#dom-23-invalid-operations-return-errors-never-silent-no-ops)

### Lifecycles

- **DOM-20** Give a lifecycle one exported method per business step (`Confirm`, `Ship`, `Cancel`), each taking that step's data, and one unexported `advanceTo` owning the sequence. No exported `SetStatus` or generic `Advance(status)`. [→ details](references/lifecycles.md#dom-20-one-exported-method-per-step-and-one-unexported-advanceto)
- **DOM-21** Leave the aggregate unchanged on a rejected call: check everything before the first mutation. Table-test every `(state × transition)` pair asserting exact error kind, unchanged aggregate and zero new events (`tools/checkrules`). [→ details](references/lifecycles.md#dom-21-a-rejected-call-leaves-the-aggregate-unchanged)

### Errors

- **DOM-15** Use one typed `*<Agg>Error` with `Kind` enum, `Code()`, `Unwrap()` and `Is(error)` per aggregate, and one shared `ValidationError` whose `Field` and `Reason` are static codes that never hold rejected input. [→ details](references/errors.md#dom-15-one-typed-aggregate-error-with-kind-and-stable-code)

### Domain services

- **DOM-16** Write a rule spanning entities as a pure, synchronous, deterministic function (or stateless struct) in `domain/` returning `error` that enforces cardinality and dedupe and rejects unknown keys. [→ details](references/domain-services.md#dom-16-cross-entity-rules-are-pure-deterministic-functions)

### Only when needed

- **DOM-19** Add domain events only for a real consumer: one sealed interface per aggregate (`OrderEvent`), recorded by transitions and drained once with `TakeEvents()`. `FromPersistence` never records events, entities hold no callbacks, and events carry no `json` tags (`tools/checkrules`). [→ details](references/events.md#dom-19-sealed-domain-events-drained-once-with-takeevents)
- **DOM-25** Keep an auditable balance as an append-only ledger of movements plus snapshots, folded by a pure function `Balance(snapshot, movements)`. Record the last included append position with the snapshot and append debits only on guarded writes (ADP-11). [→ details](references/ledger.md#dom-25-auditable-balances-use-an-append-only-ledger-and-pure-fold)

## Review checklist

- Boundaries and ownership: DOM-01, DOM-24, DOM-13, DOM-14, DOM-17, DOM-18
- VOs, IDs and closed sets: DOM-02, DOM-03, DOM-04, DOM-05, DOM-06, DOM-07, DOM-08
- Entities and invariants: DOM-09, DOM-10, DOM-11, DOM-12, DOM-22, DOM-23
- Lifecycles: DOM-20, DOM-21 (full transition matrix plus reference-model test)
- Errors and services: DOM-15 (`Code()` exhaustive), DOM-16
- Only when needed: DOM-19, DOM-25

## References

- [boundaries.md](references/boundaries.md): read when checking domain imports, cross-context references, derived values, snapshots or distinct secret types.
- [value-objects.md](references/value-objects.md): read when writing or reviewing VOs, IDs, Unicode checks, checked math or closed-set enums.
- [entities.md](references/entities.md): read when designing entities, aggregate roots, `FromPersistence`, injected time/IDs or child collections.
- [lifecycles.md](references/lifecycles.md): read when adding states, step methods, `advanceTo` or transition matrix tests.
- [errors.md](references/errors.md): read when designing `*<Agg>Error`, `Kind` constants, `Code()` mappings or `ValidationError`.
- [domain-services.md](references/domain-services.md): read when a rule spans multiple entities or requires widened arithmetic.
- [events.md](references/events.md): read when a consumer reacts to aggregate facts via an outbox or audit trail.
- [ledger.md](references/ledger.md): read when a balance (stock, points) must be auditable.
