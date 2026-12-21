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
  map(required) | unique
  | if length == 0 then error("Incomplete osv-scanner finding. Reconcile this diagnostic manually") else . end
  | sort_by([id_rank, .])
  | {
      primary: .[0],
      aliases: (.[1:] | sort | join(",") | if . == "" then "-" else . end)
    };

def validate_vulns:
  if type != "array" then error("Incomplete osv-scanner finding. Reconcile this diagnostic manually") else . end
  | map(
      (.id | required) as $id
      | (.aliases // [] | map(required)) as $al
      | { id: $id, all: ([$id] + $al) }
    );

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
    | ((.vulnerabilities // []) | validate_vulns) as $vulns
    | (reduce $vulns[] as $v ({}; .[$v.id] = $v.all)) as $by_id
    | (if has("groups") and .groups != null and ((.groups | type) != "array") then
         error("Incomplete osv-scanner finding. Reconcile this diagnostic manually")
       else . end)
    | if ((.groups // []) | length) > 0 then
        .groups[]
        | ((.ids // []) | map(required)) as $ids
        | ((.aliases // []) | map(required)) as $gal
        | ($ids + $gal + ($ids | map($by_id[.] // []) | add // []))
        | normalize_ids
        | ["vulnerability", .primary, .aliases, $mod, $ver, $loc]
      else
        $vulns[]
        | .all
        | normalize_ids
        | ["vulnerability", .primary, .aliases, $mod, $ver, $loc]
      end
  ]
| unique
| .[]
| @tsv
