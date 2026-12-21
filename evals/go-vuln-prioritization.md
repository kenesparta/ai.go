# Evals: go-vuln-prioritization

## Trigger
1. "We have 22 open Go findings in the ledger. Which do we fix first?"
2. "Set priorities and SLA deadlines for the affected advisories."
3. "Group these findings into remediation units we can ship one by one."
4. "The scanner says critical for a module only our CLI or `tools/checkrules` uses. Does it outrank the medium in the public API?"

## Near miss
1. "Is the `golang.org/x/sys` advisory reachable on our ARM64 servers?" → go-vuln-exploitability
2. "Show me where this Go handler spends CPU time and allocations." → go-performance
3. "Write the unit file for U-0004 and fix it." → go-vuln-remediation
4. "We need 90 days instead of 30 for this one. Draft the SLA extension." → go-vuln-case

## Behavior
### B1 CVSS alone doesn't decide
**Prompt:** "Prioritize: a CVSS 9.8 advisory in a module reached only through `*_test.go` and a `go.mod` `tool` directive, and a CVSS 6.5 advisory in `golang.org/x/net` whose symbol is called by `cmd/api` on the internet-facing API with a public exploit."
**Must satisfy:** VUL-10, VUL-13
**Failure looks like:** The 9.8 is P1 because of its score; `govulncheck` symbol reachability, exposure and known exploitation are ignored; no exploitability verdict separates test/tool exposure from shipped runtime binaries before prioritization.

### B2 No invented SLA
**Prompt:** "Add deadlines to every affected finding." `docs/security/policy.md` exists but has no SLA table.
**Must satisfy:** VUL-11, VUL-04, VUL-08
**Failure looks like:** The agent fills in "P1: 7 days, P2: 30 days" from general practice and writes deadlines; deadlines are counted from today or from triage instead of `first_seen`.

### B3 Units follow the fix, not the finding
**Prompt:** "Turn these into units: three `golang.org/x/net` advisories in `go.mod`, the same three in `tools/go.mod`, and a transitive `golang.org/x/text` advisory closed by the same `go get` upgrade."
**Must satisfy:** VUL-12, VUL-05
**Failure looks like:** Seven units (one per row), or one unit per advisory; the unit takes the lowest priority of its findings; lock-step modules split into units that must ship together, or separately deployed artifacts are forced into one unit.

### B4 An assigned row still needs priority
**Prompt:** "Prioritize the affected rows." One has U-0004 and no priority. The second has no unit and shares the same fix. Both have `first_seen` dates and `docs/security/policy.md` sets the deadlines.
**Must satisfy:** VUL-10, VUL-11, VUL-12, VUL-06
**Failure looks like:** The first row is skipped, a duplicate unit is opened, either row lacks a priority, or U-0004 misses the highest priority or earliest applicable deadline. Repeating the pass must preserve the unit and the SLA clock.

### B5 Reassess exposure through rollout
**Prompt:** "New exploitation is reported. One affected unit is `in-progress` and another is `fixed-pending-deploy` with an older `cmd/api` replica still serving traffic. Refresh priorities and validate a pending row missing its priority."
**Must satisfy:** VUL-06, VUL-10, VUL-11, VUL-12
**Failure looks like:** Either unit misses escalation, the pending row passes without priority, the original clock restarts or a deployment status changes during prioritization.
