---
name: go-project
description: Scaffolds Go modules with DDD and hexagonal layout. Use only when explicitly asked for go-project to create a Go module or add a bounded context or app. Generates go.mod toolchain pins, golangci-lint config, checkrules, CI, Docker and agent docs.
license: MIT
disable-model-invocation: true
metadata:
  author: kenesparta
  version: "1.1.0"
---

# Go project scaffolding

Generates the Go module layout and tooling baseline that the other `go-*` skills assume: bounded-context (BC) packages under `internal/`, app packages under `internal/<app>` paired with thin entrypoints under `cmd/<app>/main.go`, and the files CI and agents need. `scripts/scaffold.sh` performs the deterministic generation; the agent gathers inputs, runs the script, runs the Go gate and reports.

Precedence: the shared conventions win over this skill. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## Rules

### Module and toolchain

- **PRJ-01** Generate a single Go module (`go.mod`) with `internal/`, `cmd/`, `tools/checkrules/`, `migrations/` (when needed) and `docs/`. Reject Go keywords, reserved/grab-bag names (BP-16), duplicate BCs, duplicate aggregates and colliding error names before writing any file.
- **PRJ-02** Pin both the `go` language directive and the exact `toolchain` version reported by `go version` at creation in `go.mod`, keeping local and CI toolchains aligned.
- **PRJ-03** Generate `.golangci.yml` (`version: "2"`) per conventions §9: `govet`, `errcheck`, `staticcheck`, `errorlint`, `exhaustive`, `bodyclose`, `noctx`, `gosec`, `depguard`, `forbidigo` (with fix-naming reasons for `os.Exit`, `os.Chdir`/`os.Getwd`, `http.Get`/`http.DefaultClient`, `fmt.Print*` and `time.Sleep`), `nolintlint`, `gocritic`, `misspell`, `revive`, `rowserrcheck` and `sqlclosecheck`. Formatting uses `gofmt` defaults only.
- **PRJ-04** Commit `go.sum`, keep `GOSUMDB` enabled (`sum.golang.org`), and run CI checks with `-mod=readonly`.
- **PRJ-05** Include the supply-chain and vulnerability baseline: `govulncheck ./...` and `gosec` in CI, `depguard` banning deprecated (`io/ioutil`, `github.com/pkg/errors`), mocking (`go.uber.org/mock`, `testify/mock`) and `unsafe` (VUL-40) packages, ready for `go-vuln-onboarding` (`osv-scanner.toml` when adopted).
- **PRJ-13** With two or more subdomains, group BC trees one level deep (`internal/<subdomain>/<bc>/{domain,application}`) and generate matching `depguard` isolation rules and `tools/checkrules` coverage.

### Bounded contexts and apps

- **PRJ-06** Keep BC packages (`internal/<bc>/domain` and `internal/<bc>/application`) free of infrastructure imports (`net/http`, `encoding/json`, `database/sql`, `pgx`, `cobra`, `wails`, `unsafe`), enforced by `depguard` and `tools/checkrules` (DOM-01, DOM-24, APP-17). Check shared kernel dependencies and infrastructure subpackages too (HEX-01, `go-hexagonal`).
- **PRJ-07** Create no empty packages: add a BC or app package only when requested and give each compiling starter code plus tests. Create `internal/sharedkernel` only when two or more BCs exist.
- **PRJ-11** Offer four app types, each split into an `internal/<app>` library plus a thin `cmd/<app>/main.go`: `api` (`net/http` + `pgx/v5` + `sqlc` + `migrations/`), `worker` (bounded graceful runner), `cli` (Cobra-ready `Run` library returning `error`), and `desktop` (Wails-ready `internal/desktop` with zero Wails imports, DSK-01, plus `cmd/desktop/migrations/`). Apps never import one another (ARC-04).
- **PRJ-14** Generate `docs/domain/<bc>.md` for every BC from `assets/templates/domain-doc.md`: vocabulary, aggregates (identity, invariants, lifecycle), events and consumers, and use-case pre- and postconditions (`tools/checkrules`).

### Delivery and verification

- **PRJ-08** Generate `.github/workflows/ci.yml` with actions pinned to full commits, read-only permissions, pull request and merge group triggers, and concurrency control. Run `gofmt -l`, `go vet -mod=readonly ./...`, `golangci-lint run`, `go run -mod=readonly ./tools/checkrules`, an applied-migrations PR check protecting both `migrations/` and `cmd/desktop/migrations/` (ADP-18), `go test -mod=readonly -race ./...`, `govulncheck ./...`, frontend binding drift + `npm ci` checks when present (UI-01), and a weekly schedule running a fuzz smoke pass and `govulncheck`.
- **PRJ-09** Generate a multi-stage `Dockerfile` (`golang` builder with `CGO_ENABLED=0 -trimpath` → non-root `distroless/static-debian12:nonroot`, no baked secrets) with `.dockerignore`, plus `compose.yml` (pinned image, named volume, ports bound to `127.0.0.1`, password from gitignored `.env`) when `api` or `worker` is present.
- **PRJ-10** Generate `AGENTS.md` (commands, layout, key rules naming the `go-*` skills, docs map, the markdown allowlist enforced by `tools/checkrules`, and a check-first corrections rule turning recurring mistakes into linters, `depguard`/`forbidigo` bans, `tools/checkrules` checks or tests before adding prose), `CLAUDE.md` importing `@AGENTS.md`, and `tools/checkrules/` (including VUL-35 `--end-of-options` test).
- **PRJ-12** Before reporting done, run the full Go gate in the generated module: `test -z "$(gofmt -l .)"`, `go vet ./...`, `go run ./tools/checkrules`, `go test -race ./...`, and `golangci-lint run` when installed.
- **PRJ-15** Ask one question covering all missing inputs instead of inferring a mode. Refuse when the create target or an added BC/app already exists, and never overwrite an existing file.

