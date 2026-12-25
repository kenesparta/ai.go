# <Project>: module blueprint

> Agreed with the user on <YYYY-MM-DD>. Inputs: <PRD path, or "none">; <design doc path, or "none">; <"new module", or the module it extends>. Decisions carry stable `BD-NNNN` IDs: a changed decision gets a new ID and the old one is marked superseded, never renumbered or deleted. Open points are in §10. Read this before adding a context, an app, a cross-context port or an only-when-needed pattern.

## 1. Scope

<One paragraph: what the Go module builds and for whom, citing the PRD.>

Out of scope: <the PRD's out-of-scope items, or what the user excluded>.

## 2. Apps

| App | Packages | Need | Started by | Decision |
|---|---|---|---|---|
| `api` | `cmd/api`, `internal/api` | <FR IDs, or the user's words> | <the clients> | BD-0001 |

<One line per app kind not adopted, with the reason.>

## 3. Bounded contexts

| Context | Subdomain | Aggregate roots | FRs | Decision |
|---|---|---|---|---|
| `<bc>` | <area, or "—" when flat> | `<Root>` | <FR IDs> | BD-0002 |

### <bc>

Seeds `docs/domain/<bc>.md`.

| Term | Meaning |
|---|---|
| <word> | <its one meaning in this context> |

- **<Root>**: identity `<Root>ID`. Invariants: <one per line, as the inputs state them>. Lifecycle: <states, and the step that moves between each pair>.
- Open: <invariants or states the inputs leave unknown, each also in §10>.

## 4. Package import graph

```text
cmd/<app> → internal/<app> → internal/<bc>/application → internal/<bc>/domain
```

<Add each actual import of `internal/sharedkernel` only when two or more contexts share types. Keep app packages independent and keep BCs free of edges to other BCs.>

| Need | Mechanism | Owned by | Implemented in | Decision |
|---|---|---|---|---|
| <what one context needs from another> | <port `Interface.Method`, an event, or its own model> | <calling context> | `internal/<app>` | BD-NNNN |

`internal/sharedkernel`: <the types two or more contexts share, or "none yet: one context">.

For each critical flow, separate the runtime call path from the imports above.

| Driver and actor | Use case | External effect and authority | Commit boundary | Failure or replay test |
|---|---|---|---|---|
| <entry point and permission> | <Go method> | <port, adapter and owner> | <guarded write or durable handoff> | <observable result> |

## 5. Patterns

| Pattern | Trigger | Rule | Decision |
|---|---|---|---|
| <events and outbox, ledger, audit trail, OAuth, cursor pagination> | <the requirement, by ID or quoted> | <rule IDs> | BD-NNNN |

Not adopted: <each pattern the inputs mention without its trigger, and the trigger that is missing>.

## 6. Data and deployment

| Concern | Choice | Source |
|---|---|---|
| <Store for each selected app> | <Postgres via `pgx/v5` and `sqlc` (`migrations/`) for services, local `modernc.org/sqlite` for desktop> | conventions |
| CI | GitHub Actions: `gofmt`, `go vet`, `golangci-lint`, `tools/checkrules`, `go test -race`, `govulncheck` | conventions (PRJ-08) |
| <Containers only for `api` or `worker`> | multi-stage Dockerfile (`CGO_ENABLED=0 -trimpath` → `distroless/static:nonroot`), compose for local Postgres | conventions (PRJ-09) |
| Production hosting | <AD-NNNN, or "open: §10"> | <design doc, or —> |

<Each departure from these defaults, with its decision ID.>

## 7. Budgets

| App | Metric | Budget | Holds under | Source |
|---|---|---|---|---|
| <app> | <p99 of a route class, allocs/req, GC CPU %, peak RSS, binary size, startup time> | <number and unit> | <load, dataset or machine> | <NFR, AD or the user> |

## 8. Milestones

| # | Observable outcome | FRs | Apps | Next step |
|---|---|---|---|---|
| 1 | Walking skeleton: <one thin path through every app and store, built by CI and run as production runs it> | <FR IDs> | <every app> | <feature spec for FR-NNNN, or `go-plan`> |

## 9. Traceability

Only with a PRD or a design doc.

| Input ID | Lands in |
|---|---|
| FR-NNNN | <context>; <apps that expose it> |
| NFR-NNNN | <BD-NNNN, a budget row, or "not applicable: reason"> |
| <design module> | <context, port or app> |
| AD-NNNN | <BD-NNNN that applies it, or "taken as given"> |

## 10. Risks and open questions

| # | Question or risk | Blocks | Recommended answer, or the check that retires it | Retire by |
|---|---|---|---|---|

## 11. Decisions

| ID | Decision | Choice | Why | Source | Status |
|---|---|---|---|---|---|
| BD-0001 | <what was decided> | <the choice> | <trigger or reason> | <FR, NFR, AD, module or the user> | Agreed |

## 12. Next steps

1. <Give the exact `go-project` `scaffold.sh` command for new packages (`--create <dir> --module <path> --bc ... --app ...`, or `--no-apps` for a domain-only module; `--add-bc` / `--add-app` for an existing module). Skip generation if only a cross-context port is new.>
2. <New module only> Move this file and any PRD and design doc into the module's `docs/`.
3. Fill new `docs/domain/<bc>.md` files from §3 and preserve existing docs when adding to a module.
4. Add this file to the docs map in `AGENTS.md`.
5. <Desktop app, when there is one: `go-desktop`.>
6. Milestone 1: <its next step>.
