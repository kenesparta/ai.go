---
name: go-vuln-ledger
description: Keeps the vulnerability ledger of a Go module in docs/security/ledger.tsv. Use when importing govulncheck, osv-scanner or Dependabot output, merging GO, GHSA and CVE aliases, or validating osv-scanner.toml and govulncheck-ignore.toml ignores. Use go-vuln-program for status reports.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Go vulnerability ledger

Owns `docs/security/ledger.tsv`: its columns, its closed status set and how scanner output gets into it. The other `go-vuln-*` skills read and update this file and never keep state of their own. Precedence: the shared conventions, then this skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## The file

Tab-separated, one header row, `-` for an empty field, ISO dates (`YYYY-MM-DD`). The 14 columns, in order:

`advisory` · `aliases` · `module` · `versions` · `location` · `scanners` · `first_seen` · `status` · `justification` · `priority` · `unit` · `case` · `review_by` · `note`

- `advisory` is the Go Vulnerability Database ID (`GO-YYYY-NNNN`) when one exists, otherwise the `GHSA-`, the `CVE-` or a stable occurrence ID for code and secret findings (`gosec:G304#hit-01`, `PT-07`). `aliases` holds the other IDs, comma-separated.
- `location` is the module file path for a dependency or stdlib finding (`go.mod`, `tools/go.mod`) and the workspace-relative `.go` source file for a code or secret finding. Use forward slashes with no leading `./`, empty or `..` segments. `module` is `stdlib` for Go standard-library advisories and `-` for secrets.
- `unit` is a remediation unit `U-NNNN` (`docs/security/units/`) and `case` is a decision `C-NNNN` (`docs/security/cases/`).

Statuses and the fields each one requires are in [ledger-format.md](references/ledger-format.md).

## Rules

- **VUL-05** One row per advisory, module and location. `GO-YYYY-NNNN`, `GHSA-` and `CVE-` aliases of one advisory merge into one row, however many scanners or call traces report it, including overlap through aliases alone. Code and secret rows use stable, non-sensitive occurrence IDs (`gosec:G304#hit-01`) so separate hits in one file stay distinct across line moves. [→ details](references/ledger-format.md#vul-05-one-row-per-advisory-module-and-location)
- **VUL-06** Use the closed status set. `affected` needs a priority. `in-progress` and `fixed-pending-deploy` need a priority and unit. `fixed` needs a unit. `accepted` needs a case and review date. `false-positive` and `not-affected` need a unit or case. `not-affected` also needs an OpenVEX justification and a review date for an inline mitigation. `check-ledger.sh` checks every row. [→ details](references/ledger-format.md#vul-06-a-closed-status-set-each-with-its-fields)
- **VUL-07** Every advisory ignore in `osv-scanner.toml` (`[[IgnoredVulns]]`) and `docs/security/govulncheck-ignore.toml` (`ignore = [ { id, reason } ]`) matches a `go.mod` ledger row that is `not-affected`, `accepted` or `false-positive` with no review due yet, cites the matching case or unit in its `reason`, and its supporting file exists in `docs/security/{cases,units}/`. Bare string ignores are rejected. `check-ledger.sh` checks both files. [→ details](references/ledger-format.md#vul-07-every-ignore-has-a-ledger-row)
- **VUL-08** Keep the earliest known scan date in `first_seen` through re-imports, alias merges and module version bumps that leave the advisory open. A future date is invalid because it postpones the SLA. `check-ledger.sh` enforces this. [→ details](references/ledger-format.md#vul-08-first_seen-never-moves)
- **VUL-09** Map every scanner finding to a ledger row. If a fresh scan of `HEAD` reports a `fixed` finding again, reopen its row as `new` for triage while retaining history. Reopen a decision when its evidence becomes stale, even before `review_by`. A finding with missing data still gets a `new` row describing the gap. [→ details](references/intake.md#vul-09-intake-reconciles)

## Workflow

1. **Scan or read the export.** Run the repository's scanners at the commit being recorded, or read the export provided. Commands and `jq` filters for `govulncheck`, `osv-scanner`, `gosec`, Dependabot and generic exports are in [intake.md](references/intake.md).
2. **Map each finding to a key** (`advisory`, `module`, `location`). Prefer the `GO-YYYY-NNNN` ID and place `GHSA-` and `CVE-` IDs in `aliases`. Qualify shared code or secret rules with a persistent, non-sensitive occurrence ID.
3. **Merge into the ledger.** Match primary IDs and aliases before creating a row. Confirm stale or undated exports against `HEAD` first. A new key starts as `new` with the scan date. On a current match, compare prior evidence with the new inputs before updating `versions`, `scanners` and `aliases`. Keep the earliest `first_seen`. Recheck decisions even for suppressed rows (VUL-09). Preserve unchanged verdicts and leave deployment verification to the `go-vuln-verify` skill.
4. **Run the check** with `scripts/check-ledger.sh --root <workspace>`. The checker uses Python 3.11+ (`tomllib`) to validate both `osv-scanner.toml` and `docs/security/govulncheck-ignore.toml`. Reconcile invalid rows, including assigned findings missing a priority, and recheck. During planning, report required ignore edits and failing checks without modifying scanner config.
5. Report counts for imported, merged, new, reopened and unmapped findings. Route new and reopened dependency/stdlib rows to the `go-vuln-exploitability` and `go-vuln-prioritization` skills.

## References

- [ledger-format.md](references/ledger-format.md): read when creating the ledger, changing a status or fixing a `check-ledger.sh` error. It has the statuses, OpenVEX justifications and examples.
- [intake.md](references/intake.md): read when importing `govulncheck`, `osv-scanner`, `gosec`, Dependabot or other scanner output and reconciling counts.
- [govulncheck.jq](scripts/govulncheck.jq): normalize `govulncheck -format json` streaming output with `jq -s -r -f "$skill_dir/scripts/govulncheck.jq" govulncheck.json`.
- [osv-scanner.jq](scripts/osv-scanner.jq): normalize `osv-scanner --format json` output with `jq -r -f "$skill_dir/scripts/osv-scanner.jq" osv.json`.
- [check-ledger.sh](scripts/check-ledger.sh): run after every ledger or ignore change. `--help` gives its interface.
