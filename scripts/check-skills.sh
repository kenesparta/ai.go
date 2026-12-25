#!/usr/bin/env bash
# Validates the skills in skills/ against doc/authoring.md §8.
#
# Every go-* skill gets the format checks (frontmatter, size, links, tables of contents,
# evals, scripts), rule checks (IDs against doc/rule-map.md, one home per rule) and
# path checks (conventions §2 and the shared model).
#
# Usage: scripts/check-skills.sh [skill-name...]
#   With no arguments every skill is checked. Exits 1 when any check fails.
#
# Runs under bash 3.2 (macOS) and Linux: no associative arrays, BSD-compatible tools.
# Frontmatter validation uses Ruby and its standard YAML library.

set -u

ROOT="$(cd "$(dirname "$0")/.." && pwd -P)"
SKILLS_DIR="$ROOT/skills"
EVALS_DIR="$ROOT/evals"
RULE_MAP="$ROOT/doc/rule-map.md"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/check-skills.XXXXXX")" || exit 1
trap 'rm -rf "$WORK"' EXIT
REPORT="$WORK/report"
: > "$REPORT"

err() { printf 'error: %s\n' "$*" | tee -a "$REPORT" >&2; }
warn() { printf 'warning: %s\n' "$*" | tee -a "$REPORT" >&2; }

rel() { printf '%s' "${1#"$ROOT"/}"; }

PREFIXES="$ROOT/scripts/skill-prefixes.tsv"

prefix_for() {
  local name="$1"
  case "$name" in go-vuln-*) name='go-vuln-*' ;; esac
  awk -v name="$name" '$1 == name { print $2 }' "$PREFIXES"
}

ID_RE="($(cut -f2 "$PREFIXES" | paste -sd '|' -))-[0-9][0-9]"

is_go_skill() { case "$1" in go-*) return 0 ;; esac; return 1; }

FENCE_AWK='
function in_fence(line,   m, rest) {
  if (match(line, /^ *(```+|~~~+)/)) {
    m = substr(line, RSTART, RLENGTH); sub(/^ */, "", m)
    if (!fence) { fence = 1; fch = substr(m, 1, 1); flen = length(m); return 1 }
    rest = substr(line, RSTART + RLENGTH)
    if (substr(m, 1, 1) == fch && length(m) >= flen && rest ~ /^[ \t]*$/) { fence = 0; return 1 }
  }
  return fence
}
'

heading_slugs() {
  awk "$FENCE_AWK"'
    in_fence($0) { next }
    /^#+ / {
      h = $0; sub(/^#+ +/, "", h); h = tolower(h)
      gsub(/[^a-z0-9 _-]/, "", h); gsub(/ /, "-", h); print h
    }' "$1"
}

md_links() {
  awk "$FENCE_AWK"'
    in_fence($0) { next }
    {
      line = $0
      gsub(/`[^`]*`/, "", line)
      while (match(line, /[]][(][^) ]+[)]/)) {
        t = substr(line, RSTART + 2, RLENGTH - 3)
        printf "%d\t%s\n", NR, t
        line = substr(line, RSTART + RLENGTH)
      }
    }' "$1"
}

