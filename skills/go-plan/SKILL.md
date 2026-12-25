---
name: go-plan
description: Plans a change to an existing Go module without a PRD. Use only when explicitly asked for go-plan to agree on contracts, write a phased plan or implement its next phase. Use go-architecture for new modules or cross-context ports.
license: MIT
disable-model-invocation: true
metadata:
  author: kenesparta
  version: "1.1.0"
---

# go-plan

Turns a Go task without a PRD into an agreed plan file, and implements that plan one phase per request. It owns the process only. What the code should look like comes from `go-domain`, `go-application`, `go-adapters`, `go-security`, `go-desktop`, `go-ui` and `go-performance`, with `go-best-practices` underneath them. The shared conventions win over every skill, and a specific skill wins over `go-best-practices`. In an existing project, the code is the source of truth for patterns (naming, layout) and the skills are the source of truth for rules.

A Go initiative needing a PRD goes to `go-prd-writer`. For a feature backed by a PRD and an `FR-NNNN` ID, use `go-spec-writer` to agree its spec and plan, then `go-implement-feature` to implement them. A change adding a bounded context, an app kind, a subdomain or a cross-context port goes to `go-architecture` first.

## Rules

- **PLN-01** Research before planning, blind to the task. When the change spans several areas (bounded contexts, layers, adapters, migrations), give each area to a read-only subagent told where to look, never what the task is, returning paths, existing contracts and conventions rather than file dumps: a researcher who knows the goal reports what fits its guess. Findings separate patterns to follow from code not to copy (a workaround, a `TODO`, a `//nolint` excusing a bug, or a broken skill rule) with the rule each breaks, because agents copy surrounding code and the plan would spread it. For a 1–2 file change, or when subagents are unavailable, read directly and write the findings down before designing. [→ details](references/plan-format.md#pln-01-research-is-blind-to-the-task)
- **PLN-02** Agree the public contracts with the user before writing the plan: packages and files touched, interface and function signatures, error kinds and codes, migrations and test names. Omit kinds that do not change. Write no plan file until the user agrees. [→ details](references/plan-format.md#pln-02-contracts-are-agreed-before-the-plan)
- **PLN-03** Make every phase a vertical slice that leaves the whole module green (`gofmt`, `go vet`, `golangci-lint`, `tools/checkrules`, `go test -race`). Phase 1 produces something observable. An aggregate's invariants land in the same phase as the aggregate, never in a trailing validation phase. [→ details](references/plan-format.md#pln-03-phases-are-vertical-and-green)
- **PLN-04** Keep state in the plan file: the current phase is the first one with an unchecked item, and implementation ticks items as it finishes them so work resumes cleanly across sessions and agents. [→ details](references/plan-format.md#pln-04-the-plan-file-is-the-state)
- **PLN-05** Write the plan at `docs/plans/<YYYY-MM-DD>-<slug>.md` with Goal, Context (doc and code links, commands, decisions agreed with the user) and Phases (description, public contracts, checklist ending with the Go gate). [→ details](references/plan-format.md#pln-05-one-plan-file-one-shape)

**The Go gate**: `test -z "$(gofmt -l .)"`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules` and `go test -race ./...` (plus `-mod=readonly` to prevent silent `go.mod`/`go.sum` drift). When the module's `AGENTS.md` defines a check command mirroring CI, use it instead.

## Workflow

### Plan (the default)

1. Restate the goal in one sentence. If the request carries a PRD or an `FR-NNNN` ID, stop and point to its feature spec workflow instead of writing an ad-hoc plan. If it adds a bounded context, an app kind, a subdomain or a cross-context port, point to `go-architecture` first: those change the package import graph recorded in `docs/architecture.md`.
2. Choose the research areas: affected bounded contexts (`internal/<bc>/domain`, `internal/<bc>/application`), their ports, adapters in `internal/{api,worker,cli,desktop}` and `cmd/*`, `migrations/`, `docs/domain/<bc>.md`, `docs/architecture.md` when present, and the module's `AGENTS.md`.
3. Research those areas (PLN-01): delegate when they are several and separable, or read directly when the change is small. Collect paths, signatures and conventions; list separately any existing code that violates a skill rule.
4. Propose the contracts in chat (PLN-02), with any open questions. Wait for the user's agreement or corrections.
5. Slice the work into vertical phases (PLN-03). A phase that changes an invariant, an event or a consumer also updates `docs/domain/<bc>.md`.
6. Write the plan file (PLN-05), every phase checklist ending with the Go gate. Report its path and stop. Implement nothing unless asked.

### Implement the next phase (only when asked)

1. Read the plan. The current phase is the first with an unchecked item (PLN-04). Read only the docs and code its Context and contracts point to.
2. Implement that phase alone, following the layer skills. Tick each completed code-and-test task individually. Keep completed ticks when a later check fails. Leave the gate unticked until it passes.
3. If an agreed contract must change, stop, agree the change with the user, and update the plan's contracts before continuing.
4. Run the Go gate across the whole module and fix until it passes, then tick the gate item. A fix that would change an agreed contract, weaken a test or assertion, or add a `//nolint` excuse goes back to the user as in step 3.
5. Report what changed, the gate result and the next phase, then stop. Never commit unless the user asks; the project's commit conventions apply.

## References

- [plan-format.md](references/plan-format.md): read when writing research prompts, proposing Go contracts, slicing phases, or writing or resuming a plan file. Holds a Bad and a Good example per rule, the plan template and pitfalls.
