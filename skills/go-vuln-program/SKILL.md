---
name: go-vuln-program
description: Runs a Go repository's vulnerability program from its ledger. Use when triaging findings across govulncheck, osv-scanner or other scanners, catching up on vulnerability work, reporting overdue items, or preparing an audit evidence pack. Use go-vuln-remediation to fix one unit.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Go vulnerability program

The entry point of the vulnerability work in a Go repository. One agent runs the whole program by moving each finding through the other `go-vuln-*` skills, in order, and keeps the state in `docs/security/`, never in the conversation. It owns the order of the work, resuming it, and reporting it. Precedence: the shared conventions, then this skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## The program's files

| File | Holds | Owned by |
|---|---|---|
| `docs/security/policy.md` | scope, shipped artifacts, owners, SLA table, who may accept risk | the `go-vuln-onboarding` skill writes it; people decide its numbers |
| `docs/security/ledger.tsv` | one row per finding: the state | the `go-vuln-ledger` skill |
| `docs/security/govulncheck-ignore.toml` | optional CI post-filter ignores for `govulncheck` | the `go-vuln-onboarding` and `go-vuln-ledger` skills |
| `docs/security/units/U-NNNN.md` | one remediation unit | the `go-vuln-remediation` skill |
| `docs/security/cases/C-NNNN.md` | one decision that is not a fix | the `go-vuln-case` skill |
| `docs/security/reports/<YYYY-MM-DD>.md` | a status report or evidence pack | this skill |

When `docs/security/` is absent, identify the missing setup and propose the `go-vuln-onboarding` skill. Start onboarding only when requested.

## Rules

- **VUL-01** The ledger is the program's state: every finding from every scanner (dependency and stdlib advisories, code findings, leaked secrets) has a row in `docs/security/ledger.tsv`. Triage, units, cases and reports read and update it. Nothing is tracked only in chat or an external tracker, because the next session or next agent starts from the files. [→ details](references/program.md#vul-01-the-ledger-is-the-state)
- **VUL-02** Report from the ledger, never from raw scanner counts. Count open findings and units by priority and by age against the SLA, and name every overdue one. Scanners count aliases, duplicate traces and unimported `go.mod` modules as separate findings. [→ details](references/program.md#vul-02-report-from-the-ledger)
- **VUL-03** Resume from evidence. Refresh against `vuln.go.dev`, rescan at `HEAD` (`govulncheck ./...` and `osv-scanner` when configured), and compare the result with the ledger. Check changed build inputs, Go toolchain versions, deployment records, units and cases. Revisit every due or invalidated decision even if its scanner is silent. A source regression needs fresh triage and a deployment rollback needs fresh verification. [→ details](references/program.md#vul-03-resume-from-evidence)
- **VUL-04** The agent prepares decisions and people make them. Accepting a risk, setting the SLA policy and changing the scope are asked for, each with the case or unit file that supports it. A decision the agent made for itself has no owner when an auditor asks. [→ details](references/program.md#vul-04-people-decide)

## Workflow

Match the pass to the request. For triage or planning, run steps 1–4 and report. Update the security records only. Leave source, tests, scanner ignore files (`osv-scanner.toml`, `docs/security/govulncheck-ignore.toml`) and implementation branches untouched. If scanner exceptions also need changes, list them as pending and report the validator result. A request to plan a fix does not authorize implementing it.

1. **Resume** (VUL-03). Read `policy.md`, the ledger and the latest report; rescan at `HEAD`; list what changed.
2. **Intake** with the `go-vuln-ledger` skill. Reconcile scans and check deployment rollbacks first. Where a deployed fix regressed in an environment while remaining in source, return the row to `fixed-pending-deploy` with its unit and affected environments. Check `accepted`, `not-affected` and `false-positive` decisions for stale evidence or a `review_by` date on or before today, even for silent scanners. Reopen those rows as `new` (VUL-09), keep `first_seen` and decision history, clear old justifications and dates, and flag stale exceptions. Route cases back to the `go-vuln-case` skill. Run `check-ledger.sh` and take rows missing priorities through step 4.
3. **Verdicts.** Each `new` dependency or stdlib row goes to the `go-vuln-exploitability` skill, and each code or secret row to the triage step of the `go-vuln-code` skill. Any row needing runtime facts goes to the `go-vuln-runtime-evidence` skill. A row needing a decision rather than a fix goes to the `go-vuln-case` skill.
4. **Priorities and units** with the `go-vuln-prioritization` skill: refresh priorities and policy deadlines for all `affected`, `in-progress` and `fixed-pending-deploy` rows, including assigned ones. Preserve deployment status. Validate the ledger before reporting.
5. **Fix only when requested.** Use the `go-vuln-remediation` skill to start the requested unit on its own branch before editing tests or source. For several requested units, work one at a time, highest priority first. Isolate uncommitted units in separate worktrees or stop before starting the next one (VUL-17). Dependency and stdlib work follows the `go-vuln-upgrade` and `go-vuln-scope-reduction` skills. Own-code fixes use the requested-fix step of the `go-vuln-code` skill. Stop at the local branch.
6. **Verify** with the `go-vuln-verify` skill once a unit is deployed: closes rows from the deployed binary (`go version -m`, `govulncheck -mode binary`) or matching SBOM.
7. **Report** (VUL-02): write `docs/security/reports/<date>.md` when the user asks for a report or an evidence pack, and always end the pass with the summary in chat: what changed, what is overdue, what needs a person's decision.

Stop and ask at every VUL-04 decision, and before any push, merge or deploy. List them all in the summary, so one reply can settle them.

## References

- [program.md](references/program.md): read when running a pass, catching up, or writing a status report or an audit evidence pack. It has the report template and examples.
