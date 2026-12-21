#!/usr/bin/env bash
# Parses, validates and optionally runs the eval scenarios in evals/*.md.
#
# Usage:
#   scripts/eval-skills.sh --check [skill...]            # validate every scenario's structure (CI-safe)
#   scripts/eval-skills.sh --list [skill...]             # list all Trigger, Near-miss and Behavior cases
#   scripts/eval-skills.sh --dry-run <cmd> [skill...]    # show commands --run would invoke
#   scripts/eval-skills.sh --run <cmd> [skill...]        # run behavior prompts through <cmd> and save logs
#
# Runs under bash 3.2 (macOS) and Linux.

set -u

ROOT="$(cd "$(dirname "$0")/.." && pwd -P)"
EVALS_DIR="$ROOT/evals"
SKILLS_DIR="$ROOT/skills"

MODE=""
AGENT_CMD=""
OUT_DIR=""

usage() {
  cat <<'EOF'
Usage: scripts/eval-skills.sh <mode> [options] [skill...]

Modes:
  --check                  Validate eval scenario fields across evals/*.md (no LLM required)
  --list                   List every Trigger, Near-miss and Behavior scenario
  --dry-run <agent-cmd>    Print the commands --run would execute
  --run <agent-cmd>        Execute each Behavior prompt via <agent-cmd> and write transcripts
                           to --out DIR (default: mktemp dir)
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --check | --list)
      MODE="${1#--}"
      shift
      ;;
    --dry-run | --run)
      MODE="${1#--}"
      [ "$#" -ge 2 ] || { echo "error: $1 requires an agent command" >&2; exit 2; }
      AGENT_CMD="$2"
      shift 2
      ;;
    --out)
      [ "$#" -ge 2 ] || { echo "error: --out requires a directory" >&2; exit 2; }
      OUT_DIR="$2"
      shift 2
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    --)
      shift
      break
      ;;
    -*)
      echo "error: unknown flag '$1'" >&2
      usage >&2
      exit 2
      ;;
    *)
      break
      ;;
  esac
done

[ -n "$MODE" ] || { usage >&2; exit 2; }

collect_evals() {
  if [ "$#" -gt 0 ]; then
    local s selected=" "
    for s in "$@"; do
      if ! [[ "$s" =~ ^[a-z0-9]+(-[a-z0-9]+)*$ ]] || [ ! -f "$EVALS_DIR/$s.md" ]; then
        echo "error: evals/$s.md not found" >&2
        return 1
      fi
      case "$selected" in
        *" $s "*) echo "error: repeated eval selection $s" >&2; return 1 ;;
      esac
      selected="$selected$s "
      printf '%s\n' "$EVALS_DIR/$s.md"
    done
  else
    find "$EVALS_DIR" -maxdepth 1 -name '*.md' -type f | sort
  fi
}

check_file() {
  local file="$1" name errors
  name="$(basename "$file" .md)"
  if [ ! -f "$SKILLS_DIR/$name/SKILL.md" ]; then
    echo "error: evals/$name.md has no matching skills/$name/SKILL.md" >&2
    return 1
  fi
  errors="$(awk -v name="$name" '
    function flush_behavior() {
      if (b_title == "") return
      if (!has_prompt) { printf "error: evals/%s.md: %s missing **Prompt:**\n", name, b_title; errs++ }
      if (!has_satisfy) { printf "error: evals/%s.md: %s missing **Must satisfy:**\n", name, b_title; errs++ }
      if (!has_failure) { printf "error: evals/%s.md: %s missing **Failure looks like:**\n", name, b_title; errs++ }
    }
    /^## / {
      flush_behavior()
      b_title = ""
      s = tolower($0)
      sec = (s ~ /trigger/) ? "t" : (s ~ /near/) ? "n" : (s ~ /behavior/) ? "b" : ""
      next
    }
    sec == "t" && /^[0-9]+\. / { t++; next }
    sec == "n" && /^[0-9]+\. / { n++; next }
    sec == "b" && /^### / {
      flush_behavior()
      b++
      if ($2 !~ /^B[1-9][0-9]*$/) {
        printf "error: evals/%s.md: expected a behavior ID like B1 in %s\n", name, $0; errs++
      } else if (seen[$2]++) {
        printf "error: evals/%s.md: duplicate behavior ID %s\n", name, $2; errs++
      }
      b_title = $0
      sub(/^### +/, "", b_title)
      has_prompt = 0; has_satisfy = 0; has_failure = 0; field = ""
      next
    }
    sec == "b" && b_title != "" {
      if (sub(/^\*\*Prompt:\*\*/, "")) {
        if (field != "") { printf "error: evals/%s.md: %s repeated or misplaced **Prompt:**\n", name, b_title; errs++ }
        field = "prompt"
      } else if (sub(/^\*\*Must satisfy:\*\*/, "")) field = "satisfy"
      else if (sub(/^\*\*Failure looks like:\*\*/, "")) field = "failure"
      if ($0 !~ /[^[:space:]]/) next
      if (field == "prompt") has_prompt = 1
      if (field == "satisfy") has_satisfy = 1
      if (field == "failure") has_failure = 1
    }
    END {
      flush_behavior()
      if (t < 3 || n < 2 || b < 3) {
        printf "error: evals/%s.md: need at least 3 triggers, 2 near misses and 3 behavior scenarios\n", name; errs++
      }
      printf "SUMMARY %s %d %d %d %d\n", name, t + 0, n + 0, b + 0, errs + 0
    }
  ' "$file")" || return 1

  printf '%s\n' "$errors" | grep '^error:' >&2 || true
  local summary
  summary="$(printf '%s\n' "$errors" | grep '^SUMMARY ' | tail -n 1)"
  set -- $summary
  local s_name="$2" s_t="$3" s_n="$4" s_b="$5" s_err="$6"
  printf '%-34s triggers=%-2d near=%-2d behavior=%-2d\n' "$s_name" "$s_t" "$s_n" "$s_b"
  [ "$s_err" -eq 0 ]
}

