---
name: go-vuln-upgrade
description: Trials a Go dependency or toolchain upgrade that fixes an advisory. Use when running targeted go get and go mod tidy, unblocking a parent module via go mod graph, upgrading /v2 or Go toolchain lines, or weighing a replace directive. Use go-vuln-scope-reduction when no fix exists.
license: MIT
metadata:
  author: kenesparta
  version: "1.1.0"
---

# Go upgrade trials

The mechanics of steps 1, 2, 3 and 6 of the `go-vuln-remediation` skill's fix ladder: moving a vulnerable Go module or standard-library toolchain to a fixed version and changing nothing else. It runs on the unit's branch and leaves the decision to ship with the user. Precedence: the shared conventions, then this skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

For a credible compromise, follow SEC-19 in `go-security` before running upgrade trials. Stop affected builds and publication. Check newly selected versions, replacements, tools, previous jobs and shipped artifacts separately (VUL-13). Resume trials in a clean environment with a reviewed candidate. A valid checksum or a clean symbol scan alone cannot clear the incident.

## Rules

- **VUL-22** Upgrade only the target (`go get <module>@v<fixed>` and `go mod tidy`, or bump `go`/`toolchain` in `go.mod` for standard-library advisories). Preserve pre-existing staged and unstaged work. Diff `go.mod` and `go.sum` against the pre-trial files and keep only changes the fix requires. A bare `go get -u ./...` mixes in unrelated upgrades and new advisories. [→ details](references/upgrade.md#vul-22-upgrade-only-the-target)
- **VUL-23** When a parent module constrains or conflicts with the fix, inspect `go mod graph` and `go mod why -m <module>`, upgrade the blocking parent cleanly, and confirm the fixed version in `go list -m <module>`. Under Minimal Version Selection (MVS), also check `go list -m all` so no older `/vN` major path still remains alongside the fixed major. [→ details](references/upgrade.md#vul-23-unblock-through-the-parent)
- **VUL-24** A `replace` directive in `go.mod` is a last resort only when no release fixes the advisory and the user agrees: point to a reviewed fork pinned to an exact pseudo-version or commit, record who reviewed the diff and the upstream removal trigger in the unit file, and never ship local filesystem `replace` paths. A `replace` directive is a fork you now maintain (SEC-19). [→ details](references/upgrade.md#vul-24-a-replace-directive-is-the-last-resort)
- **VUL-25** A Go major upgrade (`/v2`, `/v3` Semantic Import Versioning), breaking `v0.x` bump or Go toolchain minor bump is a code change. Read breaking changes, update import paths and call sites under the layer skills, keep the module's `go` compatibility directive accurate, and run the full `-race` gate. [→ details](references/upgrade.md#vul-25-major-upgrades-and-toolchain-bumps)

## Workflow

1. **Find the fixed versions** from `govulncheck -format json ./...`, the `vuln.go.dev` OSV record or the reporting scanner. Compare fixed releases above the installed version (`go list -m <module>`, or `go version` for stdlib) against compatible lines versus breaking `v0.x`, `/vN` major or Go minor releases. Try the lowest compatible fixed version first; if only a breaking upgrade fixes it, follow step 3 (VUL-25).
2. **Try step 1 in isolation** (VUL-22). Copy the current module (`go.mod`, `go.sum`, source and local config — preserving staged and unstaged edits) into a private temporary directory, saving pre-trial copies of `go.mod` and `go.sum`. Run `go get <module>@v<fixed> && go mod tidy` (or update `toolchain` for a stdlib point release). Diff `go.mod` and `go.sum` against the pre-trial copies. Discard a rejected trial in the copy only. Bring back an accepted change only if the original `go.mod` and `go.sum` still match the pre-trial copies, leaving the git index untouched.
3. **If compilation, tests or resolution fail**, inspect `go mod why -m <module>`, `go mod graph` and any existing `replace` directives in `go.mod`. For a blocking `replace` pin or transitive parent incompatible with the fixed version, try step 2 on that parent cleanly (VUL-23).
4. **If only a breaking upgrade fixes it** (step 3, VUL-25), update `/vN` import paths or `v0.x` call sites under the layer skills, confirm `go`/`toolchain` directives, prune the old path with `go mod tidy`, and run the full `-race` gate.
5. **Check the graph.** Confirm the fixed version with `go list -m <module>`, check `go list -m all` for lingering older `/vN` major paths, verify each release artifact's `go list -deps` under its exact `GOOS`/`GOARCH`/`CGO_ENABLED`/`-tags` (VUL-13), and rerun `govulncheck ./...` plus the reporting scanner.
6. Hand back to the `go-vuln-remediation` skill with the exact commands, the `go.mod`/`go.sum` diff summary and the gate result for the unit file. When steps 1 to 3 all fail, record why each failed so the `go-vuln-scope-reduction` skill or a `replace` directive (VUL-24) can be weighed.

## References

- [upgrade.md](references/upgrade.md): read before the first trial and whenever a parent blocks the fix, two `/vN` majors coexist, a `replace` directive is proposed, or a major or Go toolchain upgrade is needed.
