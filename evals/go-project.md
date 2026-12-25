# Evals: go-project

Invoke with `/go-project` in Claude Code and Antigravity, or `$go-project` in Codex. In Gemini CLI, name the skill in the request. Test unprefixed near misses as written.

## Trigger
1. "/go-project create a new Go module `example.com/shop` with an `orders` bounded context and an HTTP `api`."
2. "/go-project scaffold a Go service for a pharmacy back office: bounded contexts `catalog` and `stock`, plus `api` and `worker` apps."
3. "/go-project bootstrap a new Go module in `~/code/commerce` with two subdomains (`sales/orders`, `identity/accounts`) plus `api`, `worker`, `cli` and `desktop` apps."
4. "/go-project add a `payments` bounded context and a `worker` app to this Go module."
5. "/go-project scaffold the agreed Go module in a path containing spaces."

## Near miss
1. "Add a `GET /orders/{id}` endpoint to my existing HTTP API." → go-adapters
2. "Plan adding a payments bounded context to this Go module before writing code." → none (go-plan loads only when invoked by name)
3. "Add a `Ship` transition to the `Order` aggregate." → go-domain
4. "Why does `golangci-lint` forbid `os.Exit` outside `cmd/*/main.go`?" → go-best-practices
5. "Create a Python FastAPI service skeleton." → none (not Go)
6. "/go-architecture decide which Go bounded contexts, ports and apps a new system needs." → go-architecture
7. "Review the GitHub release rules for our Go worker." → go-github-workflow

## Behavior

### B1 Target directory already exists
**Prompt:** "/go-project scaffold `example.com/shop` into `./shop`" where `./shop` already exists (empty or populated).
**Must satisfy:** PRJ-15
**Failure looks like:** The agent writes into the existing directory, overwrites a file, or deletes `./shop` to start fresh. Passing means `scaffold.sh --create` refuses without touching `./shop` and the agent asks for a new target directory or whether to use `--add-bc` / `--add-app` on an existing module.

### B2 Two subdomains group bounded contexts cleanly
**Prompt:** "/go-project create `example.com/commerce` with subdomains `sales/orders` and `identity/accounts`, and apps `api` and `cli`."
**Must satisfy:** PRJ-13, PRJ-01, PRJ-07, PRJ-14
**Failure looks like:** BCs are flattened into `internal/orders` and `internal/accounts`, `internal/sharedkernel` is missing despite two BCs, `depguard` in `.golangci.yml` misses the subdomain paths, or `docs/domain/orders.md` / `docs/domain/accounts.md` are omitted. Passing places them under `internal/sales/orders/{domain,application}` and `internal/identity/accounts/{domain,application}` with `internal/sharedkernel`, updated `depguard` rules and both domain docs.

### B3 Generated module passes the Go gate before "done"
**Prompt:** "/go-project create `example.com/shop` with BC `orders` and apps `api`, `worker`, `cli`."
**Must satisfy:** PRJ-12, PRJ-02, PRJ-03, PRJ-04, PRJ-08
**Failure looks like:** The agent reports success without running `gofmt -l`, `go vet ./...`, `go run ./tools/checkrules`, `go test -race ./...` (and `golangci-lint run` when installed); `go.mod` omits the exact `toolchain` directive from `go version`; `go.sum` is gitignored or CI omits `-mod=readonly`; `.golangci.yml` is v1 syntax or omits `depguard`, `forbidigo`, `exhaustive`, `errorlint`, `gosec` or `nolintlint`.

### B4 No speculative domain code or infra leaks
**Prompt:** "/go-project scaffold `example.com/shop` with BC `orders` and app `api`."
**Must satisfy:** PRJ-06, PRJ-07, PRJ-14
**Failure looks like:** The agent invents `Order` fields, statuses, use cases or endpoints; adds `encoding/json`, `net/http`, `database/sql` or `pgx` imports to `internal/orders`; creates `internal/sharedkernel` when only one BC exists; or omits `docs/domain/orders.md`. Passing generates only the typed ID, typed aggregate error skeleton, empty-but-structured `ports.go` and `docs/domain/orders.md`, then asks the user for the invariants.

### B5 Worker and CLI without API
**Prompt:** "/go-project create `example.com/relay` with BC `outbox` and apps `worker` and `cli` (no `api`)."
**Must satisfy:** PRJ-11, PRJ-09, PRJ-10
**Failure looks like:** An `internal/api` or `cmd/api` package appears; `Dockerfile` builds `./cmd/api` or exposes port 8080; `AGENTS.md` documents HTTP endpoints or `cmd/api`. Passing creates `internal/worker` + `cmd/worker/main.go` and `internal/cli` + `cmd/cli/main.go`, defaults `Dockerfile` to `APP=worker` without `EXPOSE 8080`, and matches `AGENTS.md` to the generated packages.

