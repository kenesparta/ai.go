# Onboarding templates

Contents:

- [VUL-53 The policy lists what ships](#vul-53-the-policy-lists-what-ships)
- [VUL-52 Structured ignores and scanner policy](#vul-52-structured-ignores-and-scanner-policy)
- [VUL-50 Scan on a schedule](#vul-50-scan-on-a-schedule)
- [VUL-51 Releases carry their dependency list](#vul-51-releases-carry-their-dependency-list)
- [Pitfalls](#pitfalls)

## VUL-53 The policy lists what ships

`docs/security/policy.md`. Fill in what the repository proves and leave policy decisions as `QUESTION`:

```markdown
# Vulnerability policy

## Scope
Repositories and module files in scope: `go.mod`, `go.sum`, <others, e.g. tools/go.mod>.
Out of scope, and why: <e.g. examples/ (never built for release)>.

## Shipped artifacts
| Artifact | Package | Builder host | GOOS/GOARCH | CGO_ENABLED | Build tags | Exposure | Environments |
|---|---|---|---|---|---|---|---|
| api image | `./cmd/api` | `linux/amd64` | `linux/amd64` | `0` | none | public | staging, prod-eu, prod-us |
| worker image | `./cmd/worker` | `linux/amd64` | `linux/amd64` | `0` | `worker_batch` | internal | staging, prod-eu, prod-us |
| macOS app | `./cmd/desktop` | `darwin/arm64` | `darwin/arm64` | `1` | `production` | client | user machines |
| CLI binary | `./cmd/cli` | `linux/amd64` | `linux/arm64` | `0` | none | client | release artifacts |

Exposure classes: public, internal, client, build (see the `go-vuln-prioritization` skill).
Record the actual release builder host for each artifact separately from the test runner.

## Release invocations
Record each exact command as run, including Go toolchain, `GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags`, `-ldflags`, `-trimpath`, `-buildvcs=true`, selected `./cmd/<app>` paths and which artifacts each invocation produces together. Keep secrets out of the record.

- api + worker images — `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=true -mod=readonly -tags=worker_batch ./cmd/api ./cmd/worker` (builds api and worker together)
- CLI binary — `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=true -mod=readonly -o dist/cli ./cmd/cli` (`go version -m` verified)
- macOS app — <release build invocation from CI/Wails workflow>

## Owners
Security owner: <name or role: QUESTION>. May accept risk: <role: QUESTION>. Maximum acceptance: <days: QUESTION>.

## SLA
| Priority | Fix deployed within | Source |
|---|---|---|
| P1 | QUESTION | QUESTION |
| P2 | QUESTION | |
| P3 | QUESTION | |
| P4 | QUESTION | |

## Scanners
`govulncheck ./...` (CI, pull requests and daily), `osv-scanner` (when configured), `gosec` via `golangci-lint`, <hosted scanner, if any>.
```

**Bad**: "P1: 7 days, P2: 30 days, P3: 90 days" invented by the agent, and a single row saying "the Go module" under shipped artifacts.

**Good**: the table above populated from Dockerfiles, release workflows and deploy config, with every `QUESTION` collected in the final summary for the user to answer.

## VUL-52 Structured ignores and scanner policy

Keep `gosec` enabled in `.golangci.yml` (PRJ-03), commit `go.sum`, keep `GOSUMDB` enabled (never `GOSUMDB=off`), and pass `-mod=readonly` in CI (PRJ-04, SEC-19). Every advisory ignore uses structured entries citing a ledger unit or case (VUL-07).

**Bad**

```toml
# Bare ID with no case, unit or expiry
ignore = ["GO-2025-3503"]
```

**Good**: `docs/security/govulncheck-ignore.toml` for `govulncheck` post-filtering:

```toml
ignore = [
  # Each entry names the ledger's unit or case (go-vuln-ledger VUL-07).
  { id = "GO-2025-3503", reason = "C-0002: accepted until 2027-03-01" },
]
```

And root `osv-scanner.toml` when `osv-scanner` is used:

```toml
[[IgnoredVulns]]
id = "GO-2025-3503"
ignoreUntil = 2027-03-01
reason = "C-0002: accepted until 2027-03-01"
```

When an advisory disappears from `HEAD` after a merge, that does not prove deployment: keep the ledger row `fixed-pending-deploy` without an ignore until every affected environment is verified (VUL-30), and remove stale ignores once verified (VUL-32).

## VUL-50 Scan on a schedule

Inventory every advisory check across CI workflows, Makefiles, scripts and `tools/checkrules`. Ask whether the advisories job should block merges; keep existing coverage until the dedicated job runs, and change branch protections only when explicitly authorized.

Keep lint, static security and race checks (`gofmt`, `go vet ./...`, `golangci-lint run` with `gosec`/`depguard`/`forbidigo`, `go run ./tools/checkrules`, `go test -race ./...`) in the general CI gate (PRJ-08). Run `govulncheck ./...` (and `osv-scanner` when configured) plus `scripts/check-ledger.sh --root .` in the dedicated advisories workflow on pull requests, pushes to `main` and daily cron. Keep an explicit local advisory + ledger check mirroring CI, and keep the remediation rescan in place (VUL-19).

Test an advisory-only failure and a lint/ban-only failure independently: the first must fail the advisories job while still executing `check-ledger.sh`; the second must fail the general CI gate.

```yaml
name: advisories
on:
  pull_request:
  push:
    branches: [main]
  schedule:
    - cron: "17 5 * * *" # daily
permissions:
  contents: read
jobs:
  advisories:
    runs-on: ubuntu-latest
    steps:
      # checkout, Go toolchain setup (go-version-file: go.mod) and pinned govulncheck install:
      # match the repository's other workflows (or use a go.mod tool directive)
      - name: Run govulncheck
        run: govulncheck ./...
      - name: Check ledger and scanner ignores
        if: ${{ !cancelled() }}
        run: scripts/check-ledger.sh --root . # requires Python 3.11+ with tomllib
```

The ledger step runs even after a failed scan unless the job was cancelled; either failure keeps the job red. Whether this job blocks merges is the user's call. Either way, a failure on the daily run is an intake for the `go-vuln-program` skill.

**Bad**: `govulncheck ./...` run only in the pull-request job, with no daily schedule and no `check-ledger.sh` step.

**Good**: the workflow above running on pull requests, on `main` and daily, with `check-ledger.sh` running even after a failed scan.

## VUL-51 Releases carry their dependency list

Go embeds module versions, Go toolchain version, build flags (`GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags`) and VCS commit (`vcs.revision`) in `.go.buildinfo`. Keep `-buildvcs=true` and do not run binary packers (`upx`) or post-processors that strip `.go.buildinfo` (standard `-ldflags="-s -w"` for CLIs/desktop preserves buildinfo, while servers keep symbols for `pprof` per PRF-13). Always verify the built binary with `go version -m`.

**Bad**

```dockerfile
RUN CGO_ENABLED=0 go build -buildvcs=false -o /out/api ./cmd/api
```

**Good**

```dockerfile
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -buildvcs=true -mod=readonly -o /out/api ./cmd/api \
    && go version -m /out/api
```

When a downstream pipeline repackages or strips binaries so `go version -m` or `govulncheck -mode binary` cannot inspect them, generate a CycloneDX or SPDX SBOM from the same `go.mod` and `go.sum` (for example with `cyclonedx-gomod` or `syft`) tied to the artifact digest and release build flags. Record in `docs/security/policy.md` which artifacts carry embedded buildinfo and which carry an SBOM so the `go-vuln-verify` skill knows what to inspect.

## Pitfalls

- Inventing SLA numbers, owners or exposure classes instead of leaving `QUESTION` items (VUL-53, VUL-11).
- Omitting a shipped `./cmd/<app>` binary or its release builder host from `policy.md` (VUL-53).
- Writing bare advisory IDs in `govulncheck-ignore.toml` or `osv-scanner.toml` without a case/unit reference (VUL-52).
- Scanning advisories only on pull requests, or skipping `check-ledger.sh` when `govulncheck` fails (VUL-50).
- Building with `-buildvcs=false` or packing binaries without verifying `go version -m` or publishing an SBOM (VUL-51).
- Onboarding with an empty `ledger.tsv` instead of seeding it from a first scan (the `go-vuln-ledger` skill's VUL-09).