list_file() {
  local file="$1" name
  name="$(basename "$file" .md)"
  awk -v name="$name" '
    /^## / {
      s = tolower($0)
      sec = (s ~ /trigger/) ? "t" : (s ~ /near/) ? "n" : (s ~ /behavior/) ? "b" : ""
      next
    }
    sec == "t" && /^[0-9]+\. / { t++; printf "%s:T%d\t%s\n", name, t, $0 }
    sec == "n" && /^[0-9]+\. / { n++; printf "%s:N%d\t%s\n", name, n, $0 }
    sec == "b" && /^### / { id = $2; sub(/^### +/, ""); printf "%s:%s\t%s\n", name, id, $0 }
  ' "$file"
}

run_behaviors() {
  local file="$1" dry="$2" dir="$3" name
  name="$(basename "$file" .md)"
  awk -v name="$name" '
    function emit() {
      if (id != "" && prompt != "") {
        gsub(/\n/, " ", prompt)
        printf "%s\t%s\n", id, prompt
      }
    }
    /^## / { emit(); id = ""; prompt = ""; in_b = (tolower($0) ~ /behavior/); next }
    in_b && /^### / {
      emit()
      id = $2
      prompt = ""
      in_prompt = 0
      next
    }
    in_b && /^\*\*Prompt:\*\*/ {
      p = $0; sub(/^\*\*Prompt:\*\* */, "", p)
      prompt = p
      in_prompt = 1
      next
    }
    in_b && /^\*\*(Must satisfy|Failure looks like):\*\*/ { in_prompt = 0; next }
    in_b && in_prompt { prompt = prompt " " $0 }
    END { emit() }
  ' "$file" | while IFS=$'\t' read -r bid prompt; do
    [ -n "$bid" ] || continue
    if [ "$dry" -eq 1 ]; then
      printf '[dry-run] %s %s:%s -> %s\n' "$AGENT_CMD" "$name" "$bid" "$prompt"
    else
      local log="$dir/${name}-${bid}.log"
      printf 'running %s:%s -> %s\n' "$name" "$bid" "$log"
      if ! sh -c "$AGENT_CMD \"\$1\"" _ "$prompt" </dev/null > "$log" 2>&1; then
        echo "FAIL $name:$bid (see $log)" >&2
        return 1
      fi
    fi
  done
}

files="$(collect_evals "$@")" || exit 1
failures=0

if [ "$MODE" != check ]; then
  while IFS= read -r f; do
    [ -n "$f" ] || continue
    check_file "$f" >/dev/null || exit 1
  done <<EOF
$files
EOF
fi

case "$MODE" in
  check)
    total_files=0
    while IFS= read -r f; do
      [ -n "$f" ] || continue
      total_files=$((total_files + 1))
      check_file "$f" || failures=$((failures + 1))
    done <<EOF
$files
EOF
    printf 'checked %d eval file(s), %d failure(s)\n' "$total_files" "$failures"
    [ "$failures" -eq 0 ]
    ;;
  list)
    while IFS= read -r f; do
      [ -n "$f" ] || continue
      list_file "$f"
    done <<EOF
$files
EOF
    ;;
  dry-run)
    while IFS= read -r f; do
      [ -n "$f" ] || continue
      run_behaviors "$f" 1 ""
    done <<EOF
$files
EOF
    ;;
  run)
    if [ -z "$OUT_DIR" ]; then
      OUT_DIR="$(mktemp -d "${TMPDIR:-/tmp}/eval-skills.XXXXXX")" || exit 1
    else
      mkdir -p "$OUT_DIR" || exit 1
    fi
    printf 'writing eval transcripts to %s\n' "$OUT_DIR"
    while IFS= read -r f; do
      [ -n "$f" ] || continue
      run_behaviors "$f" 0 "$OUT_DIR" || failures=$((failures + 1))
    done <<EOF
$files
EOF
    [ "$failures" -eq 0 ]
    ;;
esac