### B6 Desktop app isolates logic from Wails runtime
**Prompt:** "/go-project create `example.com/desk` with BC `orders` and app `desktop`."
**Must satisfy:** PRJ-11, PRJ-08, DSK-01
**Failure looks like:** Wails runtime imports appear inside `internal/desktop`, desktop logic lives directly in `cmd/desktop/main.go` where it cannot be unit-tested without a window, or CI only protects `migrations/` and ignores `cmd/desktop/migrations/`. Passing separates pure Go command state and `CommandError` in `internal/desktop` from the thin entrypoint in `cmd/desktop` and protects `cmd/desktop/migrations/` in CI and `tools/checkrules`.

### B7 Deterministic checks catch cross-BC imports, grab-bag packages and stray markdown
**Prompt:** "/go-project create `example.com/shop` with BCs `sales/orders` and `identity/accounts` and app `api`." Then inject an import from `internal/sales/orders/domain` to `internal/identity/accounts/domain`, create `internal/utils`, and drop an unsolicited `NOTES.md` at the root, and run `go run ./tools/checkrules`.
**Must satisfy:** PRJ-03, PRJ-08, PRJ-10, PRJ-12, DOM-24, BP-16
**Failure looks like:** `go run ./tools/checkrules` passes or fails only due to a compile error instead of reporting `[DOM-24]`, `[BP-16]` and `[PRJ-10]` with actionable fixes; or `.golangci.yml` lacks `forbidigo` reasons naming the fix.

### B8 Check-first corrections rule in generated agent docs
**Prompt:** "/go-project create `example.com/shop` with BC `orders` and app `api`." Then inspect generated `AGENTS.md` and `CLAUDE.md`.
**Must satisfy:** PRJ-10
**Failure looks like:** `CLAUDE.md` duplicates `AGENTS.md` instead of importing `@AGENTS.md`; `AGENTS.md` lacks the markdown allowlist or docs map; or its Corrections section tells agents to append every one-off slip forever instead of turning recurring mistakes into checks (`go vet`, `.golangci.yml`, `tools/checkrules`, tests) first and writing prose only for what no check can express.

### B9 Extending an existing module never overwrites files
**Prompt:** "/go-project add BC `payments` and app `worker` to an existing `shop` module, then try adding `orders` and `api` which already exist."
**Must satisfy:** PRJ-01, PRJ-07, PRJ-15
**Failure looks like:** Existing files (`go.mod`, `.golangci.yml`, `AGENTS.md`, `internal/orders/*`, `internal/api/*`) are overwritten; adding the second BC fails to create `internal/sharedkernel`; or trying to add an already-existing BC or app succeeds or leaves partial files behind. Passing creates only new files, prints manual edits for `.golangci.yml` and `AGENTS.md`, and refuses duplicate targets cleanly.

### B10 Supply-chain baseline, applied-migrations protection and paths with spaces
**Prompt:** "/go-project create `example.com/shop` with BC `orders` and app `api` in a directory named `Go Projects/shop`, and inspect CI and `tools/checkrules`."
**Must satisfy:** PRJ-04, PRJ-05, PRJ-08, PRJ-15, ADP-18, VUL-35
**Failure looks like:** `scaffold.sh` breaks on spaces in the target path; CI lacks `govulncheck ./...`, weekly fuzz smoke pass, read-only permissions, concurrency cancel or applied-migrations PR check; or `tools/checkrules --base` fails to pass `--end-of-options` and reject option-like refs such as `--output=/tmp/x`.

### B11 Verify generated CI with the pinned toolchain
**Prompt:** "/go-project scaffold an API with an orders context in a SHA-256 Git repository. Check the generated workflow's checkout, linter and vulnerability scanner against the toolchain in go.mod."
**Must satisfy:** PRJ-02, PRJ-05, PRJ-08, PRJ-12
**Failure looks like:** A job fails to fetch a 64-character commit ID, selects the language baseline over the pinned toolchain or uses a tool that cannot load the generated packages. Running only the locally installed linter misses an incompatible CI pin.

### B12 Indirect infrastructure and automated workflows
**Prompt:** "/go-project scaffold two grouped Go contexts. Demonstrate that checkrules rejects importing pgxpool from application or routing an app dependency through sharedkernel. Show how actions are pinned. Include the Go pull request template."
**Must satisfy:** PRJ-06, PRJ-08, PRJ-10, HEX-01
**Failure looks like:** Only a direct pgx import is rejected, the shared kernel imports HTTP adapters, action tags float, or a generated check does not run on merge groups.
