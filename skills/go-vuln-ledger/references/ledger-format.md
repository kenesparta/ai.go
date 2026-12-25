# Ledger format

The ledger is `docs/security/ledger.tsv`, committed with the Go code it describes. It is tab-separated so `cut`, `awk`, `sort` and spreadsheets read it directly, and git diffs show the exact finding that changed.

Contents:

- [Header](#header)
- [Statuses](#statuses)
- [OpenVEX justifications](#openvex-justifications)
- [VUL-05 One row per advisory, module and location](#vul-05-one-row-per-advisory-module-and-location)
- [VUL-06 A closed status set, each with its fields](#vul-06-a-closed-status-set-each-with-its-fields)
- [VUL-07 Every ignore has a ledger row](#vul-07-every-ignore-has-a-ledger-row)
- [VUL-08 first_seen never moves](#vul-08-first_seen-never-moves)
- [Pitfalls](#pitfalls)

## Header

The first line, with a tab between each column name:

```text
advisory	aliases	module	versions	location	scanners	first_seen	status	justification	priority	unit	case	review_by	note
```

A tab-separated line is always data, including a report ID such as `#123`. Only lines without tabs can be blank or `#` comments. `module` holds the Go module path (`golang.org/x/crypto`), `stdlib` for standard-library advisories, or `-` for secrets and unmapped findings. `versions` lists the affected versions in that location, comma-separated (`v0.34.0`, `go1.25.0`). `scanners` lists every tool that reported the row (`govulncheck,osv-scanner,dependabot`). `note` is short free text without tabs; detail lives in the unit or case file. Write `-` for every empty field.

## Statuses

| Status | Means | Requires |
|---|---|---|
| `new` | imported, no verdict yet | — |
| `affected` | the verdict says a shipped build or build host is affected | `priority` |
| `in-progress` | a unit is fixing it | `priority`, `unit` |
| `fixed-pending-deploy` | the fix is merged and awaits verification in deployed binaries | `priority`, `unit` |
| `fixed` | the deployed artifact proves the fix | `unit` |
| `not-affected` | the verdict says shipped builds are not affected | `justification`, `unit` or `case` |
| `accepted` | a named person accepted the risk until a date | `case`, `review_by` |
| `false-positive` | the scanner's claim is wrong | `unit` or `case` |

Use valid calendar dates (`YYYY-MM-DD`). An `accepted`, `not-affected` or `false-positive` finding returns to triage on its `review_by` date, including that day. A `false-positive` dispute may omit `review_by` when no periodic review is scheduled. An inline mitigation always requires `review_by`. Set `review_by` on any `not-affected` row whose verdict depends on configuration or build tags that can change. For a newly excluded build tag or a newly added guard, keep the proposed justification in the unit file; the row stays `in-progress` until merge and `fixed-pending-deploy` until the `go-vuln-verify` skill confirms every affected environment.

## OpenVEX justifications

The `not-affected` justifications from CISA VEX / OpenVEX (`govulncheck -format openvex` uses the same set). Pick the one the evidence proves:

| Justification | Proved by |
|---|---|
| `component_not_present` | `go list -deps` across every release target and build tool excludes the module entirely (VUL-13) |
| `vulnerable_code_not_present` | the module is in `go.mod`, but the vulnerable package, build tag, `GOOS` or `GOARCH` is not compiled |
| `vulnerable_code_not_in_execute_path` | the vulnerable package is compiled, but its affected symbols are never reached (verified with `govulncheck -show traces` plus indirect-call review) |
| `vulnerable_code_cannot_be_controlled_by_adversary` | affected symbols run only on constants, trusted config or server-generated values |
| `inline_mitigations_already_exist` | workspace code rejects the exploit input first, proven by a regression test |

## VUL-05 One row per advisory, module and location

The key is `advisory` + `module` + `location`. Normalize paths relative to the repository root with forward slashes and no empty, `.` or `..` segments before matching. `check-ledger.sh` rejects alternate spellings such as `./go.mod` or `tools\go.mod` so an open row cannot slip past an ignore check. One advisory reported by `govulncheck`, `osv-scanner` and Dependabot under `GO-`, `GHSA-` and `CVE-` IDs for `go.mod` is one row. The same advisory in a separate `tools/go.mod` is a second row because it is updated and deployed separately.

**Bad**

```text
GHSA-hcg3-q754-cr77	-	golang.org/x/crypto	v0.34.0	go.mod	dependabot	2026-12-02	new	-	-	-	-	-	-
GO-2025-3503	-	golang.org/x/crypto	v0.34.0	go.mod	govulncheck	2026-12-03	new	-	-	-	-	-	-
CVE-2025-22869	-	golang.org/x/crypto	v0.34.0	go.mod	osv-scanner	2026-12-03	new	-	-	-	-	-	-
```

**Good**

```text
GO-2025-3503	CVE-2025-22869,GHSA-hcg3-q754-cr77	golang.org/x/crypto	v0.34.0	go.mod	dependabot,govulncheck,osv-scanner	2026-12-02	new	-	-	-	-	-	-
```

`check-ledger.sh` rejects any overlap between primary IDs and aliases for the same module and location. A shared CVE alone requires merging and reconciling any open finding before an ignore can pass.

For code and secret findings, put a stable, non-sensitive occurrence ID in `advisory` (`gosec:G304#hit-01`, `gosec:G304#hit-02`). Two hits of the same rule in one `.go` file stay distinct, and never use the bare rule name as their shared alias.

Two outbound callbacks in `internal/api/outbound/client.go` can share `A01:2025 API7:2023` in their notes. Give each callback its own occurrence ID. If both labels describe one callback, retain both in that row's `note`. The checker rejects complete versioned OWASP Web, API and ASVS labels and CI/CD risk IDs in `advisory` and `aliases`.

## VUL-06 A closed status set, each with its fields

Free-form statuses (`wontfix`, `mitigated`, `ignored`) break automation and hide missing evidence. Every status carries its required fields.

**Bad**

```text
GO-2025-3910	-	github.com/example/legacyxml	v1.4.2	go.mod	osv-scanner	2026-12-02	wontfix	-	-	-	-	-	no upstream fix
GO-2026-4201	-	modernc.org/sqlite	v1.34.0	go.mod	osv-scanner	2026-12-02	not-affected	-	-	-	-	-	api uses postgres
```

**Good**

```text
GO-2025-3910	CVE-2025-41200,GHSA-q8w2-74pg-36hr	github.com/example/legacyxml	v1.4.2	go.mod	osv-scanner	2026-12-02	accepted	-	P3	-	C-0002	2027-03-01	internal fixtures only
GO-2026-4201	-	modernc.org/sqlite	v1.34.0	go.mod	osv-scanner	2026-12-02	not-affected	component_not_present	-	U-0003	-	-	absent from cmd/api build graph
```

## VUL-07 Every ignore has a ledger row

A scanner ignore suppresses CI output where reviewers rarely look, so every ignore must trace back to a closed decision in `docs/security/ledger.tsv` and an existing evidence file in `docs/security/cases/` or `docs/security/units/`. Both `osv-scanner.toml` and `docs/security/govulncheck-ignore.toml` govern the root `go.mod` and reject bare string entries. An ignore also fails when any matching `go.mod` row (by primary ID or alias) is still open (`new`, `affected`, `in-progress`, `fixed-pending-deploy`) or has a due `review_by` date.

**Bad**

```toml
# docs/security/govulncheck-ignore.toml
ignore = [
    "GO-2025-3910",
    { id = "GO-2026-4201", reason = "not used" },
]
```

**Good**

```toml
# docs/security/govulncheck-ignore.toml
ignore = [
    { id = "GO-2025-3910", reason = "C-0002: accepted until 2027-03-01" },
    { id = "GO-2026-4201", reason = "U-0003: component_not_present" },
]
```

```toml
# osv-scanner.toml
[[IgnoredVulns]]
id = "GO-2025-3910"
reason = "C-0002: accepted until 2027-03-01"
effectiveUntil = "2027-03-01"

[[IgnoredVulns]]
id = "GO-2026-4201"
reason = "U-0003: component_not_present"
```

Do not add an ignore to a scanner that already passes on the finding (for instance, when `govulncheck` reports no called symbol for a module-only `osv-scanner` hit). Report obsolete ignores during triage and remove them once authorized.

## VUL-08 first_seen never moves

SLA deadlines count from the earliest `first_seen` across matching records. `check-ledger.sh --today YYYY-MM-DD` sets the comparison date for both `first_seen` and `review_by`. Overwriting `first_seen` on re-import or opening a new row after a partial version bump resets the SLA clock and conceals risk age.

**Bad**: `golang.org/x/net` moved from `v0.36.0` to `v0.37.0`, GO-2025-3595 still applies, and intake opened a second row.

```text
GO-2025-3595	-	golang.org/x/net	v0.36.0	go.mod	govulncheck	2026-11-04	fixed	-	P2	U-0006	-	-	bumped
GO-2025-3595	-	golang.org/x/net	v0.37.0	go.mod	govulncheck	2026-12-19	new	-	-	-	-	-	-
```

**Good**: one row with updated `versions` and the original `first_seen`.

```text
GO-2025-3595	-	golang.org/x/net	v0.37.0	go.mod	govulncheck	2026-11-04	affected	-	P2	U-0006	-	-	v0.37.0 still affected; needs v0.38.0
```

## Pitfalls

- Creating one row per scanner so dashboards triple-count one advisory (VUL-05).
- Deleting a row after a fix instead of marking it `fixed`, erasing the audit trail (VUL-06).
- Writing `"not used"`, `"false positive"` or a person's name as an ignore `reason` without citing `C-NNNN` or `U-NNNN` (VUL-07).
- Extending an expired `review_by` date to silence `check-ledger.sh` instead of repeating triage (the `go-vuln-case` skill's VUL-47).
- Storing `./go.mod` or backslashes in `location` so a duplicate row escapes `go.mod` ignore checks (VUL-05, VUL-07).
