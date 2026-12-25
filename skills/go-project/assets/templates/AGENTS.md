# AGENTS.md

`{{project}}` (`{{module}}`) is a Go module with a DDD/hexagonal layout. Read only what the task needs; the docs map says when to read what.

## Commands

| Command | What it does |
|---|---|
| `test -z "$(gofmt -l .)"` | Verify all Go files follow `gofmt` default formatting. |
| `go vet -mod=readonly ./...` | Standard static checks with read-only module graph. |
| `golangci-lint run` | Full lint baseline (`.golangci.yml`: `gosec`, `depguard`, `forbidigo`, `exhaustive`, `errorlint`, `bodyclose`, `noctx`, `nolintlint`). |
| `go run -mod=readonly ./tools/checkrules` | Fast deterministic module checks: BC/app isolation, layout and markdown allowlist, comments, AST boundaries, SQL/migrations, secret scan. Pass `--base <git-ref>` to protect applied migrations (ADP-18). |
| `go test -mod=readonly -race ./...` | Unit and integration tests with the race detector enabled. |
| `govulncheck ./...` | Reachability-aware Go vulnerability scan. |
{{extra_commands}}

## Layout

```
{{layout}}
```

## Docs map

| Read | When |
|---|---|
{{domain_docs}}
| `docs/architecture.md` (when present) | Before adding a bounded context, an app, a cross-context port or an only-when-needed pattern |
| `.golangci.yml` | Before silencing a lint or adding a dependency |
| `tools/checkrules/main.go` | Before extending a deterministic rule or markdown/import allowlist |
| `.github/workflows/ci.yml` | When CI fails but local checks pass |

## Rules

- Domain and use-case code lives under `internal/<bc>/domain` and `internal/<bc>/application`, with consumer-owned ports in `internal/<bc>/application/ports.go`. Adapters and wiring live under `internal/<app>` with thin entrypoints in `cmd/<app>/main.go`. A bounded context never imports another bounded context (DOM-24), an app package, or infrastructure packages (`net/http`, `encoding/json`, `database/sql`, `pgx`, `cobra`, `wails`).
- Follow the `go-*` skills: `go-domain` (entities, value objects, aggregates), `go-application` (use cases, ports), `go-adapters` (HTTP, Postgres `pgx`/`sqlc`, workers, CLI, config), `go-security` (auth, secrets, review), `go-performance` (budgets, allocations, profiling), `go-desktop` (Wails desktop apps), `go-ui` (generated wire bindings and UI), `go-best-practices` (any Go), and `go-vuln-onboarding` (vulnerability ledger and policy). Invoke `go-architecture` explicitly for a blueprint and `go-plan` for scoped changes without a PRD. In this repo the code is the source of truth for patterns (naming, layout) and the skills are the source of truth for rules.
- Use `go-ddd` for business ownership, `go-hexagonal` for import direction and adapter contracts, `go-design-patterns` for alternatives in Go and `go-api-design` for public contracts.
- For PRD work use `go-prd-writer`, `go-system-design`, `go-spec-writer` and `go-implement-feature`. Use `go-infrastructure-design` for capacity and recovery, and `go-github-workflow` for repository protection and releases.
- Read a bounded context's `docs/domain/<bc>.md` before changing its domain, and update it in the same change.
- Add a package only when it has code. Create `internal/sharedkernel` only when two or more bounded contexts share a type. Avoid grab-bag names (`utils`, `helpers`, `common`, `types`, `misc`, `pkg/`, BP-16).
- `go.sum` is committed and verified via `GOSUMDB`. CI runs with `-mod=readonly`.
- Silence a lint only with `//nolint:<linter> // <reason>`, never a bare `//nolint`.
- Keep `.md` files inside the allowlist enforced by `tools/checkrules` (`README.md`, `AGENTS.md`, `CLAUDE.md`, `CHANGELOG.md`, `.github/pull_request_template.md`, `docs/architecture.md`, `docs/domain/<bc>.md`, `docs/plans/**/*.md`, `docs/security/policy.md`, `docs/security/{units,cases,reports}/*.md`, `.agents/skills/`, PRJ-10).
- Never edit, rename or delete an applied migration under `migrations/` or `cmd/desktop/migrations/` (ADP-18); add a new SQL file instead.

## Corrections

When the same mistake comes up a second time, or the user asks to keep it out, make it a check before writing it here: a `go vet` or `.golangci.yml` rule, a `depguard`/`forbidigo` ban whose message names the fix, a check in `tools/checkrules/main.go`, or a test. A check holds in every session; a prose line holds only when an agent reads it. Record here only what no check can express: one entry stating the current rule and its reason, with the faulty attempt as **Bad** and the fix as **Good**. A one-off slip stays out, because every entry binds every later session. Delete an entry once a check or skill rule covers it, or the code it describes is gone.

<!-- ### <topic>
**Bad:** <what the agent wrote>
**Good:** <what the user asked for instead> -->
