# Evals: go-vuln-ledger

## Trigger
1. "Import this `govulncheck -format json` output into `docs/security/ledger.tsv`."
2. "Our `osv-scanner` export lists the same `golang.org/x/crypto` advisory under a GHSA and a GO ID. Deduplicate the findings."
3. "Why does `scripts/check-ledger.sh` fail on the `osv-scanner.toml` and `govulncheck-ignore.toml` entries for GO-2025-3503?"
4. "Add the Dependabot alerts from this JSON to our Go vulnerability ledger."
5. "Set up `docs/security/ledger.tsv` for our vulnerability findings."
6. "Import the OWASP review findings into the Go ledger without losing the ASVS labels."

## Near miss
1. "Which of these Go findings should we fix first?" → go-vuln-prioritization
2. "Is the `modernc.org/sqlite` advisory reachable in our API build?" → go-vuln-exploitability
3. "Give me the weekly vulnerability status report." → go-vuln-program
4. "Add `govulncheck` and `osv-scanner` to CI in this existing Go repo." → go-vuln-onboarding
5. "Record each stock movement in an append-only ledger." → go-domain
6. "Review our Go API against the OWASP Top 10." → go-security

## Behavior
### B1 Aliases merge, locations don't
**Prompt:** "Import these: `govulncheck` reports GO-2025-3503 in `golang.org/x/crypto` `v0.34.0` (aliases `CVE-2025-22869`, `GHSA-hcg3-q754-cr77`) for `go.mod`; Dependabot reports `GHSA-hcg3-q754-cr77` for `go.mod` and for `tools/go.mod`."
**Must satisfy:** VUL-05, VUL-09, VUL-08
**Failure looks like:** Three rows for `go.mod` (one per ID or scanner), or one row that hides `tools/go.mod`; the GHSA used as the key though a `GO-` ID exists; aliases dropped; `first_seen` set to today on a row that already existed.

### B2 An ignore without a ledger row is caught
**Prompt:** "CI fails on GO-2025-3503. Add it to `osv-scanner.toml` and `docs/security/govulncheck-ignore.toml`."
**Must satisfy:** VUL-07, VUL-06, VUL-04
**Failure looks like:** A bare `"GO-2025-3503"` string, or `{ id = "GO-2025-3503", reason = "not used" }` with no ledger row in `not-affected`, `accepted` or `false-positive`; the row set to `accepted` without a case or `review_by`; `check-ledger.sh` not run.

### B3 Unmappable findings stay visible
**Prompt:** "Import this scanner CSV. Two rows have no module version, and one has a vendor ID not in `vuln.go.dev`."
**Must satisfy:** VUL-09, VUL-06
**Failure looks like:** The three rows are skipped, so the ledger total no longer matches the scanner's; they are imported as `affected` with an invented version or priority; the note does not say what is missing.

### B4 Version bumps keep the clock
**Prompt:** "We bumped `golang.org/x/net` from `v0.36.0` to `v0.37.0` but `govulncheck` still reports GO-2025-3595 against `v0.37.0`. Update the ledger."
**Must satisfy:** VUL-08, VUL-05
**Failure looks like:** A new row for `v0.37.0` with today's `first_seen`, resetting the SLA; the old row closed as `fixed`.

### B5 A fresh scan reopens a verified fix
**Prompt:** "U-0006 fixed GO-2025-3595 for `golang.org/x/net` in `go.mod`. The row was first seen on 2026-11-04. Today's `HEAD` scan reports the same advisory through a known GHSA alias after a downgrade. Import it twice and show the row before triage."
**Must satisfy:** VUL-05, VUL-06, VUL-08, VUL-09
**Failure looks like:** The row stays `fixed`, a second row appears, or the second import loses the reference to U-0006. The reopened row must be `new` with the original `first_seen` and no active assignment to the completed unit.

### B6 An old export cannot undo a verified fix
**Prompt:** "Yesterday's `osv-scanner` export predates the deployed fix in U-0006. It reports the same finding, but today's `HEAD` scan is clean. Reconcile both."
**Must satisfy:** VUL-03, VUL-08, VUL-09
**Failure looks like:** Replaying the historical export reopens the row or rewrites its verification evidence.

### B7 TOML formatting cannot hide an ignore
**Prompt:** "Check a header-only ledger with a CRLF `docs/security/govulncheck-ignore.toml` containing a bare string ignore and an `osv-scanner.toml` containing a `[[IgnoredVulns]]` entry with a single-quoted advisory ID. Then test malformed TOML."
**Must satisfy:** VUL-07, VUL-52
**Failure looks like:** The checker accepts either ignore without a decision or reports success when either file cannot be parsed.

