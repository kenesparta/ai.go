# Normalize govulncheck -format json streaming output into TSV intake rows:
#   kind<TAB>advisory<TAB>aliases<TAB>module<TAB>version<TAB>trace
# Usage: jq -s -r -f scripts/govulncheck.jq govulncheck.json
# kind is "symbol" (call stack reached), "package" (imported), or "module" (go.mod only).
# Fails on incomplete records so callers reconcile them manually from the raw report.

def required:
  if type == "string" and test("[^[:space:]]") then .
  else error("Incomplete govulncheck finding. Reconcile this diagnostic manually") end;

def rank:
  if . == "symbol" then 3
  elif . == "package" then 2
  else 1 end;

def format_frame:
  ((.package // .module // "") | required) as $base
  | if ((.receiver // "") | test("[^[:space:]]")) and ((.function // "") | test("[^[:space:]]")) then
      $base + "." + .receiver + "." + .function
    elif ((.function // "") | test("[^[:space:]]")) then
      $base + "." + .function
    else
      $base
    end;

if type != "array" then
  error("Run jq with -s (--slurp) on govulncheck -format json output")
else . end
| (reduce (.[] | select(has("osv")) | .osv) as $o ({};
    ($o.id | required) as $id
    | ($o.aliases // [] | map(required) | unique | map(select(. != $id)) | sort | join(",")) as $al
    | .[$id] = (if $al == "" then "-" else $al end)
  )) as $osvs
| [
    .[] | select(has("finding")) | .finding
    | (.osv | required) as $id
    | (if ($osvs | has($id)) then $osvs[$id]
       else error("Incomplete govulncheck finding: missing OSV entry for " + $id + ". Reconcile this diagnostic manually") end) as $aliases
    | (if (.trace | type) == "array" and (.trace | length) > 0 then .trace
       else error("Incomplete govulncheck finding. Reconcile this diagnostic manually") end) as $trace
    | ($trace[0].module | required) as $mod
    | ($trace[0].version | required) as $ver
    | (if (($trace[0].function // "") | test("[^[:space:]]")) then
         {
           kind: "symbol",
           detail: ($trace | reverse | map(format_frame) | join(" -> "))
         }
       elif (($trace[0].package // "") | test("[^[:space:]]")) then
         {
           kind: "package",
           detail: $trace[0].package
         }
       else
         {
           kind: "module",
           detail: "-"
         }
       end) as $info
    | {
        kind: $info.kind,
        rank: ($info.kind | rank),
        advisory: $id,
        aliases: $aliases,
        module: $mod,
        version: $ver,
        detail: $info.detail
      }
  ]
| group_by([.advisory, .module, .version])[]
| (map(.rank) | max) as $best
| map(select(.rank == $best))
| [
    .[0].kind,
    .[0].advisory,
    .[0].aliases,
    .[0].module,
    .[0].version,
    (map(.detail) | unique | join("; "))
  ]
| @tsv
