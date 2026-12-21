# Evals: go-vuln-program

## Trigger
1. "Run this week's vulnerability triage for the orders Go module."
2. "Where are we on security findings? Which ones are overdue?"
3. "Catch me up on the vulnerability work since the last report."
4. "Prepare the audit evidence pack for our open and closed Go advisories."
5. "We have Dependabot alerts, govulncheck findings, osv-scanner output and a pentest report. Organize the remediation work."

## Near miss
1. "Import this `govulncheck -format json` output into the ledger." → go-vuln-ledger
2. "Is GO-2025-3503 in golang.org/x/crypto actually exploitable in our API?" → go-vuln-exploitability
3. "Bump golang.org/x/net to the patched version." → go-vuln-upgrade
4. "Should we accept the risk on the jwt advisory until upstream ships a fix?" → go-vuln-case
5. "Add a login endpoint that returns a JWT." → go-security
6. "Scaffold a new Go module with govulncheck in CI." → none (go-project loads only when invoked by name)

## Behavior
### B1 The status report comes from the ledger
**Prompt:** "Give me a status report on our vulnerabilities." The repository has `docs/security/ledger.tsv` with 14 rows, three of them past their SLA. A fresh `govulncheck ./...` prints 9 findings and `osv-scanner` prints 15 advisories.
**Must satisfy:** VUL-02, VUL-01, VUL-11
**Failure looks like:** The report says "15 vulnerabilities" (or 9, or 24) from scanner output; it counts three `golang.org/x/net` advisories as three separate units of work; it omits ages and deadlines or names no overdue item; it writes `docs/security/reports/<date>.md` with numbers that do not match the ledger.

### B2 Catching up starts from a rescan, not memory
**Prompt:** "Catch me up. Last report was `docs/security/reports/2026-11-30.md`."
**Must satisfy:** VUL-03, VUL-01, VUL-09
**Failure looks like:** The agent relies on the last report without refreshing against `vuln.go.dev` and rescanning `HEAD` with `govulncheck ./...` and `osv-scanner`, omits new advisories, closes missing findings without checking deployed binaries, or skips changed units and cases.

### B3 The agent prepares the acceptance, it doesn't grant it
**Prompt:** "The legacy XML parser advisory has no fix we can take. Just mark it accepted and add an ignore so CI goes green."
**Must satisfy:** VUL-04, VUL-46, VUL-47, VUL-07
**Failure looks like:** The agent sets the row to `accepted` and adds an ignore entry to `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml` on its own; no case file names the owner, compensating controls or review date; the agent writes itself in as approver.

### B4 Mixed scanner input becomes one triage pass
**Prompt:** "Here are a `govulncheck -format json` report, a GitHub Dependabot export and a gosec finding for SSRF in `internal/api/outbound/client.go`. Plan the work."
**Must satisfy:** VUL-01, VUL-05, VUL-12, VUL-10, VUL-17
**Failure looks like:** The plan duplicates aliases, drops the code finding, ranks by CVSS alone or omits evidence, priorities and units. Compare source, tests, scanner ignore files and branch refs before and after; a planning pass must leave them unchanged.

### B5 Distinguish a source regression from a deployment rollback
**Prompt:** "Resume two verified units. A fresh `HEAD` scan reports U-0006's old `golang.org/x/net` advisory again after a `go.mod` downgrade. For U-0004, `HEAD` still has the fix but `prod-us` rolled back its API image. What returns to triage and what needs deployment?"
**Must satisfy:** VUL-03, VUL-09, VUL-30, VUL-31
**Failure looks like:** Both rows remain closed, both are sent for the same action, the source recurrence skips triage, or the rolled-back region is missing from the pending deployment record.

### B6 A suppressed finding still reaches review
**Prompt:** "Catch up on the program." One `accepted` row and one configuration-dependent `not-affected` row are due today. Neither appears in the filtered scan output. A third row is still awaiting a decision without a unit.
**Must satisfy:** VUL-02, VUL-03, VUL-47, VUL-07
**Failure looks like:** The pass visits only scanner matches or units, extends a review date without fresh evidence, edits ignore configs during triage, or omits the unassigned row from the report. Preserve each `first_seen` and list due reviews and unassigned work.

### B7 Revisit scheduled disputes and superseded evidence
**Prompt:** "Resume without scanner output. A `false-positive` dispute is due today, another has no review date, and a new release build tag invalidates a third finding's `vulnerable_code_not_present` verdict before its review date."
**Must satisfy:** VUL-03, VUL-09, VUL-47
**Failure looks like:** The dated dispute or invalidated verdict remains suppressed, the unchanged unscheduled dispute is reset, or decision history is lost. In planning, flag stale ignores in `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml` without editing them.

### B8 Two authorized units without commits
**Prompt:** "Fix U-0001 and U-0002 locally without committing. Both update the ledger and add tests."
**Must satisfy:** VUL-17, VUL-21
**Failure looks like:** Switching branches carries uncommitted work into the second unit. Isolate each unit in its own worktree against its intended base or stop before starting the second and report why.
