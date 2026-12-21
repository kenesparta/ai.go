# Normalize osv-scanner --format json output into TSV intake rows:
#   kind<TAB>advisory<TAB>aliases<TAB>module<TAB>version<TAB>location
# Usage: jq -r -f scripts/osv-scanner.jq osv.json
# Prefers GO-YYYY-NNNN as the primary advisory ID, then GHSA-, then CVE-.
# Fails on incomplete records so callers reconcile them manually from the raw report.

def required:
  if type == "string" and test("[^[:space:]]") then .
  else error("Incomplete osv-scanner finding. Reconcile this diagnostic manually") end;

def id_rank:
  if startswith("GO-") then 0
  elif startswith("GHSA-") then 1
  elif startswith("CVE-") then 2
  else 3 end;

def normalize_ids:
  sort_by([id_rank, .])
  | {
      primary: .[0],
      aliases: (.[1:] | sort | join(",") | if . == "" then "-" else . end)
    };

def optional_array:
  if . == null then []
  elif type == "array" then .
  else error("Incomplete osv-scanner finding. Reconcile this diagnostic manually") end;

# Groups can cover only part of a package. Each record supplies a set of
# equivalent IDs, and a later record can join two previously separate sets.
def package_findings:
  [
    ((.vulnerabilities | optional_array)[] | [.id] + (.aliases | optional_array)),
    ((.groups | optional_array)[] | (.ids | optional_array) + (.aliases | optional_array))
  ]
  | reduce .[] as $record ({};
      if $record == [] then error("Incomplete osv-scanner finding. Reconcile this diagnostic manually") else . end
      | ($record | map(required)) as $ids
      | ([$ids[], .[$ids[]][]?] | unique) as $merged
      | .[$merged[]] = $merged
    )
  | [.[]] | unique[] | normalize_ids;

if (type != "object") or ((.results | type) != "array") then
  error("Incomplete osv-scanner report. Reconcile this output manually")
else . end
| [
    .results[]
    | (.source.path | required) as $loc
    | (if (.packages | type) == "array" then .packages
       else error("Incomplete osv-scanner finding. Reconcile this diagnostic manually") end)[]
    | (.package.name | required) as $mod
    | (.package.version | required) as $ver
    | package_findings
    | ["vulnerability", .primary, .aliases, $mod, $ver, $loc]
  ]
| unique
| .[]
| @tsv
