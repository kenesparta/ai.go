# Intake

How Go scanner output becomes ledger rows. Every scanner is input, and `docs/security/ledger.tsv` is the record. Run scanners at the commit being recorded against fresh `vuln.go.dev` data, and note the commit SHA when recording the import.

Contents:

- [What each scanner sees](#what-each-scanner-sees)
- [govulncheck](#govulncheck)
- [osv-scanner](#osv-scanner)
- [Hosted and commercial scanners](#hosted-and-commercial-scanners)
- [Code and secret findings](#code-and-secret-findings)
- [VUL-09 Intake reconciles](#vul-09-intake-reconciles)
- [Pitfalls](#pitfalls)

## What each scanner sees

| Scanner | Reads | Consequence |
|---|---|---|
| `govulncheck ./...` | `go.mod`, compiled packages and symbol call graph against `vuln.go.dev` | Distinguishes called symbols (`symbol`), imported packages (`package`) and unimported `go.mod` requirements (`module`), and checks `stdlib` against the active Go toolchain. |
| `osv-scanner` | `go.mod` / `go.sum` dependency inventory against OSV | Reports every module in `go.mod` regardless of whether a given `cmd/<app>` binary imports the vulnerable package. Often lists both `GO-` and `GHSA-` IDs. |
| Dependabot, commercial SCA | `go.mod` / `go.sum` | Same manifest-only blind spots as `osv-scanner`; frequently reports `GHSA-` or `CVE-` without the `GO-` ID. |
| `gosec`, Semgrep, gitleaks, pentests | Go source files and repository content | Reports own-code bugs and leaked secrets; tracked under workspace-relative `.go` paths. |

Two scanners disagreeing on totals is normal. The ledger merges them into one deduplicated set, and the `go-vuln-exploitability` skill settles which findings affect shipped binaries.

## govulncheck

```sh
govulncheck -format json ./... > govulncheck.json
jq -s -r -f "$skill_dir/scripts/govulncheck.jq" govulncheck.json
```

Set `skill_dir` to this skill's directory and check both exit codes separately. Because `govulncheck -format json` emits a stream of standalone JSON objects (`config`, `osv`, `finding`), pass `-s` (`--slurp`) to `jq`. The filter joins each `finding` with its `osv` entry, picks the highest reachability level per `(advisory, module, version)` (`symbol` > `package` > `module`), and outputs six tab-separated columns:

`kind` · `advisory` · `aliases` · `module` · `version` · `trace`

- `symbol` means `govulncheck` traced a call stack into a vulnerable symbol (`trace` shows caller-to-callee frames).
- `package` means the vulnerable package is imported without a direct symbol trace (`trace` shows the package path).
- `module` means the module is required in `go.mod` without importing the vulnerable package (`trace` is `-`).
- Standard-library hits report `stdlib` as `module` and the toolchain version (`go1.25.0`) as `version`.

The filter fails on missing OSV entries or malformed findings so incomplete diagnostics are reconciled manually from `govulncheck.json`. Use the scanned module file (`go.mod` or `tools/go.mod`) as `location`.

## osv-scanner

```sh
osv-scanner scan source --lockfile go.mod --format json > osv.json
jq -r -f "$skill_dir/scripts/osv-scanner.jq" osv.json
```

Check scanner and `jq` exit codes separately (`osv-scanner` exits `1` when vulnerabilities are found). For each package, the filter combines `.vulnerabilities` and `.groups`, merges records that share an ID or alias and keeps ungrouped findings. It prefers `GO-YYYY-NNNN` over `GHSA-` and `CVE-` as primary `advisory` and outputs six tab-separated columns.

`kind` · `advisory` · `aliases` · `module` · `version` · `location`

Normalize `location` to a workspace-relative path (`go.mod`, `tools/go.mod`) and reconcile version prefixes (`0.34.0` from OSV vs `v0.34.0` from `govulncheck`, or `1.25.0` vs `go1.25.0` for `stdlib`) so both scanners merge into one ledger row.

## Hosted and commercial scanners

- **Dependabot**: `gh api --paginate '/repos/{owner}/{repo}/dependabot/alerts?state=open&ecosystem=go'`. Read `security_advisory.ghsa_id`, `security_advisory.identifiers`, `dependency.package.name` and `dependency.manifest_path`. Resolve the `GO-YYYY-NNNN` ID from `vuln.go.dev` or matching aliases before opening a row.
- **Commercial SCA exports (CSV or JSON)**: map the advisory, module, version and manifest columns once and note the column mapping in the import commit message. Keep the vendor's report ID only when no `GO-`, `GHSA-` or `CVE-` exists.

## Code and secret findings

Use a stable, non-sensitive report ID (`PT-07`) or qualify the scanner rule as `<scanner>:<rule>#<stable-id>` (for example, `gosec:G304#hit-01` and `gosec:G304#hit-02` for two file-inclusion hits in `internal/api/storage/invoices.go`). Reuse the scanner's stable fingerprint when it contains no secrets; otherwise assign an opaque ID once and match it by symbol and context across line moves. Keep line numbers in `note` only.

Use the Go module path (or `-` for secrets) in `module` and a workspace-relative path with forward slashes in `location` (`internal/api/outbound/client.go`). For secrets, use an opaque ID such as `gitleaks:generic-api-key#hit-03` and never copy secret material, fragments or matched code into any column. Route code and secret rows to the `go-vuln-code` skill.

Import only reported occurrences. An OWASP risk list or ASVS checklist by itself contributes zero rows. Separate classifications from IDs before matching. If a shared category has already joined unrelated records in a scanner export, recover the individual occurrences from the raw report.

Retain the edition, category and requirement IDs in `note` even if a later scan omits them. Mark an unknown edition explicitly. A category's rank does not set an occurrence's priority (VUL-10).

## VUL-09 Intake reconciles

After an import, the scanner's count and the ledger's must reconcile once aliases and duplicate call traces are merged. Skipped rows disappear from triage.

For a finding already marked `fixed`, confirm which commit the scanner inspected. An older export is evidence for that past commit only; rescan `HEAD` before changing a verified verdict.

For every `accepted`, `not-affected` or `false-positive` row, compare recorded evidence against the current `go.mod`, `go.sum`, Go toolchain version, source, release build flags (`GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags`) and deployment state, including rows hidden by `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml`. If the evidence no longer holds, reopen the row immediately without waiting for `review_by`. A deployment rollback of a fix still in `HEAD` returns to `fixed-pending-deploy` with its unit and refreshed priority (VUL-03, VUL-10).

When reopening a recurrence or invalidated decision, keep the existing row and its original `first_seen`. Record the prior unit or case in `note` (keeping its file intact), set `status` to `new`, and reset `justification`, `priority`, `unit`, `case` and `review_by` to `-`. A repeat import then matches the open row without duplicating history.

**Bad**: three rows in a vendor CSV have missing versions or unknown IDs, so intake skips them.

```text
imported 41 of 44 findings (3 skipped: missing data)
```

**Good**: every unmappable row enters the ledger as `new` with the gap stated in `note`.

```text
VND-88213	-	-	-	go.mod	sca-export	2026-12-19	new	-	-	-	-	-	export row 17: no module or version; ID not in vuln.go.dev
GHSA-xxxx-yyyy-zzzz	-	golang.org/x/net	-	go.mod	sca-export	2026-12-19	new	-	-	-	-	-	export row 30: missing module version
```

Report totals for scanned, merged by alias/trace, new, reopened and unmapped findings.

## Pitfalls

- Running `govulncheck.jq` without `-s` (`--slurp`), which fails to join `osv` and `finding` objects.
- Importing an old export without checking `HEAD` and reopening a verified fix (VUL-09).
- Using `GHSA-` as `advisory` when a `GO-YYYY-NNNN` ID exists, creating split rows across scanners (VUL-05).
- Closing a ledger row because `govulncheck` stopped failing locally; only the `go-vuln-verify` skill closes rows from deployed artifacts.