md_wikilinks() {
  awk "$FENCE_AWK"'
    in_fence($0) { next }
    { line = $0; gsub(/`[^`]*`/, "", line); if (line ~ /[[][[][^]]+[]][]]/) printf "%d\t%s\n", NR, $0 }' "$1"
}

abs_dir() { (cd "$1" 2>/dev/null && pwd -P); }

check_links() {
  local file="$1" skill_dir="$2" dir target path anchor resolved resolved_dir line
  dir="$(dirname "$file")"
  while IFS=$'\t' read -r line target; do
    [ -z "$target" ] && continue
    case "$target" in
      http://* | https://* | mailto:*) continue ;;
    esac
    path="${target%%#*}"
    anchor=""
    case "$target" in *'#'*) anchor="${target#*#}" ;; esac
    if [ -z "$path" ]; then
      resolved="$file"
    else
      case "$path" in
        /*) err "$(rel "$file"):$line: absolute link '$target'"; continue ;;
      esac
      resolved_dir="$(abs_dir "$dir/$(dirname "$path")")" || true
      if [ -z "$resolved_dir" ] || [ ! -e "$resolved_dir/$(basename "$path")" ]; then
        err "$(rel "$file"):$line: broken link '$target'"
        continue
      fi
      resolved="$resolved_dir/$(basename "$path")"
      case "$resolved" in
        "$skill_dir"/*) ;;
        *) err "$(rel "$file"):$line: link leaves the skill: '$target'"; continue ;;
      esac
      case "$file" in
        "$skill_dir"/references/*)
          case "$resolved" in
            *.md) [ "$resolved" != "$file" ] && err "$(rel "$file"):$line: references link only one level deep; '$target' points to another markdown file" ;;
          esac ;;
      esac
    fi
    if [ -n "$anchor" ] && [ "${resolved##*.}" = "md" ]; then
      if ! heading_slugs "$resolved" | grep -qx -- "$anchor"; then
        err "$(rel "$file"):$line: no heading for anchor '#$anchor' in $(rel "$resolved")"
      fi
    fi
  done < <(md_links "$file")
}

check_paths() {
  local file="$1" go_skill="$2" hit
  hit="$(grep -niE 'trazabilidad|cuyes|pharmacore|heverton|ead-limpo|mentoria|rpi-course|modelagem|symposium|packages/[a-z]|src/modules/|\.ts:[0-9]' "$file" || true)"
  [ -n "$hit" ] && printf '%s\n' "$hit" | while IFS= read -r l; do
    err "$(rel "$file"):${l%%:*}: names a real project or its paths"
  done
  [ "$go_skill" -eq 1 ] || return 0
  # Reject leaked Rust workspace conventions in Go skills.
  hit="$(grep -nE '(^|[^A-Za-z0-9_.-])(Cargo\.toml|Cargo\.lock|crates/|apps/(api|worker|cli|desktop)|clippy\.toml|deny\.toml|RUSTSEC-|cargo (build|test|clippy|deny|audit|nextest|tree|xtask))' "$file" || true)"
  [ -n "$hit" ] && printf '%s\n' "$hit" | while IFS= read -r l; do
    err "$(rel "$file"):${l%%:*}: contains untransformed Rust artifact or path"
  done
  grep -noE '(^|[^A-Za-z0-9_./-])(internal|cmd)/[A-Za-z0-9_<>{}*.-]+' "$file" | while IFS= read -r l; do
    local n="${l%%:*}" p="${l#*:}"
    p="${p#"${p%%[ic]*}"}"
    case "$p" in
      internal/\<bc\>* | internal/\<subdomain\>* | internal/\<app\>* | internal/\<other* | internal/sharedkernel* | internal/orders* | internal/accounts* | internal/inventory* | internal/api* | internal/worker* | internal/cli* | internal/desktop* | internal/galpon* | internal/\** | internal/\{\{* | internal/\{* | internal/utils* | internal/helpers* | internal/common* | internal/types* | internal/misc* | internal/...) ;;
      cmd/api* | cmd/worker* | cmd/cli* | cmd/desktop* | cmd/\<* | cmd/\** | cmd/\{\{* | cmd/\{* | cmd/...) ;;
      *) err "$(rel "$file"):$n: path '$p' is not in conventions §2 or the shared model" ;;
    esac
  done
  return 0
}

check_rule_homes() {
  local path name message
  for path in "$SKILLS_DIR"/go-*/SKILL.md; do
    [ -f "$path" ] || continue
    name="${path%/*}"
    name="${name##*/}"
    printf '%s %s\n' "$name" "$(prefix_for "$name")"
  done > "$WORK/owners"
  awk -F '|' -v re="$ID_RE" -v ids="$WORK/ids" '
    FILENAME == ARGV[1] {
      split($0, pair, " ")
      if (!pair[2]) print "skills/" pair[1] ": register its rule prefix in scripts/skill-prefixes.tsv"
      if (pair[2] != "VUL" && (pair[2] in home)) print "scripts/skill-prefixes.tsv: duplicate prefix " pair[2]
      skills[pair[1]] = pair[2]
      if (pair[2] != "VUL") home[pair[2]] = pair[1]
      next
    }
    FILENAME == ARGV[2] {
      if (/^## /) retired = /^## 8[.] /
      if (retired || !/^\|/) next
      id = $2; gsub(/[ *]/, "", id)
      if (id !~ ("^" re "$")) next
      if (id in expected) print "doc/rule-map.md: duplicate rule-map row " id
      split(id, parts, "-")
      owner = home[parts[1]]
      if (parts[1] == "VUL") {
        owner = $3; gsub(/[ `]/, "", owner)
      }
      if (!owner || skills[owner] != parts[1])
        print "doc/rule-map.md: " id " has invalid home " owner ". Name an existing skill for that prefix."
      expected[id] = owner
      print id > ids
      next
    }
    {
      line = $0
      while (match(line, "[*][*]" re "[*][*]")) {
        id = substr(line, RSTART + 2, RLENGTH - 4)
        name = FILENAME; sub(/\/SKILL.md$/, "", name); sub(/^.*\//, "", name)
        if (!(id in expected)) print "skills/" name "/SKILL.md: " id " is absent from doc/rule-map.md"
        else if (expected[id] != name)
          print "skills/" name "/SKILL.md: defines " id " belonging to " expected[id] ". Cite it without bold."
        if (defined[id]++) print "rule " id " is defined more than once. Keep only its home definition."
        line = substr(line, RSTART + RLENGTH)
      }
    }
    END {
      for (id in expected) if (!defined[id])
        print "skills/" expected[id] "/SKILL.md: rule-map rule " id " is not defined (as **" id "**)"
    }
  ' "$WORK/owners" "$RULE_MAP" "$SKILLS_DIR"/go-*/SKILL.md > "$WORK/rules" || err "cannot read rule definitions"
  while IFS= read -r message; do err "$message"; done < "$WORK/rules"
}
RULE_IDS=""
known_rule() { printf '%s\n' "$RULE_IDS" | grep -qx "$1"; }

