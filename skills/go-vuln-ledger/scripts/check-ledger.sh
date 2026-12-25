#!/usr/bin/env bash
# Checks a Go repository's vulnerability ledger (go-vuln-ledger: VUL-05, VUL-06, VUL-07,
# VUL-08; go-vuln-case: VUL-47).
#
# Usage: check-ledger.sh [--root DIR] [--today YYYY-MM-DD]
#   --root    the repository root (default: the current directory)
#   --today   the date first_seen and review_by are compared with (default: today)
#
# Reads DIR/docs/security/ledger.tsv, and the advisory ignores in DIR/osv-scanner.toml
# and DIR/docs/security/govulncheck-ignore.toml, which apply to DIR/go.mod (ledger
# location "go.mod").
# Fails (exit 1) when:
#   - the header is not the 14 columns, or a row has another number of fields
#   - a status, justification, priority, unit, case or date is outside its format
#   - a status lacks a field it requires (VUL-06)
#   - first_seen is in the future (VUL-08)
#   - two rows share advisory, module and location, also through an alias (VUL-05)
#   - a primary ID or alias is an OWASP Web, API, CI/CD or ASVS classification (VUL-05)
#   - an accepted, not-affected or false-positive row is due for review (VUL-47)
#   - an osv-scanner.toml [[IgnoredVulns]] or docs/security/govulncheck-ignore.toml ignore
#     is a bare string, lacks a reason, fails to cite its supporting case or unit, has an
#     invalid or expired effectiveUntil/ignoreUntil date, lacks a go.mod ledger row or
#     supporting case/unit file, or hides an open row for that advisory (VUL-07)
#   - either scanner configuration cannot be read, parsed or checked
# Exits 2 on a usage error.
#
# Runs under bash 3.2 (macOS) and Linux, with POSIX awk and Python 3.11+ (tomllib).

set -u

usage() { awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"; }
usage_error() { printf 'check-ledger.sh: %s\n' "$1" >&2; exit 2; }

root="."
today="$(date +%Y-%m-%d)"
while [ "$#" -gt 0 ]; do
  case "$1" in
    --root) [ "$#" -ge 2 ] || usage_error "--root needs a directory"; root="$2"; shift 2 ;;
    --today) [ "$#" -ge 2 ] || usage_error "--today needs a date"; today="$2"; shift 2 ;;
    -h | --help) usage; exit 0 ;;
    *) usage_error "unknown argument '$1' (see --help)" ;;
  esac
done
[ -d "$root" ] || usage_error "no directory '$root'"

ledger="$root/docs/security/ledger.tsv"
if [ ! -f "$ledger" ]; then
  printf 'error: %s not found. Create it with the header in the go-vuln-ledger skill (references/ledger-format.md).\n' "$ledger"
  exit 1
fi

# Parse the ledger and scanner configurations together so an invalid input cannot
# be mistaken for a successful check of an empty set of findings.
if ! command -v python3 >/dev/null; then
  printf 'error: install Python 3.11+ with tomllib to check advisory ignores (VUL-07)\n' >&2
  exit 1
fi
exec python3 -I - "$root" "$today" <<'PYTHON'
import re
import sys
from datetime import date
from pathlib import Path

try:
    import tomllib
except ImportError:
    sys.exit("error: install Python 3.11+ with tomllib to check advisory ignores (VUL-07)")

def calendar_date(value):
    try:
        parsed = date.fromisoformat(value)
    except ValueError:
        return None
    return parsed if parsed.isoformat() == value else None

root = Path(sys.argv[1])
today = calendar_date(sys.argv[2])
if today is None:
    print("check-ledger.sh: --today must be a calendar date in YYYY-MM-DD", file=sys.stderr)
    sys.exit(2)

header = ("advisory aliases module versions location scanners first_seen status "
          "justification priority unit case review_by note").split()
statuses = {"new", "affected", "in-progress", "fixed-pending-deploy", "fixed",
            "not-affected", "accepted", "false-positive"}
justifications = {"component_not_present", "vulnerable_code_not_present",
                  "vulnerable_code_not_in_execute_path",
                  "vulnerable_code_cannot_be_controlled_by_adversary",
                  "inline_mitigations_already_exist"}
ledger_path = "docs/security/ledger.tsv"
errors = []
identities = {}
rows = {}

# A qualified occurrence ID may contain a label. Reject only whole labels.
owasp_label = re.compile(
    r"(?:OWASP[ -])?(?:(?:A|API)(?:0?[1-9]|10):20[0-9]{2}"
    r"|CICD-SEC-(?:0?[1-9]|10)|(?:ASVS[ -])?v[0-9]+\.[0-9]+\.[0-9]+-[0-9]+\.[0-9]+\.[0-9]+)",
    re.IGNORECASE,
)