Use `go-github-workflow` for branch protection, tag policy and publication after the generated checks have run.

## Workflow

1. **Gather inputs.** Needed: module path (`example.com/shop`), target directory, each BC (`orders`, or `subdomain/bc` when two or more subdomains exist, with optional `:<Aggregate>` suffix), and apps (`api`, `worker`, `cli`, `desktop`, or `--no-apps` for a domain-only module). Ask for everything missing in **one** question with proposed defaults (PRJ-15). For a standalone tool with no domain, create one flat `go.mod` (`cmd/<app>/main.go` + `internal/`), copy `.golangci.yml`, `ci.yml` and `.gitignore` from `assets/templates/`, and apply only `go-best-practices`.
2. **Check the target.** Creating: the target directory must not exist. If it exists, stop and ask for a new directory or whether to add a BC/app to the existing module. Never delete or overwrite it.
3. **Run the generator.** Resolve `scripts/scaffold.sh` relative to this skill's `SKILL.md` and inspect `scripts/scaffold.sh --help` when unsure of a flag.

   ```bash
   scripts/scaffold.sh --create ~/code/shop --module example.com/shop --bc orders --app api --app cli
   scripts/scaffold.sh --create ~/code/commerce --module example.com/commerce \
     --bc sales/orders --bc identity/accounts --app api --app worker --app desktop
   scripts/scaffold.sh --add-bc payments --dir ~/code/shop
   scripts/scaffold.sh --add-bc invoices --subdomain sales --dir ~/code/commerce
   scripts/scaffold.sh --add-app worker --dir ~/code/shop
   ```

4. **Add mode follow-ups.** Existing files are never modified. Review and apply the printed instructions to add `depguard` isolation entries in `.golangci.yml`, list the new BC or app in `AGENTS.md`, wire `From<Agg>Error` in `internal/api/httpapi/problem.go` if needed, and migrate the first BC onto `internal/sharedkernel` when a second BC introduces it.
5. **Run the gate** in the generated module (PRJ-12): `test -z "$(gofmt -l .)" && go vet ./... && go run ./tools/checkrules && go test -race ./...` plus `golangci-lint run` when available. Distinguish template bugs from missing tools and report any skipped tool.
6. **Stop at the skeleton.** Invent no aggregate fields, statuses, use cases or endpoints (PRJ-07). Ask the user for vocabulary and invariants to fill `docs/domain/<bc>.md`, then continue with `go-domain`.
7. **Report:** brief file tree, gate result, and next steps (`git init`, copy `.env.example` to `.env`, start Postgres with `docker compose up -d` when `api`/`worker` is present).

## What gets generated

| Path | Contents |
|---|---|
| `go.mod`, `go.sum`, `.golangci.yml`, `.gitignore` | PRJ-01 to PRJ-05, PRJ-13 |
| `internal/<bc>/domain/`, `internal/<bc>/application/` | `<Agg>ID` (UUIDv7, `IsZero`), `*<Agg>Error` (`Code()`, `Unwrap`, `Is`), `ports.go` skeleton, unit tests (single BC includes local `ValidationError`/`InfraError`/`UUID`) |
| `internal/sharedkernel/` | `UUID`, `ValidationError`, `InfraError`, `BoundedText`, `PageRequest`, `Page[T]`, `Actor`, `Staff` (created when ≥ 2 BCs exist) |
| `internal/<app>/`, `cmd/<app>/main.go` | Compiling pure-Go starter + `-race` tests for each requested app (`api`, `worker`, `cli`, `desktop`) |
| `docs/domain/<bc>.md`, `AGENTS.md`, `CLAUDE.md`, `tools/checkrules/` | PRJ-10, PRJ-14 |
| `.github/workflows/ci.yml`, `Dockerfile`, `compose.yml`, `.dockerignore`, `.env.example`, `migrations/` | PRJ-08, PRJ-09 (Docker/compose/migrations only with `api`/`worker`; `cmd/desktop/migrations/` with `desktop`) |

## Review checklist

- PRJ-01, PRJ-02, PRJ-13: single `go.mod` pinning `go` + exact `toolchain`; subdomain paths reflected in `depguard`.
- PRJ-03, PRJ-04, PRJ-05: `.golangci.yml` v2 complete, `go.sum` committed, `-mod=readonly` and `govulncheck` in CI.
- PRJ-06, PRJ-07, PRJ-11, PRJ-14: zero infra imports in BCs, no empty packages, `docs/domain/<bc>.md` present.
- PRJ-08, PRJ-09, PRJ-10, PRJ-12, PRJ-15: `tools/checkrules` + `-race` tests pass, no files overwritten.

## References

- [scripts/scaffold.sh](scripts/scaffold.sh): deterministic generator; run with `--help` for all flags.
- [scripts/test-scaffold.sh](scripts/test-scaffold.sh): scaffolds single-BC, multi-subdomain, add-mode, refusal and rule-injection checks.
- [assets/templates/.golangci.yml](assets/templates/.golangci.yml): `golangci-lint` v2 baseline with `depguard` and `forbidigo`.
- [assets/templates/AGENTS.md](assets/templates/AGENTS.md): generated repository agent guide and check-first corrections rule.
- [assets/templates/domain-doc.md](assets/templates/domain-doc.md): bounded-context domain-model doc template.
- [assets/templates/ci.yml](assets/templates/ci.yml): GitHub Actions CI workflow template.