check_skill() {
  local skill_dir="$1" name skill_md message lines go_skill=0
  name="$(basename "$skill_dir")"
  is_go_skill "$name" && go_skill=1
  skill_md="$skill_dir/SKILL.md"

  if [ ! -f "$skill_md" ]; then
    err "skills/$name: missing SKILL.md"
    return
  fi

  if message="$(ruby "$ROOT/scripts/check-frontmatter.rb" "$skill_dir" 2>&1)"; then
    if [ -n "$message" ]; then warn "skills/$name/SKILL.md: $message"; fi
    if command -v skills-ref >/dev/null 2>&1; then
      local portable="$skill_dir"
      if [ -f "$skill_dir/agents/openai.yaml" ]; then
        portable="$WORK/$name"
        mkdir -p "$portable" || { err "cannot prepare $portable"; return; }
        sed '1,/^---$/ { /^disable-model-invocation: true$/d; }' "$skill_md" > "$portable/SKILL.md"
      fi
      message="$(skills-ref validate "$portable" 2>&1)" || err "skills/$name: $message"
    fi
  else
    err "skills/$name/SKILL.md: $message"
  fi

  lines="$(wc -l < "$skill_md" | tr -d ' ')"
  [ "$lines" -le 500 ] || err "skills/$name/SKILL.md: $lines lines (hard limit 500)"
  [ "$lines" -le 200 ] || warn "skills/$name/SKILL.md: $lines lines (target 200)"

  local f
  while IFS= read -r f; do
    md_wikilinks "$f" | while IFS=$'\t' read -r l _; do err "$(rel "$f"):$l: wikilink"; done
    check_links "$f" "$skill_dir"
    check_paths "$f" "$go_skill"
    [ "$go_skill" -eq 1 ] && grep -nE "$ID_RE" "$f" >/dev/null 2>&1 && grep -oE "$ID_RE" "$f" | sort -u | while IFS= read -r id; do
      known_rule "$id" || err "$(rel "$f"): rule $id is not in doc/rule-map.md"
    done
    grep -niE '(^|[^a-z])(latest version|new in [0-9])' "$f" | while IFS= read -r l; do
      warn "$(rel "$f"):${l%%:*}: time-sensitive wording"
    done
  done < <(find "$skill_dir" -name '*.md' -type f | sort)

  if [ -d "$skill_dir/references" ]; then
    local links
    links="$(md_links "$skill_md" | cut -f2 | cut -d'#' -f1)"
    while IFS= read -r f; do
      if ! printf '%s\n' "$links" | grep -Fxq -- "${f#"$skill_dir"/}"; then
        err "$(rel "$f"): link this reference directly from skills/$name/SKILL.md"
      fi
      lines="$(wc -l < "$f" | tr -d ' ')"
      if [ "$lines" -gt 100 ]; then
        local toc
        toc="$(head -n 40 "$f" | grep -cE '\]\(#[a-z0-9_-]+\)' || true)"
        [ "$toc" -ge 2 ] || err "$(rel "$f"): $lines lines and no table of contents in the first 40 lines"
      fi
    done < <(find "$skill_dir/references" -name '*.md' -type f | sort)
  fi

  if [ -d "$skill_dir/scripts" ]; then
    while IFS= read -r f; do
      bash -n "$f" 2>/dev/null || err "$(rel "$f"): bash syntax error"
      if command -v shellcheck >/dev/null 2>&1; then
        shellcheck -S warning "$f" >/dev/null 2>&1 || warn "$(rel "$f"): shellcheck findings (run shellcheck $(rel "$f"))"
      fi
    done < <(find "$skill_dir/scripts" -name '*.sh' -type f | sort)
  fi

  check_evals "$name" "$go_skill"
}

