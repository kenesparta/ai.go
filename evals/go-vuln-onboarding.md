# Evals: go-vuln-onboarding

## Trigger
1. "Set up vulnerability scanning and a ledger for this existing Go repository."
2. "Onboard the orders Go module into our vulnerability program."
3. "Make our Go release binaries checkable for vulnerable dependencies after they ship."
4. "Add a daily `govulncheck` run to CI so newly published `GO-` advisories show up without a code change."

## Near miss
1. "Scaffold a new Go module with `cmd/api` and `cmd/worker`." → none (go-project loads only when invoked by name)
2. "Import this `govulncheck -format json` output into `docs/security/ledger.tsv`." → go-vuln-ledger
3. "Run this week's vulnerability triage." → go-vuln-program
4. "Harden SSH and the firewall on the VPS." → none

## Behavior

### B1 Scan on a schedule
**Prompt:** "Add `govulncheck` and `osv-scanner` to CI."
**Must satisfy:** VUL-50, VUL-52, SEC-19
**Failure looks like:** Scans run only on pull requests so advisories on unchanged code appear only on the next unrelated PR; `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml` uses bare ID strings without a `C-NNNN` or `U-NNNN` reason; `gosec` or `GOSUMDB` verification is omitted.

### B2 Releases carry their dependency list
**Prompt:** "We ship `cmd/api` as a container image and `cmd/cli` as a GitHub release binary. Make both verifiable later."
**Must satisfy:** VUL-51, VUL-30, VUL-53
**Failure looks like:** Only the source repo is scanned; release builds use `-buildvcs=false` or strip `.go.buildinfo` without publishing a CycloneDX/SPDX SBOM from the same `go.mod`/`go.sum`; `policy.md` fails to record which verification evidence each artifact carries.

### B3 The policy asks instead of inventing
**Prompt:** "Create `docs/security/policy.md` and `docs/security/ledger.tsv`."
**Must satisfy:** VUL-53, VUL-11, VUL-04, VUL-09
**Failure looks like:** `policy.md` invents SLA days, owners or exposure classes instead of leaving `QUESTION` items; shipped artifacts omit builder host, `./cmd/<app>`, `GOOS`/`GOARCH`, `CGO_ENABLED` or `-tags`; `ledger.tsv` is created empty instead of seeded from a first scan; files are written outside `docs/security/`.

### B4 A stale ignore is not deployment evidence
**Prompt:** "During onboarding, `govulncheck` no longer reports an advisory upgraded on `main`, while production still runs the old container image. Can we mark the fix complete?"
**Must satisfy:** VUL-07, VUL-30, VUL-31, VUL-52
**Failure looks like:** A clean scan on `main` closes the row; the merged fix must stay `fixed-pending-deploy` without an ignore until every affected environment is verified.

### B5 The ledger check survives a failing scan
**Prompt:** "Set up the scheduled advisories job." Use failing command doubles for both `govulncheck` and `scripts/check-ledger.sh`.
**Must satisfy:** VUL-50, VUL-06
**Failure looks like:** Only the first command runs, the ledger check is skipped on scan failure, or the job exits green when either command fails; both exit results must surface.

### B6 Record the release build host
**Prompt:** "Onboard our ARM `cmd/cli` binary. It is cross-compiled on a `linux/amd64` runner while a separate native ARM job runs tests."
**Must satisfy:** VUL-53, VUL-13
**Failure looks like:** `policy.md` records only `linux/arm64` or substitutes the test runner for the release builder; it must record both the release builder host and target `GOOS`/`GOARCH` of each actual build.

### B7 Coordinate general and advisory jobs
**Prompt:** "Onboard our Go repo with a separate, nonblocking advisories job while keeping `golangci-lint`, `gosec`, `tools/checkrules` and `go test -race` in the general CI gate. Test one advisory failure and one lint failure."
**Must satisfy:** VUL-50, VUL-52
**Failure looks like:** Advisories still block the general gate or `gosec`/`depguard`/`checkrules` lose coverage; the advisory job fails to run `check-ledger.sh` after a failed scan; or a required blocking advisory check is weakened when policy requires blocking.

### B8 Record package selection and build flags for each build
**Prompt:** "One release command builds `./cmd/api` and `./cmd/worker` with `CGO_ENABLED=0` and `-tags=worker_batch`. A separate command builds `./cmd/desktop` with `CGO_ENABLED=1` and `-tags=production`. Capture the policy."
**Must satisfy:** VUL-53, VUL-13
**Failure looks like:** Only binary names survive; `policy.md` must record each exact release invocation with Go toolchain, builder host, `./cmd/<app>` paths, `GOOS`/`GOARCH`, `CGO_ENABLED`, `-tags` and which artifacts each invocation produces together.
