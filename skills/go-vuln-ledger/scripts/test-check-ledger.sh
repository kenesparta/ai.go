#!/usr/bin/env bash
# Regression tests for check-ledger.sh, govulncheck.jq and osv-scanner.jq:
# valid ledgers and ignores pass, and each broken ledger, ignore or scanner record
# fails with a message naming its rule or fix.
#
# Usage: test-check-ledger.sh
#
# Runs under bash 3.2 (macOS) and Linux with Python 3.11+ and jq. Writes only to a temporary directory.

set -u

HERE="$(cd "$(dirname "$0")" && pwd -P)"
CHECK="$HERE/check-ledger.sh"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/test-check-ledger.XXXXXX")" || exit 1
trap 'rm -rf "$WORK"' EXIT
TODAY="2026-12-19"
HEADER="advisory	aliases	module	versions	location	scanners	first_seen	status	justification	priority	unit	case	review_by	note"
failures=0
cases=0

# A workspace with the given ledger rows (one argument per row, tab-separated).
workspace() {
  local dir="$WORK/$1" row
  shift
  mkdir -p "$dir/docs/security/cases" "$dir/docs/security/units"
  printf '%s\n' "$HEADER" > "$dir/docs/security/ledger.tsv"
  for row in "$@"; do printf '%s\n' "$row" >> "$dir/docs/security/ledger.tsv"; done
  printf '%s' "$dir"
}

expect_pass() {
  local name="$1" dir="$2" count="${3:-}" out
  cases=$((cases + 1))
  if ! out="$("$CHECK" --root "$dir" --today "$TODAY" 2>&1)"; then
    printf 'FAIL %s: expected success, got:\n%s\n' "$name" "$out"
    failures=$((failures + 1))
  elif [ -n "$count" ] && [ "$out" != "ledger ok: $count row(s)" ]; then
    printf 'FAIL %s: expected %s rows, got %s\n' "$name" "$count" "$out"
    failures=$((failures + 1))
  fi
}

expect_fail() {
  local name="$1" dir="$2" needle="$3" out
  cases=$((cases + 1))
  if out="$("$CHECK" --root "$dir" --today "$TODAY" 2>&1)"; then
    printf 'FAIL %s: expected failure, got success\n' "$name"
    failures=$((failures + 1))
  elif ! printf '%s' "$out" | grep -qF -- "$needle"; then
    printf 'FAIL %s: expected "%s" in:\n%s\n' "$name" "$needle" "$out"
    failures=$((failures + 1))
  fi
}

T="$(printf '\t')"
row() { local IFS="$T"; printf '%s' "$*"; }

ACCEPTED="$(row GO-2025-3910 CVE-2025-41200,GHSA-q8w2-74pg-36hr github.com/example/legacyxml v1.4.2 go.mod osv-scanner 2026-12-02 accepted - P3 - C-0002 2027-03-01 'internal fixtures only')"
NOT_AFFECTED="$(row GO-2026-4201 - modernc.org/sqlite v1.34.0 go.mod osv-scanner 2026-12-02 not-affected component_not_present - U-0003 - - 'absent from cmd/api')"
IN_PROGRESS="$(row GO-2025-3595 CVE-2025-22872,GHSA-vvgc-356p-c3xw golang.org/x/net v0.36.0 go.mod govulncheck,osv-scanner 2026-12-02 in-progress - P1 U-0004 - - -)"
CODE="$(row gosec:G304#hit-01 - example.com/orders - internal/api/outbound/client.go gosec 2026-12-10 affected - P2 - - - 'line 40')"

# Valid ledger with both osv-scanner.toml and docs/security/govulncheck-ignore.toml.
dir="$(workspace valid "$ACCEPTED" "$NOT_AFFECTED" "$IN_PROGRESS" "$CODE")"
touch "$dir/docs/security/cases/C-0002.md" "$dir/docs/security/units/U-0003.md"
cat > "$dir/osv-scanner.toml" <<'EOF'
[[IgnoredVulns]]
id = "GO-2025-3910"
reason = "C-0002: accepted until 2027-03-01" # trailing comment
effectiveUntil = "2027-03-01"

[[IgnoredVulns]]
id = "GO-2026-4201"
reason = "U-0003: component_not_present"
ignoreUntil = 2027-06-01
EOF
cat > "$dir/docs/security/govulncheck-ignore.toml" <<'EOF'
ignore = [
    { id = "GHSA-q8w2-74pg-36hr", reason = "C-0002: accepted until 2027-03-01" },
    { id = "GO-2026-4201", reason = "U-0003: component_not_present" },
]
EOF
expect_pass "valid ledger and ignores" "$dir" 4

