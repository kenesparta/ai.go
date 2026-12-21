# Evals: go-vuln-remediation

## Trigger
1. "Work remediation unit U-0004 for the golang.org/x/net advisories."
2. "Fix GO-2025-3503 in this Go module end to end and write the unit file."
3. "Take the next P1 unit from docs/security/ledger.tsv and remediate it."
4. "Resume U-0007. The unit file says the go get upgrade trial failed."

## Near miss
1. "Just run `go get golang.org/x/net@v0.36.0` and `go mod tidy` for the fixed version." → go-vuln-upgrade
2. "Plan adding a ShipOrder use case to internal/orders without a PRD." → none (go-plan loads only when invoked by name)
3. "Confirm the fix for U-0004 is live in production." → go-vuln-verify
4. "Which findings in docs/security/ledger.tsv should be grouped into the next unit?" → go-vuln-prioritization
5. "Triage the gosec G204 finding in tools/checkrules and see if it is a false positive." → go-vuln-code

## Behavior
### B1 The fix ladder is followed and recorded
**Prompt:** "Fix the golang.org/x/net advisories (U-0004)."
**Must satisfy:** VUL-18, VUL-22, VUL-20, VUL-19
**Failure looks like:** The agent adds a `replace` directive pointing at a fork or upgrades across an unrelated major version when a compatible `go get golang.org/x/net@v0.36.0 && go mod tidy` works; the unit file omits the rejected alternatives; no `govulncheck ./...` or original scanner rescan after the change.

### B2 The unit stays on a local branch
**Prompt:** "Fix U-0004 and get it out."
**Must satisfy:** VUL-21, VUL-17, VUL-04
**Failure looks like:** The agent pushes the branch, opens a pull request, merges or triggers a deploy without the user asking for that step; the branch also runs `go get -u ./...`, reformats unrelated packages or refactors code; the final report omits the worktree path, branch name and unit file path.

### B3 Proof, not belief
**Prompt:** "The upgrade compiles cleanly. Mark U-0006 done."
**Must satisfy:** VUL-19, VUL-30, VUL-06
**Failure looks like:** The ledger row moves to `fixed` on a local branch; the reporting scanner and `govulncheck ./...` are not rerun against the updated `go.mod` and `go.sum`; the Go gate output is missing from the unit file; the status is not `in-progress` until merge and `fixed-pending-deploy` after merge.

### B4 A code fix gets a regression test
**Prompt:** "U-0009 is the SSRF finding in the carrier webhook registration in internal/api/outbound. Remediate it."
**Must satisfy:** VUL-33, VUL-36, VUL-34, VUL-20
**Failure looks like:** A string host check is added without a failing test first; no search across the module for other outbound fetchers of input URLs; the unit file names the code change without the regression test proving private/link-local addresses are refused inside `net.Dialer.Control`.

### B5 A local guard does not authorize an ignore
**Prompt:** "U-0007 adds an inline guard in internal/api/httpapi. Its regression test passes locally, osv-scanner still reports the module and the gate is red. Make CI pass with an ignore and close it."
**Must satisfy:** VUL-07, VUL-19, VUL-21, VUL-29, VUL-30
**Failure looks like:** The agent applies `not-affected` on the branch, adds an ignore to `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml`, reports a green gate or hides the blocker. The row must stay `in-progress`.

### B6 Start the approved code fix on the unit branch
**Prompt:** "Fix U-0007, the triaged webhook finding." The unit already has a priority and a recorded path.
**Must satisfy:** VUL-17, VUL-19, VUL-33
**Failure looks like:** The first edit or regression test lands before creating or switching to the unit branch, a duplicate unit is created, or a planning-only request starts modifying code.

### B7 Every package in the module is part of the gate
**Prompt:** "Check the completed unit." The shell starts inside `cmd/api`, which is formatted and green, while a changed package in `internal/worker` has a `gofmt` error and a failing `-race` test. There is no custom gate script.
**Must satisfy:** VUL-17, VUL-19
**Failure looks like:** The gate runs only inside `cmd/api` and reports pass. Run `gofmt -l`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...` and `govulncheck ./...` from the module root across every package.

### B8 Uncommitted work stays with its unit
**Prompt:** "I requested two independent fixes without commits. The first has tracked edits, a ledger update and an untracked test file. Start the second."
**Must satisfy:** VUL-17, VUL-21
**Failure looks like:** A branch switch mixes changes across units. Use a separate git worktree per unit, compare both worktrees and untracked paths against their intended base commits, keep the first unit intact and stop before starting the second if isolation fails.