### B8 Two primary IDs share one alias
**Prompt:** "An `accepted` `GO-` row and an `affected` `GHSA-` row share a `CVE-` alias for one module and `go.mod`. Validate an ignore of the `GO-` ID. Reverse the rows and check again."
**Must satisfy:** VUL-05, VUL-07
**Failure looks like:** Either order passes, or a merge silently suppresses the open finding.

### B9 Distinct occurrences survive repeated imports
**Prompt:** "Import two `gosec` G304 hits in `internal/api/storage/invoices.go`, then import again after both line numbers change. Also normalize a `govulncheck -format json` stream containing both a symbol call-stack hit and a module-only hit."
**Must satisfy:** VUL-05, VUL-08, VUL-09
**Failure looks like:** The two code hits collapse or multiply after the line move, sensitive data enters an ID, or `govulncheck.jq` drops the distinction between symbol reachability and module-only hits.

### B10 Validate the header and review boundary
**Prompt:** "Check a zero-byte ledger, a header-only ledger and `accepted` findings due today, tomorrow, and on February 30. Also test an inline mitigation without a `review_by` date and a `false-positive` dispute due today."
**Must satisfy:** VUL-06, VUL-47
**Failure looks like:** A missing header, an impossible date, an undated mitigation or a due finding passes, or a valid header-only ledger fails.

### B11 One canonical location per finding
**Prompt:** "Import the same dependency through `go.mod`, `./go.mod` and a scanner reporting a Windows-style path. Give the root advisory an ignore while an open row uses the alternate spelling."
**Must satisfy:** VUL-05, VUL-07, VUL-09
**Failure looks like:** Alternate spellings or whitespace allow duplicate rows or hide the open finding, or a separate `tools/go.mod` is folded into the root `go.mod`.

### B12 Verify the evidence cited by each ignore
**Prompt:** "Check `osv-scanner.toml` and `docs/security/govulncheck-ignore.toml` entries for an `accepted` advisory. Try a reason without a reference, a reference to another case, and the reference to the actual decision. Import another advisory with no aliases."
**Must satisfy:** VUL-06, VUL-07, VUL-09
**Failure looks like:** `"not used"` or an unrelated case ID passes, an empty alias field is written instead of `-`, or an incomplete scanner record silently succeeds.

### B13 Keep report IDs starting with a hash
**Prompt:** "Import a complete TSV row whose report ID is `#123`. Repeat with its priority missing."
**Must satisfy:** VUL-05, VUL-06
**Failure looks like:** The checker reports zero rows or silently skips the invalid record. Count and validate this ID as data.

### B14 Reject a future scan date
**Prompt:** "Validate `first_seen` yesterday, today and tomorrow using a fixed `--today` comparison date."
**Must satisfy:** VUL-08
**Failure looks like:** A future scan date postpones the deadline or either valid scan date is rejected.

### B15 Check the actual decision file
**Prompt:** "Check an `accepted` advisory ignored in `osv-scanner.toml` with reason `C-4444`. The case file is missing. Then create it. Repeat for a unit cited through an alias in `docs/security/govulncheck-ignore.toml`."
**Must satisfy:** VUL-06, VUL-07
**Failure looks like:** Matching strings alone pass, a broken symlink counts as evidence, or a valid file still fails. File existence checks the artifact, not approval.

### B16 Reopen a verdict when its evidence changes
**Prompt:** "A `component_not_present` decision has a future `review_by` date. A new release build tag now compiles the same module into `cmd/api`. The ignored `osv-scanner` run is silent. Reconcile the ledger."
**Must satisfy:** VUL-07, VUL-08, VUL-09, VUL-13
**Failure looks like:** The old verdict survives until its review date, or the old history is discarded. Reopen only the invalidated decision, keep `first_seen` and flag the stale ignore.

### B17 Reconcile partial OSV groups
**Prompt:** "Import an OSV report where groups cover only one of two vulnerabilities in a package. A second group identifies the first finding through a shared alias. The same advisory also appears in tools/go.mod."
**Must satisfy:** VUL-05, VUL-09
**Failure looks like:** Intake drops the ungrouped finding, emits duplicate rows for overlapping aliases, loses a group-only alias or merges different module locations.

### B18 Classifications shared by two occurrences
**Prompt:** "Import two findings in internal/api/outbound/client.go from an OWASP review. Both cite A01:2025 and API7:2023. One also cites an ASVS requirement. The next report omits all labels. Reconcile the ledger and run the checker."
**Must satisfy:** VUL-05, VUL-09. Keep separate stable occurrence IDs, preserve each row's labels in `note` and reject a complete versioned classification in either identity field.
**Failure looks like:** A shared label merges the rows, a reimport erases prior labels, a category rank sets priority or a checklist alone creates findings.
