---
name: go-architecture
description: Designs a Go module blueprint in docs/architecture.md. Use only when explicitly asked for go-architecture to map requirements to apps, bounded contexts, package imports, cross-context ports, budgets and milestones. Use go-plan for changes inside existing packages.
license: MIT
disable-model-invocation: true
metadata:
  author: kenesparta
  version: "1.1.0"
---

# go-architecture

Turns what to build into the Go module shape that will build it: which app packages (`internal/<app>` + `cmd/<app>`), which bounded contexts (BCs) with which aggregates, how packages import each other, which patterns the requirements trigger, what the resource budgets are and in which order the slices land. It decides only what is Go-specific and what the conventions leave open, and it writes one document, `docs/architecture.md`, once the user agrees. The shared conventions win over this skill. In an existing module the code is the source of truth for patterns (naming, layout) and the skills are the source of truth for rules.

Use `go-system-design` for service topology, `go-infrastructure-design` for capacity and recovery, and `go-ddd` for disputed ownership. For each new crossing, distinguish runtime calls from Go imports (`go-hexagonal`). Refer public contracts to `go-api-design` and PRD milestones to `go-spec-writer`.

It sits between a system design document (stack-agnostic trade-offs, `AD-NNNN` decisions) and the `go-project` skill (the scaffold). A change within existing packages that adds no new cross-context port goes to the `go-plan` skill. The code in each layer follows `go-domain`, `go-application`, `go-adapters`, `go-security`, `go-desktop`, `go-ui` and `go-performance`, with `go-best-practices` underneath.

Examples blueprint `shop`: the `orders` (`Order`), `accounts` (`User`) and `inventory` (`StockItem`) contexts, served by `cmd/api` (`internal/api`) and `cmd/worker` (`internal/worker`).

## Rules

### Inputs and scope