def check_row(fields, number):
    def bad(message):
        errors.append(f"error: {ledger_path}:{number}: {message}")

    if len(fields) != len(header):
        bad(f"has {len(fields)} fields, expected 14 (write - for an empty field)")
        return
    (advisory, aliases, module, _, location, _, first, status,
     justification, priority, unit, case, review, _) = fields
    if advisory in ("", "-") or advisory != advisory.strip():
        bad("advisory is empty or has surrounding whitespace")
    for label, value in zip(header, fields):
        if not value.strip():
            bad(f"{label} is empty (write - for an empty field)")
    if module != module.strip():
        bad("module has surrounding whitespace")
    if (location == "-" or location != location.strip() or "\\" in location
            or re.match(r"^[a-zA-Z]:", location)
            or any(part in ("", ".", "..") for part in location.split("/"))):
        bad("use a workspace-relative location with / separators and no empty, dot or parent segments (VUL-05)")
    seen = calendar_date(first)
    if seen is None:
        bad(f'first_seen "{first}" is not YYYY-MM-DD or is not a calendar date')
    elif seen > today:
        bad(f"first_seen {seen} is after {today}. Check the original scan date (VUL-08)")
    if status not in statuses:
        bad(f'status "{status}" is not one of {", ".join(sorted(statuses))} (VUL-06)')
    if status == "not-affected":
        if justification not in justifications:
            bad("not-affected needs an OpenVEX justification (VUL-06)")
        elif justification == "inline_mitigations_already_exist" and review == "-":
            bad("an inline mitigation needs a review_by date (VUL-06)")
    elif justification != "-":
        bad("justification is only for not-affected rows; write -")
    for label, value, pattern in (("priority", priority, r"P[1-4]"),
                                   ("unit", unit, r"U-[0-9]{4}"),
                                   ("case", case, r"C-[0-9]{4}")):
        if value != "-" and not re.fullmatch(pattern, value):
            bad(f'{label} "{value}" must match {pattern} or be -')
    if status in ("affected", "in-progress", "fixed-pending-deploy") and priority == "-":
        bad(f"{status} needs a priority (go-vuln-prioritization)")
    if status in ("in-progress", "fixed-pending-deploy", "fixed") and unit == "-":
        bad(f"{status} needs the unit that holds the fix (VUL-06)")
    if status in ("not-affected", "false-positive") and unit == case == "-":
        bad(f"{status} needs the unit or case that holds the evidence (VUL-06)")
    if status == "accepted" and case == "-":
        bad("accepted needs the case that records the decision (VUL-06)")
    if status == "accepted" and review == "-":
        bad("accepted needs a review_by date (VUL-06)")
    if review != "-":
        due = calendar_date(review)
        if due is None:
            bad(f'review_by "{review}" is not a calendar date in YYYY-MM-DD')
        elif due <= today and status in ("accepted", "not-affected", "false-positive"):
            when = "is due today" if due == today else "has passed"
            bad(f"review_by {review} {when}: repeat the verdict and update the evidence (VUL-47)")

    # All IDs share one namespace per (module, location). Two primaries may collide via an alias.
    names = [advisory]
    if aliases != "-":
        for alias in aliases.split(","):
            if alias.strip() in ("", "-"):
                bad("aliases must be a comma-separated list of IDs or a single -")
            else:
                names.append(alias.strip())
    for name in names:
        if owasp_label.fullmatch(name):
            bad("put OWASP classifications in note and use a stable finding ID for advisory and aliases (VUL-05)")
            continue
        key = (name, module, location)
        if key in identities:
            previous, primary = identities[key]
            if name == advisory == primary:
                detail = f"same advisory, module and location as line {previous}"
            elif name in (advisory, primary):
                owner = number if name == advisory else previous
                detail = f"alias {name} is the advisory of line {owner} (lines {previous} and {number})"
            else:
                detail = f"alias {name} already appears on line {previous} for this module and location"
            bad(f"{detail}: merge the IDs and reconcile any open finding (VUL-05)")
        else:
            identities[key] = (number, advisory)
        if location == "go.mod":
            rows.setdefault(name, []).append((status, number, {case, unit} - {"-"}))

count = 0
try:
    with (root / ledger_path).open(encoding="utf-8") as ledger:
        if ledger.readline().rstrip("\n").split("\t") != header:
            sys.exit(f"error: {ledger_path}:1: the header must be the 14 tab-separated columns: " + ", ".join(header))
        for number, line in enumerate(ledger, 2):
            # A tabular record may start with a report ID such as #123.
            if "\t" not in line and (not line.strip() or line.startswith("#")):
                continue
            check_row(line.rstrip("\n").split("\t"), number)
            count += 1
