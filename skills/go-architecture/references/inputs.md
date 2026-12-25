# Inputs and proposal

What the blueprint takes from a PRD, a system design and an existing Go module, which decisions it leaves outside Go architecture, and how the blueprint is proposed before anything is written. Every example blueprints `shop` from `docs/plans/Spec-0001—Shop.md` and `docs/plans/Design-0001—Shop.md`.

Contents:

1. [ARC-01 Map the inputs that exist](#arc-01-map-the-inputs-that-exist)
2. [ARC-02 Decide only the Go shape](#arc-02-decide-only-the-go-shape)
3. [ARC-03 Agree before writing](#arc-03-agree-before-writing)
4. [Pitfalls](#pitfalls)

---

## ARC-01 Map the inputs that exist

Each input already holds decisions with stable IDs. The blueprint points at them and maps them onto Go packages, so a later change to an FR or an AD has one place to land. Any of the three may be missing: with no PRD the user's words are the requirements, with no design doc stack-agnostic questions stay open (ARC-02), and with no existing module there are no existing package constraints.

| Input | What to read | Where it lands |
|---|---|---|
| PRD: user stories, functional requirements, glossary | capabilities, who acts, domain words | apps (who calls), contexts and their vocabulary, the FR → context map |
| PRD: non-functional requirements | numbers and qualities | budgets (ARC-09), triggered patterns (ARC-08), open questions |
| PRD: dependency graph, foundational features, execution waves | build order | milestones (ARC-11) |
| PRD: out of scope | exclusions | the Scope section; patterns not adopted |
| Design: stack | runtime, frameworks, store | checked against the conventions (ARC-02, ARC-10) |
| Design: module breakdown | modules and the FRs each hosts | the module → context, port or app map |
| Design: data, cross-cutting concerns, deployment | stores, auth approach, observability, hosting | cited by `AD-` in the decisions; code follows `go-adapters` and `go-security` |
| Design: NFR compliance map, decision log | `AD-NNNN` IDs | the Source column of each decision |
| Module: `go.mod`, `internal/`, `cmd/`, `docs/domain/`, `AGENTS.md` | existing contexts, roots, apps, ports, grouping | constraints, with source "module" |

For an addition, the module's layout and package names stand: the blueprint adds to them. Renaming or regrouping existing packages is a separate request.

**Reading or delegating.** A PRD and a design doc are a few files, and reading them directly keeps the details in view. Read-only research subagents pay when sources are large and separable (a long PRD, a design doc and a module with many BCs): one per source, each told which questions to answer (IDs, domain words, numbers, existing ports and paths) and asked for a compact extract, never file dumps. The mapping itself stays with the agent writing the blueprint.

**Bad**: the inputs copied and re-argued, with nothing mapped.

```text
Stack: Go with net/http and Postgres. A modular monolith fits best because
microservices add operational cost.
NFRs: NFR-0001 secure by default; NFR-0003 placing an order feels instant.
Modules: ordering, accounts.
```

**Good**: every module, FR and NFR mapped, and the design's decisions cited.

```text
Inputs: docs/plans/Spec-0001—Shop.md (7 FRs, 2 NFRs), docs/plans/Design-0001—Shop.md
Design module → context: Ordering → orders · Customer accounts → accounts ·
                         Catalog → read through orders' Catalog port (BD-0004)
FR → context:            FR-0001..FR-0004, FR-0007 → orders · FR-0005, FR-0006 → accounts
NFR → blueprint:         NFR-0001 → AD-0005, go-security · NFR-0003 → budget, open (no number)
Taken as given:          AD-0002 modular monolith → one Go module · AD-0004 Postgres
```

## ARC-02 Decide only the Go shape

System design owns the trade-offs that hold for any stack: service topology across deployables, consistency, availability and recovery targets, hosting and third-party providers. With a design doc, the blueprint cites its `AD-` and maps it. Without one, such a question stays open for system design: deciding it here leaves it without the trade-off analysis it needs.

What the blueprint decides is what a Go module needs and the conventions leave open: the app packages (`internal/<app>` + `cmd/<app>`), the contexts and aggregate roots, the package import graph and its cross-context ports, the patterns a requirement triggers, the budgets and the milestones.

An input that contradicts the conventions comes first in the proposal, as a question, because the `go-*` skills then do not cover that part: a store other than Postgres for services (the persistence rules assume `pgx/v5` and `sqlc`), one BC importing another BC directly (DOM-24 and APP-17 forbid that edge), or events published directly from a use case alongside an outbox (conventions §4 and §6 settle on the outbox alone).

**Bad**: stack-agnostic decisions redone, and a convention conflict accepted silently.

```text
BD-0001 Architecture style: modular monolith (simpler than microservices)
BD-0002 Availability: 99.95 % with a hot standby
BD-0003 Store: MongoDB, as AD-0004 says
```

**Good**: the conflict raised first, given decisions cited, open trade-off named.

```text
Before anything else: AD-0004 chooses MongoDB. The go-* skills cover Postgres
with pgx/v5 and sqlc only, so persistence would have no skill behind it.
Supersede AD-0004 with Postgres in the design doc, or keep it and plan
persistence without a Go persistence skill?
Taken as given: AD-0002 modular monolith → one Go module, one internal/<bc> tree per context.
Open (system design): the availability target; the PRD names none.
```

## ARC-03 Agree before writing

Contexts, aggregate roots and the package import graph are the decisions that cost most to undo once packages exist, so the user sees them before anything is written. The proposal is the blueprint in compact form: the apps, the contexts with their roots and key invariants, the package import graph with its ports, the adopted patterns with their triggers, the budgets, the milestones, the decisions with their `BD-NNNN` IDs, any scaffold command, the open questions with a recommended answer each, and the path the file will go to. It ends by asking for agreement.

Reading the inputs needs no agreement. Writing `docs/architecture.md`, creating a directory or running anything that changes disk waits for agreement. A correction is applied and only the changed parts are proposed again. Updating an existing blueprint proposes just the decisions added or superseded.

**Bad**: the file written straight away, or the blueprint dribbled out across a series of questions.

```text
I'll start with the apps. Should there be a worker? (then: a CLI? then: how
many contexts? …) … Writing docs/architecture.md now.
```

**Good**: one compact proposal with recommendations, then a question.

```text
Blueprint for shop (inputs: docs/plans/Spec-0001—Shop.md, docs/plans/Design-0001—Shop.md)
Apps: api (cmd/api + internal/api, FR-0001..0006), worker (cmd/worker + internal/worker, FR-0007)
Contexts: orders (Order), accounts (User), inventory (StockItem), flat internal/<bc>
Graph: apps → contexts → internal/sharedkernel; orders' Catalog port in internal/api;
       inventory reacts to OrderPlaced through the outbox (BD-0006, FR-0008)
Patterns: outbox (FR-0008), ledger (NFR-0004); not adopted: audit trail, cursors
Budgets: api p99 POST /orders ≤ 150 ms at 50 req/s (NFR-0003)
Milestone 1: place an order and confirm it as staff via cmd/api, then ship via cmd/worker
Scaffold: scripts/scaffold.sh --create ~/code/shop --module example.com/shop --bc orders:Order --bc accounts:User --bc inventory:StockItem --app api --app worker
Open: 1. may staff cancel a confirmed order? (recommended: yes)
Agree, or tell me what to change. Once you agree I write docs/architecture.md,
next to the PRD.
```

## Pitfalls

- The NFR table restated in the blueprint instead of cited by ID, so the two drift apart. Breaks ARC-01.
- A design module (Catalog) that maps to no context, port or app. Breaks ARC-01.
- An addition that renames `internal/accounts` or regroups existing packages along the way. Breaks ARC-01.
- An availability target or hosting provider chosen in the blueprint when no design doc exists. Breaks ARC-02.
- A design doc's store accepted silently even though the Go skills do not cover it, surfacing only when writing the first repository. Breaks ARC-02.
- Writing `docs/architecture.md` or running `scaffold.sh` before the user agrees to the proposal. Breaks ARC-03.