# Hash report IDs are treated as data rows, not comments.
dir="$(workspace hash-id "${CODE/gosec:G304#hit-01/#123}")"
expect_pass "hash report ID is counted" "$dir" 1
dir="$(workspace hash-invalid "$(row '#123' - example.com/orders - internal/api/outbound/client.go gosec 2026-12-10 affected - - - - - -)")"
expect_fail "hash report ID is checked" "$dir" "affected needs a priority"

# Missing and symlinked evidence files.
dir="$(workspace missing-case "${ACCEPTED/C-0002/C-4444}")"
cat > "$dir/osv-scanner.toml" <<'EOF'
[[IgnoredVulns]]
id = "GO-2025-3910"
reason = "C-4444: accepted"
EOF
expect_fail "missing case file" "$dir" "cases/C-4444.md"
touch "$dir/docs/security/cases/C-4444.md"
expect_pass "case file restored" "$dir"

dir="$(workspace missing-unit "$(row GO-2026-4201 GHSA-example modernc.org/sqlite v1.34.0 go.mod osv-scanner 2026-12-02 not-affected component_not_present - U-0003 - - -)")"
printf 'ignore = [{ id = "GHSA-example", reason = "U-0003: absent" }]\n' > "$dir/docs/security/govulncheck-ignore.toml"
ln -s missing.md "$dir/docs/security/units/U-0003.md"
expect_fail "alias ignore and dangling evidence file" "$dir" "units/U-0003.md"
touch "$dir/docs/security/units/missing.md"
expect_pass "alias ignore with resolved unit" "$dir"

# Escaping symlink evidence file rejected.
dir="$(workspace escape-symlink "$ACCEPTED")"
touch "$WORK/outside.md"
ln -s "$WORK/outside.md" "$dir/docs/security/cases/C-0002.md"
printf 'ignore = [{ id = "GO-2025-3910", reason = "C-0002" }]\n' > "$dir/docs/security/govulncheck-ignore.toml"
expect_fail "evidence symlink outside workspace" "$dir" "cases/C-0002.md"

dir="$(workspace pending-no-priority "$(row GO-2025-3595 - golang.org/x/net v0.36.0 go.mod govulncheck 2026-12-02 fixed-pending-deploy - - U-0004 - - -)")"
expect_fail "pending deployment needs priority" "$dir" "fixed-pending-deploy needs a priority"

# Header and empty-file checks.
dir="$(workspace header-only)"
expect_pass "header-only ledger" "$dir" 0
: > "$dir/docs/security/ledger.tsv"
expect_fail "zero bytes" "$dir" "the header must be the 14 tab-separated columns"

# Date, review_by and first_seen boundaries.
dir="$(workspace due-today "${ACCEPTED/2027-03-01/$TODAY}")"
expect_fail "accepted due today" "$dir" "review_by $TODAY"
dir="$(workspace due-today-mitigation "$(row GO-2025-3595 - golang.org/x/net v0.36.0 go.mod govulncheck 2026-12-02 not-affected inline_mitigations_already_exist P1 U-0004 - "$TODAY" 'guard')")"
expect_fail "mitigation due today" "$dir" "review_by $TODAY"
dir="$(workspace missing-review "${NOT_AFFECTED/component_not_present/inline_mitigations_already_exist}")"
expect_fail "mitigation missing review" "$dir" "needs a review_by date"
dir="$(workspace due-dispute "$(row GO-2026-0001 - example.com/pkg v1.0.0 go.mod osv-scanner 2026-12-02 false-positive - - - C-0001 "$TODAY" 'replace fork')")"
expect_fail "scheduled dispute due today" "$dir" "review_by $TODAY"
dir="$(workspace no-dispute-date "$(row GO-2026-0001 - example.com/pkg v1.0.0 go.mod osv-scanner 2026-12-02 false-positive - - - C-0001 - 'replace fork')")"
expect_pass "no review scheduled for a dispute" "$dir"
dir="$(workspace tomorrow "${ACCEPTED/2027-03-01/2026-12-20}")"
expect_pass "tomorrow" "$dir"
TODAY=2026-02-29 expect_fail "invalid comparison date" "$dir" "--today"
dir="$(workspace leap-day "${ACCEPTED/2027-03-01/2028-02-29}")"
expect_pass "valid leap day" "$dir"
for invalid in 2027-02-29 2027-19-39 2028-02-30 2027-01-00; do
  dir="$(workspace "bad-$invalid" "${ACCEPTED/2027-03-01/$invalid}")"
  expect_fail "invalid calendar date $invalid" "$dir" "review_by"
done
dir="$(workspace bad-first "${CODE/2026-12-10/2026-11-31}")"
expect_fail "invalid first_seen" "$dir" "first_seen"
for first in 2026-12-18 "$TODAY"; do
  dir="$(workspace "first-$first" "${CODE/2026-12-10/$first}")"
  expect_pass "first seen on $first" "$dir"
done
dir="$(workspace future-first "${IN_PROGRESS/2026-12-02/2026-12-20}")"
expect_fail "first seen tomorrow" "$dir" "after $TODAY"

# Alias collisions across GO-, GHSA- and CVE- IDs.
left="$(row GO-2025-3910 CVE-2025-41200 github.com/example/legacyxml v1.4.2 go.mod osv-scanner 2026-12-02 accepted - P3 - C-0002 2027-03-01 -)"
right="$(row GHSA-q8w2-74pg-36hr CVE-2025-41200 github.com/example/legacyxml v1.4.2 go.mod dependabot 2026-12-03 affected - P3 - - - -)"
dir="$(workspace overlap "$left" "$right")"
printf 'ignore = [{ id = "GO-2025-3910", reason = "C-0002" }]\n' > "$dir/docs/security/govulncheck-ignore.toml"
expect_fail "shared alias with open row" "$dir" "alias CVE-2025-41200"
dir="$(workspace reverse "$right" "$left")"
expect_fail "alias order independent" "$dir" "alias CVE-2025-41200"
dir="$(workspace chain "$left" "${right/CVE-2025-41200/CVE-2025-41200,ALT}" "$(row ALT - github.com/example/legacyxml v1.4.2 go.mod sca 2026-12-03 new - - - - - -)")"
expect_fail "overlapping alias sets" "$dir" "alias CVE-2025-41200"
dir="$(workspace separate "$left" "${right/go.mod/tools/go.mod}")"
expect_pass "same alias in independent go.mod files" "$dir"

# Canonical location checks.
for location in './go.mod' 'tools/../go.mod' 'tools//go.mod' 'tools\go.mod' '/go.mod' 'C:/go.mod' 'go.mod '; do
  dir="$(workspace spelling "$left" "${right/go.mod/$location}")"
  printf 'ignore = [{ id = "GO-2025-3910", reason = "C-0002" }]\n' > "$dir/docs/security/govulncheck-ignore.toml"
  expect_fail "noncanonical path $location" "$dir" "workspace-relative"
done
dir="$(workspace module-space "$left" "${right/github.com\/example\/legacyxml/github.com\/example\/legacyxml }")"
expect_fail "trailing space in module key" "$dir" "module"
dir="$(workspace empty-alias "${left/CVE-2025-41200/}")"
expect_fail "empty alias field" "$dir" "aliases"

# Ignore reason references in both config files.
dir="$(workspace reason-reference "$ACCEPTED")"
touch "$dir/docs/security/cases/C-0002.md"
for reason in "not used" "unrelated C-0003" "prefixC-0002" "C-00020: another case"; do
  printf 'ignore = [{ id = "GO-2025-3910", reason = "%s" }]\n' "$reason" > "$dir/docs/security/govulncheck-ignore.toml"
  expect_fail "unrelated govulncheck ignore reason $reason" "$dir" "cite a case or unit"
done
rm -f "$dir/docs/security/govulncheck-ignore.toml"
for reason in "not used" "unrelated C-0003" "prefixC-0002" "C-00020: another case"; do
  printf '[[IgnoredVulns]]\nid = "GO-2025-3910"\nreason = "%s"\n' "$reason" > "$dir/osv-scanner.toml"
  expect_fail "unrelated osv-scanner ignore reason $reason" "$dir" "cite a case or unit"
done
printf '[[IgnoredVulns]]\nid = "GO-2025-3910"\nreason = "see C-0002"\n' > "$dir/osv-scanner.toml"
expect_pass "case reference in osv-scanner prose" "$dir"

# effectiveUntil / ignoreUntil validation in osv-scanner.toml.
dir="$(workspace bad-until "$ACCEPTED")"
touch "$dir/docs/security/cases/C-0002.md"
printf '[[IgnoredVulns]]\nid = "GO-2025-3910"\nreason = "C-0002"\neffectiveUntil = "2027-02-30"\n' > "$dir/osv-scanner.toml"
expect_fail "invalid effectiveUntil date" "$dir" "effectiveUntil"
printf '[[IgnoredVulns]]\nid = "GO-2025-3910"\nreason = "C-0002"\neffectiveUntil = "2026-12-01"\n' > "$dir/osv-scanner.toml"
expect_fail "expired effectiveUntil date" "$dir" "effectiveUntil 2026-12-01 has passed"

# Code occurrence IDs survive line moves and reject duplicates.
first="${CODE}"
second="${CODE/hit-01/hit-02}"
dir="$(workspace hits "$first" "$second")"
expect_pass "distinct same-file occurrences" "$dir"
dir="$(workspace moved "$first" "${first/line 40/line 80}")"
expect_fail "re-import after line move" "$dir" "same advisory"

# Shared control labels belong in notes. Only a complete label is ambiguous.
labels='A01:2025 API7:2023'
dir="$(workspace classified "${first/line 40/$labels}" "${second/line 40/$labels ASVS v5.0.0-1.2.5}")"
expect_pass "distinct occurrences with shared OWASP labels" "$dir" 2
dir="$(workspace qualified "${first/gosec:G304/API7:2023}")"
expect_pass "qualified report ID with embedded category" "$dir" 1
for tag in A01:2025 A1:2017 A10:2025 'OWASP API01:2023' API7:2023 api10:2023 CICD-SEC-9 CICD-SEC-09 v5.0.0-1.2.5 'ASVS v5.0.0-1.2.5'; do
  dir="$(workspace category "${first/gosec:G304#hit-01/$tag}")"
  expect_fail "OWASP classification as key $tag" "$dir" "put OWASP classifications in note"
  dir="$(workspace category-alias "${left/CVE-2025-41200/CVE-2025-41200, $tag}")"
  expect_fail "OWASP classification as alias $tag" "$dir" "put OWASP classifications in note"
done

# Schema and status checks.
dir="$(workspace bad-header)"
printf 'advisory,module,status\n' > "$dir/docs/security/ledger.tsv"
expect_fail "wrong header" "$dir" "the header must be the 14 tab-separated columns"

dir="$(workspace short-row "$(row GO-2025-3595 - golang.org/x/net v0.36.0 go.mod)")"
expect_fail "missing fields" "$dir" "has 5 fields, expected 14"

dir="$(workspace unknown-status "$(row GO-2025-3595 - golang.org/x/net v0.36.0 go.mod govulncheck 2026-12-02 wontfix - - - - - -)")"
expect_fail "unknown status" "$dir" 'status "wontfix" is not one of'

dir="$(workspace no-justification "$(row GO-2026-4201 - modernc.org/sqlite v1.34.0 go.mod osv-scanner 2026-12-02 not-affected - - U-0003 - - -)")"
expect_fail "not-affected without justification" "$dir" "not-affected needs an OpenVEX justification"

dir="$(workspace no-evidence "$(row GO-2026-4201 - modernc.org/sqlite v1.34.0 go.mod osv-scanner 2026-12-02 not-affected component_not_present - - - - -)")"
expect_fail "not-affected without evidence" "$dir" "not-affected needs the unit or case"

dir="$(workspace no-priority "$(row GO-2025-3595 - golang.org/x/net v0.36.0 go.mod govulncheck 2026-12-02 affected - - - - - -)")"
expect_fail "affected without priority" "$dir" "affected needs a priority"

dir="$(workspace fixed-no-unit "$(row GO-2025-3595 - golang.org/x/net v0.36.0 go.mod govulncheck 2026-12-02 fixed - P1 - - - -)")"
expect_fail "fixed without unit" "$dir" "fixed needs the unit that holds the fix"

dir="$(workspace accepted-no-case "$(row GO-2025-3910 - github.com/example/legacyxml v1.4.2 go.mod osv-scanner 2026-12-02 accepted - P3 - - 2027-03-01 -)")"
expect_fail "accepted without case" "$dir" "accepted needs the case"

dir="$(workspace accepted-no-date "$(row GO-2025-3910 - github.com/example/legacyxml v1.4.2 go.mod osv-scanner 2026-12-02 accepted - P3 - C-0002 - -)")"
expect_fail "accepted without review date" "$dir" "accepted needs a review_by date"

dir="$(workspace expired "$(row GO-2025-3910 - github.com/example/legacyxml v1.4.2 go.mod osv-scanner 2026-06-02 accepted - P3 - C-0002 2026-12-01 -)")"
expect_fail "expired acceptance" "$dir" "review_by 2026-12-01 has passed"

dir="$(workspace bad-date "$(row GO-2025-3595 - golang.org/x/net v0.36.0 go.mod govulncheck 02/12/2026 new - - - - - -)")"
expect_fail "first_seen format" "$dir" 'first_seen "02/12/2026" is not YYYY-MM-DD'

dir="$(workspace duplicate "$IN_PROGRESS" "$IN_PROGRESS")"
expect_fail "duplicate key" "$dir" "same advisory, module and location as line 2"

dir="$(workspace alias-duplicate "$ACCEPTED" "$(row GHSA-q8w2-74pg-36hr - github.com/example/legacyxml v1.4.2 go.mod dependabot 2026-12-03 new - - - - - -)")"
expect_fail "alias is another row's key" "$dir" "alias GHSA-q8w2-74pg-36hr is the advisory of line 3"

dir="$(workspace other-gomod "$IN_PROGRESS" "$(row GO-2025-3595 - golang.org/x/net v0.36.0 tools/go.mod govulncheck 2026-12-02 new - - - - - -)")"
expect_pass "same advisory in two go.mod files" "$dir"

# Bare strings, missing reason, missing row, hiding open rows.
dir="$(workspace bare-govuln "$ACCEPTED")"
printf 'ignore = ["GO-2025-3910"]\n' > "$dir/docs/security/govulncheck-ignore.toml"
expect_fail "bare string in govulncheck-ignore.toml" "$dir" 'ignore "GO-2025-3910" is a bare string'

dir="$(workspace bare-osv "$ACCEPTED")"
printf 'IgnoredVulns = ["GO-2025-3910"]\n' > "$dir/osv-scanner.toml"
expect_fail "bare string in osv-scanner.toml" "$dir" 'ignore "GO-2025-3910" is a bare string'

dir="$(workspace no-reason-govuln "$ACCEPTED")"
printf 'ignore = [\n    { id = "GO-2025-3910" },\n]\n' > "$dir/docs/security/govulncheck-ignore.toml"
expect_fail "govulncheck ignore without reason" "$dir" "an ignore without a reason"

dir="$(workspace no-reason-osv "$ACCEPTED")"
printf '[[IgnoredVulns]]\nid = "GO-2025-3910"\n' > "$dir/osv-scanner.toml"
expect_fail "osv-scanner ignore without reason" "$dir" "an ignore without a reason"

dir="$(workspace no-row "$IN_PROGRESS")"
printf 'ignore = [{ id = "GO-2025-3910", reason = "C-0002" }]\n' > "$dir/docs/security/govulncheck-ignore.toml"
expect_fail "ignore without ledger row" "$dir" "ignores GO-2025-3910, which has no ledger row for go.mod"

dir="$(workspace hides-open-govuln "$IN_PROGRESS")"
printf 'ignore = [{ id = "GO-2025-3595", reason = "U-0004: in progress" }]\n' > "$dir/docs/security/govulncheck-ignore.toml"
expect_fail "govulncheck ignore hides open row" "$dir" "which hides the open ledger row line 2 (in-progress)"

dir="$(workspace hides-open-osv "$IN_PROGRESS")"
printf '[[IgnoredVulns]]\nid = "GO-2025-3595"\nreason = "U-0004: in progress"\n' > "$dir/osv-scanner.toml"
expect_fail "osv-scanner ignore hides open row" "$dir" "which hides the open ledger row line 2 (in-progress)"

# Reopened row and partial rollout cannot be suppressed.
dir="$(workspace reopened "$(row GO-2025-3910 GHSA-q8w2-74pg-36hr github.com/example/legacyxml v1.4.2 go.mod osv-scanner 2026-12-02 new - - - - - 'reopened after U-0006')")"
expect_pass "reopened row preserves history without an active unit" "$dir"
printf '[[IgnoredVulns]]\nid = "GHSA-q8w2-74pg-36hr"\nreason = "C-0002"\n' > "$dir/osv-scanner.toml"
expect_fail "ignore by alias hides a recurrence" "$dir" "which hides the open ledger row line 2 (new)"

dir="$(workspace partial "$(row GO-2025-3595 - golang.org/x/net v0.36.0 go.mod govulncheck 2026-12-02 fixed-pending-deploy - P1 U-0004 - - 'pending prod-us')")"
touch "$dir/docs/security/units/U-0004.md"
expect_pass "partial rollout stays pending" "$dir"
printf "ignore = [{ id = 'GO-2025-3595', reason = 'U-0004' }]\n" > "$dir/docs/security/govulncheck-ignore.toml"
expect_fail "proposed guard cannot suppress pending finding" "$dir" "which hides the open ledger row line 2 (fixed-pending-deploy)"
printf '%s\n' "$HEADER" "$(row GO-2025-3595 - golang.org/x/net v0.36.0 go.mod govulncheck 2026-12-02 not-affected inline_mitigations_already_exist P1 U-0004 - 2027-03-01 'verified in all regions')" > "$dir/docs/security/ledger.tsv"
expect_pass "verified guard with OpenVEX justification and review date" "$dir"

# Unrelated tables in osv-scanner.toml are ignored.
dir="$(workspace other-table "$IN_PROGRESS")"
cat > "$dir/osv-scanner.toml" <<'EOF'
[[PackageOverrides]]
name = "golang.org/x/net"
ecosystem = "Go"
ignore = true
EOF
expect_pass "unrelated table in osv-scanner.toml" "$dir"

# CRLF, quoted keys, Unicode escapes and [[ignore]] array of tables.
dir="$(workspace crlf-govuln "$IN_PROGRESS")"
printf 'ignore = [{ id = "GO-2025-3595", reason = "U-0004" }]\r\n' > "$dir/docs/security/govulncheck-ignore.toml"
expect_fail "CRLF govulncheck ignore hides open row" "$dir" "which hides the open ledger row line 2 (in-progress)"

dir="$(workspace decoded "$ACCEPTED")"
touch "$dir/docs/security/cases/C-0002.md"
cat > "$dir/docs/security/govulncheck-ignore.toml" <<'EOF'
'ignore' = [
  { 'id' = "GO\u002D2025-3910", reason = 'C-0002: "}" and # are data' },
]
EOF
cat > "$dir/osv-scanner.toml" <<'EOF'
[[IgnoredVulns]]
id = 'GHSA-q8w2-74pg-36hr'
reason = 'C-0002: accepted via alias'
EOF
expect_pass "escape sequences, punctuation and alias ignores" "$dir"
printf '%s\n' "$HEADER" > "$dir/docs/security/ledger.tsv"
expect_fail "escaped ID still checked" "$dir" "ignores GO-2025-3910, which has no ledger row for go.mod"

dir="$(workspace array-tables "$ACCEPTED" "$IN_PROGRESS")"
touch "$dir/docs/security/cases/C-0002.md"
cat > "$dir/docs/security/govulncheck-ignore.toml" <<'EOF'
[[ignore]]
id = 'GO-2025-3910'
reason = 'C-0002'
[[ignore]]
id = 'GO-2025-3595'
reason = 'U-0004'
EOF
expect_fail "all entries in [[ignore]] array of tables are checked" "$dir" "which hides the open ledger row line 3 (in-progress)"

# Invalid TOML, missing ID, non-array ignore, unreadable config, missing Python.
dir="$(workspace invalid-config)"
printf 'ignore = [\n' > "$dir/docs/security/govulncheck-ignore.toml"
expect_fail "malformed govulncheck-ignore.toml" "$dir" "docs/security/govulncheck-ignore.toml: invalid TOML"
printf 'ignore = [{ reason = "C-0002" }]\n' > "$dir/docs/security/govulncheck-ignore.toml"
expect_fail "ignore without id" "$dir" "an ignore without an advisory ID"
printf 'ignore = []\n' > "$dir/docs/security/govulncheck-ignore.toml"
printf 'IgnoredVulns = "GO-2025-3910"\n' > "$dir/osv-scanner.toml"
expect_fail "non-array IgnoredVulns" "$dir" "osv-scanner.toml: IgnoredVulns must be an array"

dir="$(workspace unreadable-config)"
mkdir "$dir/osv-scanner.toml"
expect_fail "configuration cannot be read as a file" "$dir" "osv-scanner.toml: cannot read"

dir="$(workspace no-python)"
printf 'ignore = ["GO-2025-3910"]\n' > "$dir/docs/security/govulncheck-ignore.toml"
mkdir "$dir/bin"
for tool in bash date mktemp awk rm grep wc tr; do
  ln -s "$(command -v "$tool")" "$dir/bin/$tool"
done
PATH="$dir/bin" expect_fail "missing TOML parser" "$dir" "install Python 3.11+ with tomllib"

# Test govulncheck.jq: streaming JSON with OSV entries, symbol call stacks, package-only and module-only hits.
cat > "$WORK/govulncheck.json" <<'EOF'
{
  "config": {
    "protocol_version": "v1.0.0",
    "scanner_name": "govulncheck",
    "db": "https://vuln.go.dev",
    "go_version": "go1.25.0",
    "scan_level": "symbol",
    "scan_mode": "source"
  }
}
{
  "osv": {
    "id": "GO-2025-3595",
    "aliases": ["GHSA-vvgc-356p-c3xw", "CVE-2025-22872"]
  }
}
{
  "osv": {
    "id": "GO-2025-3503",
    "aliases": ["CVE-2025-22869", "GHSA-hcg3-q754-cr77"]
  }
}
{
  "osv": {
    "id": "GO-2026-4110",
    "aliases": []
  }
}
{
  "finding": {
    "osv": "GO-2025-3595",
    "trace": [
      {"module": "golang.org/x/net", "version": "v0.36.0"}
    ]
  }
}
{
  "finding": {
    "osv": "GO-2025-3595",
    "trace": [
      {"module": "golang.org/x/net", "version": "v0.36.0", "package": "golang.org/x/net/html", "function": "Parse"},
      {"module": "example.com/orders", "package": "example.com/orders/internal/api/httpapi", "function": "parseSummary"}
    ]
  }
}
{
  "finding": {
    "osv": "GO-2025-3503",
    "trace": [
      {"module": "golang.org/x/crypto", "version": "v0.34.0"}
    ]
  }
}
{
  "finding": {
    "osv": "GO-2026-4110",
    "trace": [
      {"module": "stdlib", "version": "go1.25.0", "package": "crypto/tls"}
    ]
  }
}
EOF
cases=$((cases + 1))
expected_govuln="$(row module GO-2025-3503 CVE-2025-22869,GHSA-hcg3-q754-cr77 golang.org/x/crypto v0.34.0 -)
$(row symbol GO-2025-3595 CVE-2025-22872,GHSA-vvgc-356p-c3xw golang.org/x/net v0.36.0 'example.com/orders/internal/api/httpapi.parseSummary -> golang.org/x/net/html.Parse')
$(row package GO-2026-4110 - stdlib go1.25.0 crypto/tls)"
if ! actual="$(jq -s -r -f "$HERE/govulncheck.jq" "$WORK/govulncheck.json")" ||
   [ "$actual" != "$expected_govuln" ]; then
  printf 'FAIL govulncheck.jq intake:\nexpected:\n%s\ngot:\n%s\n' "$expected_govuln" "$actual"
  failures=$((failures + 1))
fi

# govulncheck.jq rejects missing -s flag and incomplete findings.
cases=$((cases + 1))
if jq -r -f "$HERE/govulncheck.jq" "$WORK/govulncheck.json" >/dev/null 2>"$WORK/problem" ||
   ! grep -Fq -- "-s" "$WORK/problem"; then
  printf 'FAIL govulncheck.jq without -s should fail clearly\n'
  failures=$((failures + 1))
fi
for bad_stream in \
  '{"finding":{"osv":"GO-9999-0001","trace":[{"module":"example.com/x","version":"v1.0.0"}]}}' \
  '{"osv":{"id":"GO-9999-0001"}}{"finding":{"osv":"GO-9999-0001","trace":[]}}' \
  '{"osv":{"id":"GO-9999-0001"}}{"finding":{"osv":"GO-9999-0001","trace":[{"module":"example.com/x"}]}}'; do
  cases=$((cases + 1))
  if printf '%s\n' "$bad_stream" | jq -s -r -f "$HERE/govulncheck.jq" >/dev/null 2>"$WORK/problem" ||
     ! grep -Fq Reconcile "$WORK/problem"; then
    printf 'FAIL incomplete govulncheck stream: %s\n' "$bad_stream"
    failures=$((failures + 1))
  fi
done

# Test osv-scanner.jq: groups deduplication, GO- promotion, fallback without groups, error handling.
cat > "$WORK/osv.json" <<'EOF'
{
  "results": [
    {
      "source": {"path": "go.mod", "type": "lockfile"},
      "packages": [
        {
          "package": {"name": "golang.org/x/crypto", "version": "0.34.0", "ecosystem": "Go"},
          "vulnerabilities": [
            {"id": "GHSA-hcg3-q754-cr77", "aliases": ["CVE-2025-22869", "GO-2025-3503"]},
            {"id": "GO-2025-3503", "aliases": ["CVE-2025-22869", "GHSA-hcg3-q754-cr77"]}
          ],
          "groups": [
            {"ids": ["GO-2025-3503", "GHSA-hcg3-q754-cr77"], "aliases": ["CVE-2025-22869", "GHSA-hcg3-q754-cr77", "GO-2025-3503"]}
          ]
        },
        {
          "package": {"name": "github.com/example/legacyxml", "version": "1.4.2", "ecosystem": "Go"},
          "vulnerabilities": [
            {"id": "GHSA-q8w2-74pg-36hr", "aliases": ["CVE-2025-41200"]}
          ]
        }
      ]
    },
    {
      "source": {"path": "tools/go.mod", "type": "lockfile"},
      "packages": [
        {
          "package": {"name": "golang.org/x/net", "version": "0.36.0", "ecosystem": "Go"},
          "vulnerabilities": [
            {"id": "GHSA-vvgc-356p-c3xw", "aliases": ["GO-2025-3595"]}
          ]
        }
      ]
    }
  ]
}
EOF
cases=$((cases + 1))
expected_osv="$(row vulnerability GHSA-q8w2-74pg-36hr CVE-2025-41200 github.com/example/legacyxml 1.4.2 go.mod)
$(row vulnerability GO-2025-3503 CVE-2025-22869,GHSA-hcg3-q754-cr77 golang.org/x/crypto 0.34.0 go.mod)
$(row vulnerability GO-2025-3595 GHSA-vvgc-356p-c3xw golang.org/x/net 0.36.0 tools/go.mod)"
if ! actual="$(jq -r -f "$HERE/osv-scanner.jq" "$WORK/osv.json")" ||
   [ "$actual" != "$expected_osv" ]; then
  printf 'FAIL osv-scanner.jq intake:\nexpected:\n%s\ngot:\n%s\n' "$expected_osv" "$actual"
  failures=$((failures + 1))
fi

# A group can omit a finding or link two previously separate sets of aliases.
cat > "$WORK/partial.json" <<'EOF'
{
  "results": [
    {
      "source": {"path": "go.mod"},
      "packages": [{
        "package": {"name": "example.com/lib", "version": "1.0.0"},
        "vulnerabilities": [
          {"id": "GHSA-a", "aliases": ["CVE-2026-1001"]},
          {"id": "GO-2026-1002"},
          {"id": "GHSA-b", "aliases": ["GO-2026-1001"]}
        ],
        "groups": [
          {"ids": ["GHSA-a"], "aliases": ["CVE-2026-1003"]},
          {"ids": ["GO-2026-1001"], "aliases": ["CVE-2026-1003"]},
          {"ids": ["GO-2026-1004"]}
        ]
      }]
    },
    {
      "source": {"path": "tools/go.mod"},
      "packages": [{
        "package": {"name": "example.com/lib", "version": "1.0.0"},
        "vulnerabilities": [{"id": "GO-2026-1001"}],
        "groups": []
      }]
    }
  ]
}
EOF
cases=$((cases + 1))
expected_osv="$(row vulnerability GO-2026-1001 - example.com/lib 1.0.0 tools/go.mod)
$(row vulnerability GO-2026-1001 CVE-2026-1001,CVE-2026-1003,GHSA-a,GHSA-b example.com/lib 1.0.0 go.mod)
$(row vulnerability GO-2026-1002 - example.com/lib 1.0.0 go.mod)
$(row vulnerability GO-2026-1004 - example.com/lib 1.0.0 go.mod)"
if ! actual="$(jq -r -f "$HERE/osv-scanner.jq" "$WORK/partial.json")" ||
   [ "$actual" != "$expected_osv" ]; then
  printf 'FAIL partial OSV groups:\nexpected:\n%s\ngot:\n%s\n' "$expected_osv" "$actual"
  failures=$((failures + 1))
fi

for bad_osv in \
  '{}' \
  '{"results":[{"source":{"path":"go.mod"},"packages":[{"package":{"name":"x","version":"1.0.0"},"vulnerabilities":[{"id":"GO-2026-1001"}],"groups":[{}]}]}]}' \
  '{"results":[{"source":{},"packages":[{"package":{"name":"x","version":"1.0.0"},"vulnerabilities":[{"id":"GO-2025-0001"}]}]}]}' \
  '{"results":[{"source":{"path":"go.mod"},"packages":[{"package":{"name":"x"},"vulnerabilities":[{"id":"GO-2025-0001"}]}]}]}' \
  '{"results":[{"source":{"path":"go.mod"},"packages":[{"package":{"name":"x","version":"1.0.0"},"vulnerabilities":[{}]}]}]}'; do
  cases=$((cases + 1))
  if printf '%s\n' "$bad_osv" | jq -r -f "$HERE/osv-scanner.jq" >/dev/null 2>"$WORK/problem" ||
     ! grep -Fq Reconcile "$WORK/problem"; then
    printf 'FAIL incomplete osv-scanner json: %s\n' "$bad_osv"
    failures=$((failures + 1))
  fi
done

dir="$WORK/missing"
mkdir -p "$dir"
expect_fail "missing ledger" "$dir" "docs/security/ledger.tsv not found"

printf '%d case(s), %d failure(s)\n' "$cases" "$failures"
[ "$failures" -eq 0 ]
