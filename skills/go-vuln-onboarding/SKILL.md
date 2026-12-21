---
name: go-vuln-onboarding
description: Onboards an existing Go repository into a vulnerability program. Use when adding scheduled govulncheck or osv-scanner runs, buildinfo-intact release builds or SBOMs, structured ignore policies, and the docs/security policy and ledger. Use go-project to scaffold a new Go module.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Vulnerability program onboarding

Sets up what the other `go-vuln-*` skills need in an existing Go repository: scanners that run without a code change, release binaries whose dependencies can be inspected after they ship, structured advisory ignore policies paired with `gosec` and `GOSUMDB`, and the `docs/security/` files. It writes configuration and documents on a local branch and asks people for policy numbers and owners. Precedence: the shared conventions, then this skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## Rules

- **VUL-50** Scan advisories (`govulncheck ./...` and `osv-scanner` when used) on every pull request and at least daily on the default branch. Run `check-ledger.sh` even after a failed advisory scan, and keep lint, ban and `-race` checks in the general CI gate (PRJ-08). Advisories are published against unchanged code, so a PR-only scan finds them only on the next unrelated change. [→ details](references/onboarding.md#vul-50-scan-on-a-schedule)
- **VUL-51** Build release binaries with embedded Go buildinfo intact (`-buildvcs=true`, without stripping buildinfo) so `go version -m` and `govulncheck -mode binary` inspect what ships, or publish a CycloneDX/SPDX SBOM from the same `go.mod` and `go.sum`. Then the `go-vuln-verify` skill's VUL-30 has evidence to read without source checkout. [→ details](references/onboarding.md#vul-51-releases-carry-their-dependency-list)
- **VUL-52** Maintain explicit vulnerability policy files (`osv-scanner.toml` and/or `docs/security/govulncheck-ignore.toml`) where every ignore is a structured table (`[[IgnoredVulns]]` or `{ id, reason }`) citing its `C-NNNN` or `U-NNNN`, paired with `gosec` and `GOSUMDB` verification (PRJ-04, PRJ-05, SEC-19). Unexplained bare ignores hide stale or overdue exceptions. [→ details](references/onboarding.md#vul-52-structured-ignores-and-scanner-policy)
- **VUL-53** `docs/security/policy.md` lists every shipped artifact with its release command, builder host, `./cmd/<app>` path, `GOOS`/`GOARCH`, `CGO_ENABLED`, `-tags`, exposure class and environments. Exploitability and priority are judged per artifact, and an unlisted binary is never checked. [→ details](references/onboarding.md#vul-53-the-policy-lists-what-ships)

## Workflow

1. **Inventory** what ships: which `./cmd/<app>` binaries each release invocation produces together, its builder host, Go toolchain, `GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags`, `-ldflags` and where each artifact runs. Read release workflows, Dockerfiles and deploy configuration, then ask the user to confirm (VUL-53).
2. **Branch**, then write `docs/security/policy.md` from the template in [onboarding.md](references/onboarding.md). Leave SLA numbers, owners and maximum acceptance period as `QUESTION` items for people to decide (the `go-vuln-program` skill's VUL-04, VUL-11).
3. **Configure policy** (VUL-52): confirm `go.sum` is committed with `GOSUMDB` active and `-mod=readonly` in CI (PRJ-04), confirm `gosec` is enabled in `.golangci.yml` (PRJ-03), and add `docs/security/govulncheck-ignore.toml` (and root `osv-scanner.toml` when `osv-scanner` is used) using structured tables only.
4. **CI** (VUL-50): run the advisories job on pull requests, pushes to `main` and daily on a schedule. Reconcile existing CI and local gates using the separate-job procedure in [onboarding.md](references/onboarding.md#vul-50-scan-on-a-schedule). Surface both scan and ledger results even when both fail, and ensure Python 3.11+ (`tomllib`) is available for `check-ledger.sh`.
5. **Releases** (VUL-51): ensure every release `go build` keeps `.go.buildinfo` and `-buildvcs=true` intact and verify with `go version -m`, or publish a CycloneDX/SPDX SBOM next to each artifact.
6. **First scan**: run `govulncheck ./...` (and `osv-scanner` if configured), seed `docs/security/ledger.tsv` from the scan with the `go-vuln-ledger` skill (VUL-09), and copy its `check-ledger.sh` to `scripts/check-ledger.sh` so CI can run it. Never create an empty ledger that hides day-one findings.
7. Add a line to the repository's `AGENTS.md` docs map: "`docs/security/`: read before any vulnerability work; the ledger is the state."
8. Run the Go gate (`gofmt`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...`, `scripts/check-ledger.sh --root .`) and stop at the local branch (the `go-vuln-remediation` skill's VUL-21). List all open questions for the user.

## References

- [onboarding.md](references/onboarding.md): read when writing `policy.md`, `osv-scanner.toml`, `govulncheck-ignore.toml`, the scheduled CI workflow or release build changes. It has the templates.
