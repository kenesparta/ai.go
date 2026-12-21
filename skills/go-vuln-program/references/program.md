# Running the program

A pass in detail, the report and evidence pack templates, and the four program rules with examples.

Contents:

- [VUL-01 The ledger is the state](#vul-01-the-ledger-is-the-state)
- [VUL-02 Report from the ledger](#vul-02-report-from-the-ledger)
- [VUL-03 Resume from evidence](#vul-03-resume-from-evidence)
- [VUL-04 People decide](#vul-04-people-decide)
- [Report template](#report-template)
- [Evidence pack](#evidence-pack)
- [Pitfalls](#pitfalls)

## VUL-01 The ledger is the state

The program runs in one agent with many skills. No agent hands work to another, so the hand-off between steps is the files. A tracker or wiki can mirror the ledger, for example one ticket per unit, but it is never the place where a status changes first.

**Bad**: the pass ends with a chat summary ("x/net fixed, jwt accepted, I'll look at x/crypto next time"), and `docs/security/ledger.tsv` still says `new` for all three.

**Good**: the pass ends with the ledger updated and validated with `check-ledger.sh`.

```text
GO-2025-3595	CVE-2025-22872,GHSA-vvgc-356p-c3xw	golang.org/x/net	v0.36.0	go.mod	govulncheck,osv-scanner	2026-12-02	in-progress	-	P1	U-0004	-	-	branch vuln/U-0004-x-net
GO-2025-3910	CVE-2025-41200,GHSA-q8w2-74pg-36hr	github.com/example/legacyxml	v1.4.2	go.mod	osv-scanner	2026-12-02	affected	-	P3	-	C-0002	-	acceptance proposed in C-0002, awaiting decision
GO-2025-3503	CVE-2025-22869,GHSA-hcg3-q754-cr77	golang.org/x/crypto	v0.34.0	go.mod	osv-scanner	2026-12-19	new	-	-	-	-	-	-
```

## VUL-02 Report from the ledger

The same Go repository can show 9 findings in `govulncheck ./...`, 15 in `osv-scanner` and 24 in a hosted SCA dashboard. None of those numbers is the amount of work. Count ledger rows by status and priority, units by state, and age against the policy's deadlines.

**Bad**

```text
Status: 15 vulnerabilities (osv-scanner). 3 are golang.org/x/net. Working on it.
```

**Good**

```text
Open: 8 findings total. Seven are in 3 units, one is unassigned.
P1: U-0004 (golang.org/x/net, 3 findings), due 2026-12-16, OVERDUE by 3 days.
P2: U-0005 (stdlib go1.25.0 -> go1.25.2, 2 findings), due 2027-01-02.
P3: U-0006 (golang.org/x/text, 2 findings), due 2027-02-01.
Awaiting decision: C-0002 (github.com/example/legacyxml acceptance), proposed 2026-12-10.
Not affected: 2 (modernc.org/sqlite component_not_present in cmd/api; golang.org/x/crypto/ssh vulnerable_code_not_present).
Closed since 2026-11-30: 3 (U-0002 verified in production via go version -m on 2026-12-12).
```

## VUL-03 Resume from evidence

Catching up after a gap:

1. Read `docs/security/policy.md`, `docs/security/ledger.tsv` and the latest file in `docs/security/reports/`.
2. Rescan at `HEAD` with every scanner the policy names (`govulncheck -format json ./...` fetching fresh `vuln.go.dev` data, plus `osv-scanner` when configured).
3. Match rows by key and alias. Report previously unseen findings and recurrences separately. A `fixed` finding reported again on `HEAD` reopens as `new` (VUL-09). A finding that disappeared from `HEAD` still needs deployment verification through the `go-vuln-verify` skill.
4. Inspect committed changes with `git log --since=<report date> -- docs/security/ go.mod go.sum`. Also check `git worktree list` for uncommitted units and reconcile only the rows each unit owns. Check deployment records for rollbacks, even for previously verified units. If a region lost a verified change that remains in source, retain the unit, record the region and return the row to `fixed-pending-deploy`. Clear its justification and review date. Reassess its priority and policy deadline from the original `first_seen` (VUL-10, VUL-11). Remove obsolete ignores from `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml` only when a configuration change is authorized. For planning-only requests, report any required removal and failing validation.
5. Recheck the module version, Go toolchain version, source, release build flags (`GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags`), controls and actual deployment behind every exception. Reopen an invalidated decision immediately, even when the next scheduled review is in the future. Include scheduled `false-positive` disputes in the same review as `accepted` and `not-affected` verdicts. Preserve previous evidence in the unit or case.
6. Refresh priorities and deadlines for every `affected`, `in-progress` and `fixed-pending-deploy` finding. List units waiting on deploy, cases waiting on a person and reviews due today or earlier, including those absent from filtered scans. Retain due reviews in the report until reassessed. Check open `replace` fork removal triggers against upstream releases.

**Bad**: "Last time we were fixing `golang.org/x/net` and `stdlib`; continuing with `stdlib`." No rescan, so the `vuln.go.dev` advisory published yesterday against `golang.org/x/text` is missed.

**Good**: "Rescanned `HEAD` (a1b2c3d) against `vuln.go.dev` with `govulncheck` and `osv-scanner`: 1 new finding (`golang.org/x/text`, GO-2026-4312), 0 gone. U-0004 was merged on 2026-12-17 and is `fixed-pending-deploy`. C-0002 is still awaiting a decision."

## VUL-04 People decide

The agent can do everything up to a decision: gather the evidence, write the options and recommend one. Accepting a risk, setting the SLA table, changing what is in scope, and any push, merge or deploy belong to a person. `docs/security/policy.md` names who may decide.

**Bad**: "No release fixes `github.com/example/legacyxml`, so I marked it `accepted` and added it to `osv-scanner.toml` and `docs/security/govulncheck-ignore.toml`. CI is green."

**Good**: "No release fixes `github.com/example/legacyxml`. I opened C-0002 with the options (accept until upstream releases or replace it with stdlib `encoding/xml`), the evidence that only trusted internal fixtures reach it, and a recommendation to accept until 2027-03-01. It needs a decision from the owner named in `policy.md`. Until then the row stays `affected` and CI keeps failing on it."

## Report template

`docs/security/reports/<YYYY-MM-DD>.md`, generated from the ledger and the unit and case files:

```markdown
# Vulnerability report <YYYY-MM-DD>

Scanned: <commit> with <scanners> (vuln.go.dev fetched <date>). Ledger: <n> rows.

## Overdue
| Unit or finding | Priority | Findings | Due | Days over | Blocked on |
|---|---|---|---|---|---|

## Open units
| Unit | Priority | Findings | Status | Due |
|---|---|---|---|---|

## Findings without a unit
| Advisory | Module and location | Status | First seen | Priority | Due or missing information |
|---|---|---|---|---|---|

## Reviews due
| Finding | Unit or case | Review date | Evidence to refresh |
|---|---|---|---|

## Awaiting a decision
| Case | Question | Proposed | Decider (from policy.md) |
|---|---|---|---|

## Changed since <last report>
New findings, closed findings (with the verification evidence), changed verdicts.
```

## Evidence pack

When an auditor asks for the program's evidence (PCI DSS 6.3.3, SOC 2 and similar), the pack is a report plus, for every finding in the period:

- detection: `first_seen`, the scanner, and the commit scanned
- verdict: status, OpenVEX justification, and the evidence in its unit or case
- fix: the unit, the commit that fixed it and the Go gate result (`gofmt`, `go vet`, `golangci-lint`, `checkrules`, `go test -race`)
- verification: the deployed binary (`go version -m` / `govulncheck -mode binary` or matching SBOM), the environment and the date it was proved (`go-vuln-verify`)
- or the decision: the case, who decided, when, the compensating controls and the review date

Link the files and do not copy them: the pack must match the ledger at the commit it names.

## Pitfalls

- Reporting a scanner's total as the program's backlog (VUL-02).
- Changing status only in an external ticket tracker so the ledger and tracker disagree (VUL-01).
- Resuming from the previous report's text without rescanning `HEAD` against `vuln.go.dev` (VUL-03).
- Starting fixes during a triage pass before priorities exist, so a P3 runs while a P1 waits (follow the workflow order).
- Interrupting the user for every decision one by one instead of collecting them into the summary unless one blocks everything else (VUL-04).