except (OSError, UnicodeError):
    sys.exit(f"error: {ledger_path}: cannot read a UTF-8 ledger")

def fail(where, message):
    errors.append(f"error: {where}: {message} (VUL-07)")

def parse_optional_until(where, entry, key):
    if key not in entry:
        return
    raw = entry[key]
    if type(raw) is date:
        parsed = raw
    elif isinstance(raw, str):
        parsed = calendar_date(raw)
    else:
        parsed = None
    if parsed is None:
        fail(where, f'{key} "{raw}" must be a calendar date in YYYY-MM-DD')
    elif parsed <= today:
        when = "is due today" if parsed == today else "has passed"
        fail(where, f"{key} {parsed} {when}: renew or remove the ignore after triage")

def check_entry(name, source, where, entry, bare_hint, check_until):
    advisory = entry.get("id") if isinstance(entry, dict) else entry
    if not isinstance(advisory, str) or not advisory.strip() or not advisory.isprintable():
        fail(where, "an ignore without an advisory ID. Supply a non-empty string")
        return
    # tomllib gives values without source spans. Show a line only for a unique
    # literal occurrence, otherwise identify the entry by its array index.
    if source.count(advisory) == 1:
        line = source.count("\n", 0, source.index(advisory)) + 1
        where = f"{name}:{line}"
    if isinstance(entry, str):
        fail(where, f'ignore "{advisory}" is a bare string. {bare_hint.format(advisory=advisory)}')
        cited = None
    elif not isinstance(entry, dict):
        fail(where, "ignore entry must be a table with id and reason")
        return
    else:
        reason = entry.get("reason")
        if not isinstance(reason, str) or not reason.strip():
            fail(where, "an ignore without a reason. Give the unit or case that holds the decision")
            cited = None
        else:
            cited = set(re.findall(r"\b[CU]-[0-9]{4}\b", reason))
        if check_until:
            parse_optional_until(where, entry, "effectiveUntil")
            parse_optional_until(where, entry, "ignoreUntil")

    if advisory not in rows:
        fail(where, f"ignores {advisory}, which has no ledger row for go.mod. Record the decision in the ledger first")
        return
    hidden = [f"line {number} ({status})" for status, number, _ in rows[advisory]
              if status not in ("not-affected", "accepted", "false-positive")]
    if hidden:
        fail(where, f"ignores {advisory}, which hides the open ledger row {', '.join(hidden)}. Ignore only not-affected, accepted or false-positive findings")
        return
    for _, number, evidence in rows[advisory]:
        if cited is not None and not cited.intersection(evidence):
            fail(where, f"reason must cite a case or unit from ledger line {number} for {advisory}")
        for ref in sorted(evidence):
            if not re.fullmatch(r"[CU]-[0-9]{4}", ref):
                continue  # The row already reports the malformed ID.
            folder = "cases" if ref.startswith("C-") else "units"
            rel = Path("docs/security") / folder / f"{ref}.md"
            ev_path = root / rel
            if not ev_path.is_file() or not ev_path.resolve().is_relative_to(root.resolve()):
                fail(where, f"ledger line {number} requires the evidence file {rel} in this workspace")

def check_config(name, key, bare_hint, check_until):
    path = root / name
    try:
        path.lstat()
    except FileNotFoundError:
        return
    if not path.is_file():
        fail(name, "cannot read scanner configuration as a regular file")
        return
    source = path.read_bytes().decode("utf-8")
    data = tomllib.loads(source)
    ignores = data.get(key, [])
    if not isinstance(ignores, list):
        fail(name, f"{key} must be an array")
        return
    for index, entry in enumerate(ignores):
        check_entry(name, source, f"{name}:{key}[{index}]", entry, bare_hint, check_until)

configs = (
    (
        "osv-scanner.toml",
        "IgnoredVulns",
        'Write [[IgnoredVulns]] with id = "{advisory}" and reason = "<unit or case>: <why>"',
        True,
    ),
    (
        "docs/security/govulncheck-ignore.toml",
        "ignore",
        'Write {{ id = "{advisory}", reason = "<unit or case>: <why>" }}',
        False,
    ),
)

for name, key, bare_hint, check_until in configs:
    try:
        check_config(name, key, bare_hint, check_until)
    except OSError:
        fail(name, "cannot read scanner configuration")
    except (UnicodeError, tomllib.TOMLDecodeError):
        fail(name, "invalid TOML. Fix the scanner configuration and rerun the check")

for error in errors:
    print(error)
if errors:
    sys.exit(1)
print(f"ledger ok: {count} row(s)")
PYTHON