check_evals() {
  local name="$1" go_skill="$2" file="$EVALS_DIR/$1.md"
  if ! "$ROOT/scripts/eval-skills.sh" --check "$name" >/dev/null; then
    err "evals/$name.md: fix the reported scenario errors"
    return
  fi
  local target
  while IFS= read -r target; do
    case "$target" in
      none) continue ;;
      '') err "evals/$name.md: end each near miss with → skill-name or → none" ;;
      *)
        if ! [[ "$target" =~ ^[a-z0-9]+(-[a-z0-9]+)*$ ]] || [ ! -f "$SKILLS_DIR/$target/SKILL.md" ]; then
          err "evals/$name.md: unknown near-miss target '$target', use a repo skill or none"
        fi ;;
    esac
  done < <(awk '
    /^## / { near = (tolower($0) ~ /near/); next }
    near && /^[0-9]+\. / {
      if (!sub(/.*→[ ]*/, "")) { print ""; next }
      print $1
    }' "$file")
  [ "$go_skill" -eq 1 ] || return 0
  grep -oE "$ID_RE" "$file" | sort -u | while IFS= read -r id; do
    known_rule "$id" || err "evals/$name.md: rule $id is not in doc/rule-map.md"
  done
}

main() {
  [ -f "$RULE_MAP" ] || { err "doc/rule-map.md not found"; exit 1; }
  check_rule_homes
  RULE_IDS="$(cat "$WORK/ids")"
  [ -n "$RULE_IDS" ] || err "doc/rule-map.md: no active rules found"
  local s
  local -a targets=()
  if [ "$#" -gt 0 ]; then
    for s in "$@"; do
      if ! [[ "$s" =~ ^[a-z0-9]+(-[a-z0-9]+)*$ ]] || [ ! -d "$SKILLS_DIR/$s" ]; then
        err "no skill named '$s'"
        continue
      fi
      targets+=("$SKILLS_DIR/$s")
    done
  else
    for s in "$SKILLS_DIR"/*/; do
      [ -d "$s" ] && targets+=("${s%/}")
    done
  fi
  [ "${#targets[@]}" -gt 0 ] || { err "no skills found in skills/"; return 1; }

  for s in "${targets[@]}"; do
    check_skill "$s"
  done

  if [ "$#" -eq 0 ]; then
    "$ROOT/scripts/skill-graph.sh" --check || err "skill graph validation failed"
  fi

  local errors warnings
  errors="$(grep -c '^error:' "$REPORT")"
  warnings="$(grep -c '^warning:' "$REPORT")"
  printf '%d error(s), %d warning(s)\n' "$errors" "$warnings"
  [ "$errors" -eq 0 ]
}

main "$@"
