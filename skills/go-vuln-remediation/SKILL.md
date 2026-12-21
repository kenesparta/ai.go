---
name: go-vuln-remediation
description: Remediates one Go vulnerability unit end to end. Use when fixing a GO-YYYY-NNNN advisory or unit U-NNNN, choosing between upgrade, scope reduction and mitigation, proving the fix with govulncheck and writing the unit file. Use go-vuln-upgrade for go get and go.mod mechanics.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Go vulnerability remediation

Takes one remediation unit from its verdict to a tested fix on a local branch, and records the work in `docs/security/units/U-NNNN.md`. It chooses the kind of fix and proves it. The mechanics come from the `go-vuln-upgrade`, `go-vuln-scope-reduction` and `go-vuln-code` skills, and code changes follow the layer skills. Precedence: the shared conventions, then this skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## Rules

- **VUL-17** Triage stops before implementation. Start or resume an authorized fix on its own branch before the first edit to source, `go.mod` or tests. One unit, one branch (`vuln/U-NNNN-<slug>` unless the project names branches its own way). Isolate uncommitted units in separate git worktrees. The branch changes only what the unit needs — no drive-by `go get -u ./...`, refactor or unrelated formatting — and ends with a green Go gate (`gofmt`, `go vet`, `golangci-lint`, `checkrules`, `go test -race`). A reviewer must see that the diff is the fix and nothing else. [→ details](references/unit-file.md#vul-17-one-unit-one-branch)
- **VUL-18** Choose the fix in order, stop at the first that works, and record why each earlier one didn't: (1) a compatible `go get` upgrade (or Go toolchain point release for stdlib advisories), (2) upgrading the parent module that constrains or pins it, (3) a `/vN` major upgrade (or Go toolchain minor bump), (4) scope reduction, (5) an inline mitigation in your own code, (6) a `replace` directive. Each step down costs more to maintain. [→ details](references/unit-file.md#vul-18-the-fix-ladder)
- **VUL-19** Prove the fix for each finding, including variants. Rerun every reporting scanner plus `govulncheck ./...` on the updated `go.mod` and `go.sum`, and when the fix is in your own code, keep a regression test that fails without it. The unit file records the commands and their outputs. "It compiles" proves nothing about the advisory. [→ details](references/unit-file.md#vul-19-prove-the-fix)
- **VUL-20** The unit file `docs/security/units/U-NNNN.md` has one shape: Findings, Verdict, Fix (chosen step and rejected alternatives), Gate, Deploy, Verification. The next session, the reviewer and the auditor all read the same sections. [→ details](references/unit-file.md#vul-20-the-unit-file)
- **VUL-21** A unit stops at a local branch with a green gate and an updated unit file. Never push, open a pull request, merge or deploy unless the user asks for that step. Report the worktree path, branch and unit file instead. [→ details](references/unit-file.md#vul-21-stop-at-a-local-branch)

**The gate**: the repository's own check command when `AGENTS.md` defines one. Otherwise run from the module root across every package (`./...`): `test -z "$(gofmt -l .)"`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...` and `govulncheck ./...` (plus `osv-scanner` when configured).

## Workflow

1. **Read the unit.** Open `docs/security/units/U-NNNN.md` and its rows in `docs/security/ledger.tsv`. Get missing verdicts from the `go-vuln-exploitability` skill for dependencies and stdlib, or the triage step of the `go-vuln-code` skill for own code. Have the `go-vuln-prioritization` skill assign priority and a unit. For planning or choosing a strategy, record the proposal and stop here (VUL-17).
2. **Branch for an authorized fix.** Check the branch, base revision, index, working diff and untracked paths. Create `vuln/U-NNNN-<slug>` from the intended default-branch commit or resume its existing worktree (VUL-17). For multiple uncommitted units, use a separate git worktree per unit as in [unit-file.md](references/unit-file.md#vul-17-one-unit-one-branch). If isolation fails, preserve the first unit and leave the next pending. Confirm the branch and set only this unit's ledger rows to `in-progress` before editing source, `go.mod`, `go.sum` or tests.
3. **Apply the fix.** For an own-code finding, use the requested-fix step of the `go-vuln-code` skill directly. For dependency or stdlib advisories, **climb the ladder** (VUL-18):
   - steps 1 to 3 follow the `go-vuln-upgrade` skill
   - step 4 follows the `go-vuln-scope-reduction` skill
   - step 5 follows the `go-vuln-scope-reduction` skill (VUL-29) and the requested-fix step of the `go-vuln-code` skill
   - step 6 (`replace` directive) needs the user's agreement first (the `go-vuln-upgrade` skill's VUL-24)
4. **Prove it** (VUL-19). Compare the complete diff and untracked files against the unit's base commit. Rerun every reporting scanner plus `govulncheck ./...` and run the full Go gate from the module root in that worktree. Map each own-code finding to a failing test before the repair and a passing result after it. Leave unproved findings open. If a retained dependency still fails the scanner gate (for example, a local guard or build-tag exclusion not yet deployed), record the blocker and keep the row `in-progress` with `justification` set to `-` and no ignore in `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml`.
5. **Record** the Fix and Gate sections (VUL-20). Commit on the branch only if the user's workflow asks for commits, using their commit conventions.
6. **Stop** (VUL-21). Report the worktree path, branch, unit file, gate result and remaining steps. Keep rows `in-progress` until merge, then `fixed-pending-deploy` until the `go-vuln-verify` skill proves the fix or mitigation in every affected environment.

A unit that cannot be fixed (no release, no safe reduction, no mitigation) goes to the `go-vuln-case` skill for a decision. Its rows stay `affected`.

## References

- [unit-file.md](references/unit-file.md): read when starting, resuming or finishing a unit. It has the unit file template, worktree isolation, the fix ladder with examples and how to prove a fix.
