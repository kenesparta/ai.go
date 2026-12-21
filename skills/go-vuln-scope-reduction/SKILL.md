---
name: go-vuln-scope-reduction
description: Removes vulnerable dependency code from a Go build when no fix can be taken. Use when dropping an unused module, narrowing imports or build tags, replacing an unmaintained module or guarding exploit input in workspace code. Use go-vuln-upgrade when a fix exists.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Go scope reduction

Steps 4 and 5 of the `go-vuln-remediation` skill's fix ladder: when no release fixes an advisory or the upgrade is blocked, the vulnerable package leaves the build, or workspace code rejects the exploit input before it reaches the package. Precedence: the shared conventions, then this skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## Rules

- **VUL-26** When no release fixes an advisory or the upgrade is blocked, remove the vulnerable code from the build before mitigating around it: drop an unused module (`go mod tidy`), remove the import or disable the build tag pulling it, or replace the module (preferring the Go standard library first). Code that is not compiled cannot be exploited, and a mitigation must be kept right for as long as it stays. [→ details](references/reduction.md#vul-26-remove-before-mitigating)
- **VUL-27** After a reduction, re-run `go list -deps` and `govulncheck` with every release artifact's exact `GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags` and `./cmd/<app>` target on a matching builder, and verify the vulnerable package is absent from runtime builds. Assess any remaining test or tool (`*_test.go`, `go.mod` `tool` directive) exposure separately under VUL-13. [→ details](references/reduction.md#vul-27-prove-it-left-the-build)
- **VUL-28** A replacement module passes dependency intake: prefer the Go standard library first; otherwise verify active maintenance, no open advisories in `vuln.go.dev`, a permitted license and checksum integrity via `GOSUMDB` (SEC-19). Switching is a code change gated like a major upgrade. [→ details](references/reduction.md#vul-28-a-replacement-passes-intake)
- **VUL-29** A mitigation in your own code counts as `inline_mitigations_already_exist` only with a regression test sending the exploit input and proving it is rejected before reaching the vulnerable package. A guard nobody tested is a guess. [→ details](references/reduction.md#vul-29-a-mitigation-needs-an-exploit-test)

## Workflow

1. Confirm why scope reduction is needed: the `go-vuln-upgrade` skill found no fixed release or recorded why steps 1 to 3 are blocked.
2. Trace what pulls the vulnerable package in using `go mod why -m <module>`, `go list -deps` and `govulncheck -show traces` with each artifact's release `GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags` and `./cmd/<app>` from `docs/security/policy.md` (VUL-13).
3. Try, in order: drop an unused module (`go mod tidy`), narrow imports or exclude the build tag pulling the package, or replace the module with stdlib or an intake-approved replacement (VUL-28). Apply the first option that works across every shipped artifact (VUL-26).
4. Prove the reduction across every release artifact and record any remaining test or tool paths separately (VUL-27). If the vulnerable package must stay in runtime builds, implement an inline mitigation under the `go-vuln-code` skill and layer skills, and lock it with an exploit regression test (VUL-29).
5. Run the full Go gate (`gofmt -l`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...`). Record the graph evidence, test evidence and proposed outcome in the unit's Fix section. Complete removal from `go.mod` proposes `fixed`. When the module remains in `go.mod`, propose `not-affected` with a `review_by` date and either `vulnerable_code_not_present` (for an excluded build tag or non-compiled package) or `inline_mitigations_already_exist` (for a tested guard).
6. Hand back to the `go-vuln-remediation` skill. Keep the ledger row `in-progress` until merge and `fixed-pending-deploy` after merge, with `justification` set to `-` and no ignore in `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml`. Only the `go-vuln-verify` skill applies the outcome once every affected environment is verified (VUL-30).

## References

- [reduction.md](references/reduction.md): read when dropping unused modules, narrowing imports or build tags, replacing a module, or writing and testing an inline mitigation.