- **ARC-01** Read the inputs that exist before proposing anything: the PRD (`Spec-NNNN—*.md`), the system design (`Design-NNNN—*.md`) and, for an addition, the existing module (`go.mod`, `internal/`, `cmd/`, `docs/domain/`, `AGENTS.md`). Map them instead of copying them: every FR to a context, every design module to a context, port or app, every NFR to a decision or a budget, every existing package to a constraint, citing their IDs (`FR-`, `NFR-`, `AD-`). A copied decision forks the record. [→ details](references/inputs.md#arc-01-map-the-inputs-that-exist)
- **ARC-02** Decide only the Go shape: apps, contexts, package boundaries, ports, patterns, budgets and milestones. Stack-agnostic trade-offs (service topology, consistency and availability targets, hosting, third-party providers) come from a system design `AD-` or stay open questions for system design. An input that contradicts the conventions, such as a store the Go skills don't cover, goes to the user first before anything else: no `go-*` skill would then apply to that part. [→ details](references/inputs.md#arc-02-decide-only-the-go-shape)
- **ARC-03** Propose the blueprint in chat (decisions with `BD-NNNN` IDs, the package import graph, any scaffold command, the open questions with a recommended answer each, and the file path) and write `docs/architecture.md` only once the user agrees. Contexts and the import graph cost the most to change after scaffolding: moving a type between BCs moves its ports, migrations and tests. [→ details](references/inputs.md#arc-03-agree-before-writing)

### Module shape

- **ARC-04** Add an app package (`internal/<app>` + `cmd/<app>`) only for a need the inputs state, and name that need: `api` for HTTP clients, `worker` for messages and scheduled jobs, `cli` for operators and batch runs, `desktop` for a local Wails UI (see `go-desktop`). Each app wires its own adapters to the same use cases and never imports another app package (`depguard`, `tools/checkrules`, conventions §2). A tool with no domain is one small module. An unused app still costs CI time, dependencies and a deployment path. [→ details](references/workspace-shape.md#arc-04-one-app-per-stated-need)
- **ARC-05** Draw a context around one vocabulary and cohesive invariants, and give it its aggregate roots, each with the invariants it guards (DOM-13). A word with two meanings is two models joined by an ID (DOM-24). Split where language or invariants diverge, never per table or screen: a boundary through an invariant needs two contexts and two transactions to keep it. Keep unknown invariants as open questions. Each context's section seeds its `docs/domain/<bc>.md` (PRJ-14). [→ details](references/workspace-shape.md#arc-05-contexts-follow-language-and-invariants)
- **ARC-06** Name subdomains only for business areas the inputs describe, never for technical layers, and group packages one level deep (`internal/<subdomain>/<bc>`) per PRJ-13 once there are two or more. The grouping fixes package paths, `depguard` rules and the scaffold's `<subdomain>/<bc>` (`--subdomain` in add mode) flags. [→ details](references/workspace-shape.md#arc-06-subdomains-are-business-areas)
- **ARC-07** Keep the package import graph free of context-to-context edges (`depguard`, `tools/checkrules`): apps import contexts, and contexts import only `internal/sharedkernel` and allowed pure packages (DOM-01, DOM-24). Name every cross-context need as a port the calling context owns, implemented in an app package (APP-17), or as an event when the caller needs no answer (ARC-08), and put in `internal/sharedkernel` only types two or more contexts share (conventions §2). Context edges couple changes and are costly to untangle later. [→ details](references/workspace-shape.md#arc-07-no-import-edge-between-contexts)

### Requirements

- **ARC-08** Adopt an only-when-needed pattern only with the requirement that triggers it, cited by ID or in the user's words: events and an outbox (DOM-19, ADP-31) when another context or system must react to a fact that must not be lost, a ledger (DOM-25) for an auditable balance, an audit trail (SEC-26) when someone must later answer who did what, OAuth login (SEC-25) for an external identity provider, cursor pagination (APP-16) for a list too large to count or one that changes while paged. Each adds tables, a relay or a dependency every later change pays for. [→ details](references/requirements.md#arc-08-a-pattern-needs-its-trigger)
- **ARC-09** Record resource budgets as numbers per app, each with its source (an NFR, an AD or the user) and the load, dataset or machine it holds under: p99 latency per route class, allocs/req, GC CPU %, peak RSS, release binary size, startup time. A missing number is an open question, never a guess: `go-performance` measures against these budgets (PRF-01), so a guessed number passes or fails work for no reason. [→ details](references/requirements.md#arc-09-budgets-are-numbers-with-a-source)
- **ARC-10** Take data and deployment from the conventions: Postgres via `pgx/v5` and `sqlc` with one `migrations/` directory for `api` and `worker` (conventions §6, §8), local `modernc.org/sqlite` for `desktop` (`go-desktop`), and CI, Docker and compose as `go-project` generates them (PRJ-08, PRJ-09). Record every departure as a `BD-NNNN` decision with its reason or `AD-`, and leave production hosting as an `AD-` or an open question. [→ details](references/requirements.md#arc-10-data-and-deployment-follow-the-conventions)

### Delivery

- **ARC-11** Slice the milestones vertically, starting with a walking skeleton: one thin path through every app and store in the blueprint, built by CI and run as production runs it. Each later milestone delivers an observable capability, lists its FRs (or PRD wave) and lands invariants with their aggregate (PLN-03). The skeleton surfaces wiring, toolchain, migration and deployment problems while they are cheap. [→ details](references/delivery.md#arc-11-milestones-start-with-a-walking-skeleton)
- **ARC-12** List every unknown as an open question with what it blocks and a recommended answer when there is one, and every risk with the check that retires it (a spike, a measurement, a person to ask) and the milestone it must be retired by. A decision is either made or open: a hedged decision gets implemented as a guess. [→ details](references/delivery.md#arc-12-unknowns-are-questions-and-risks-have-a-check)
- **ARC-13** Write one document, `docs/architecture.md` at the module root, in the template's shape. Decisions carry stable `BD-NNNN` IDs and are superseded, never renumbered or deleted. Every FR maps to one context, every NFR to a decision, a budget or "not applicable", and every design module to a context, port or app. Specs and plans cite decisions by ID, so an ID keeps meaning one thing. [→ details](references/document.md#arc-13-one-document-one-shape)
- **ARC-14** Give the exact `go-project` `scaffold.sh` command only when generating new packages, plus any manual steps and `go-plan` (or feature specs for PRD milestones) per milestone. For additions without generation give only the manual handoff. Run no scaffold and write no code: `go-project` creates directories and refuses existing ones (PRJ-15), and that is the user's call. [→ details](references/delivery.md#arc-14-hand-off-the-exact-commands)

## Workflow

1. **Scope the request.** A new Go module, or an addition that introduces a new context, app kind, subdomain or cross-context port, belongs here. A change confined to existing packages with no new cross-context port goes to `go-plan`, and an unresolved stack-agnostic trade-off with no Go shape yet needs system design first: say which, and stop.
2. **Read the inputs** (ARC-01). A PRD and a design doc are usually a few files: read them directly. Delegating to read-only research subagents pays when sources are large and separable (a long PRD, a design doc and a module with several BCs): give each one source and concrete questions (IDs, domain words, numbers, paths, existing ports), and ask for a compact extract rather than file dumps.
3. **Draft the blueprint** (ARC-04 to ARC-12) with a recommended answer for every open point the inputs leave, so the user corrects one message instead of answering a series of questions.
4. **Propose it in chat** (ARC-03) and wait. Apply corrections and re-propose only what changed.
5. **Write the file** (ARC-13) from [the template](assets/architecture-template.md). When `docs/architecture.md` already exists, update it in place: supersede decisions, keep their IDs, and propose only the changes.
6. **Hand off** (ARC-14): the file path, any `go-project` scaffold command, the manual steps and Milestone 1's next step. Then stop: no scaffold, no code, no commit.

## Review checklist

Before proposing:
- ARC-07: no import edge from one context to another; every cross-context need is a port owned by the caller, or an event.
- ARC-08: every adopted pattern cites its trigger.
- ARC-09, ARC-12: every budget has a number, a source and a condition; nothing is guessed.
- ARC-11: milestone 1 passes through every app and store.
- ARC-13: every FR, NFR and design module is mapped.
- ARC-14: scaffold only new packages; pass `--no-apps` on create for a domain-only module; skip generation for port-only additions.

## References

- [inputs.md](references/inputs.md): read when mapping a PRD, a system design or an existing Go module, resolving convention conflicts or proposing the blueprint in chat.
- [workspace-shape.md](references/workspace-shape.md): read when choosing apps, drawing contexts and aggregates, grouping subdomains or drawing the package import graph and cross-context ports.
- [requirements.md](references/requirements.md): read when deciding which patterns a requirement triggers, setting performance budgets, or choosing stores and deployment.
- [delivery.md](references/delivery.md): read when slicing milestones, recording risks and open questions, or building the exact `go-project` scaffold command and handoff steps.
- [document.md](references/document.md): read when writing or updating `docs/architecture.md`, assigning `BD-NNNN` IDs or verifying traceability.
- [assets/architecture-template.md](assets/architecture-template.md): the shape of `docs/architecture.md`; copy it when writing the file.
