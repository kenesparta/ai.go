#!/usr/bin/env bash
# Installs every skill in skills/ for the coding agents on this machine, so every project
# sees them and edits in this repo take effect immediately:
#   Claude Code             a symlink per skill in ~/.claude/skills/
#   Codex, Gemini CLI       a symlink per skill in ~/.agents/skills/
#   Antigravity CLI (agy)   one entry for this repo's skills/ folder in
#                           ~/.gemini/config/skills.json, written only when that folder
#                           exists and the file doesn't (an existing file is never edited)
#
# Usage: scripts/install.sh [options] [skill-name...]
#   --dry-run         print what would change, change nothing
#   --uninstall       remove matching links to this repo. With no names, also remove a
#                     skills.json that holds only this repo's entry
#   --replace         move an existing folder or symlink of the same name to the backup folder
#                     instead of skipping it
#   --remove-legacy   clear old copies of these skills out of Codex, Gemini and Antigravity
#                     per-agent folders so overlapping descriptions don't both trigger
#
# Override locations with CLAUDE_SKILLS_DIR, AGENTS_SKILLS_DIR, AGY_CONFIG_DIR and STALE_SKILLS_DIRS.

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd -P)"
SKILLS_DIR="$ROOT/skills"
CLAUDE_DIR="${CLAUDE_SKILLS_DIR:-$HOME/.claude/skills}"
AGENTS_DIR="${AGENTS_SKILLS_DIR:-$HOME/.agents/skills}"
AGY_DIR="${AGY_CONFIG_DIR:-$HOME/.gemini/config}"
STALE_DIRS=("$HOME/.codex/skills")
AGY_SKILL_DIRS=("$AGY_DIR/skills" "$HOME/.gemini/antigravity-cli/skills" "$HOME/.gemini/antigravity/skills")
agy_installed=0
STAMP="$(date +%Y%m%d-%H%M%S)-$$"
LEGACY=""

dry_run=0
uninstall=0
replace=0
remove_legacy=0
names=()
selected=0

for arg in "$@"; do
  case "$arg" in
    --dry-run) dry_run=1 ;;
    --uninstall) uninstall=1 ;;
    --replace) replace=1 ;;
    --remove-legacy) remove_legacy=1 ;;
    -h | --help) awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"; exit 0 ;;
    -*) printf 'unknown option: %s\n' "$arg" >&2; exit 2 ;;
    *)
      if ! [[ "$arg" =~ ^[a-z0-9]+(-[a-z0-9]+)*$ ]] || [ ! -f "$SKILLS_DIR/$arg/SKILL.md" ]; then
        printf 'no skill named %s\n' "$arg" >&2
        exit 2
      fi
      names+=("$arg")
      selected=1 ;;
  esac
done

if [ "$selected" -eq 0 ]; then
  for md in "$SKILLS_DIR"/*/SKILL.md; do
    [ -f "$md" ] || continue
    dir="${md%/*}"
    names+=("${dir##*/}")
  done
fi
[ "${#names[@]}" -gt 0 ] || { echo 'no skills found' >&2; exit 1; }

run() {
  if [ "$dry_run" -eq 1 ]; then
    printf '  would run: %s\n' "$*"
  else
    "$@"
  fi
}

backup() {
  local target_dir="$1" name="$2" dest
  dest="$(dirname "$target_dir")/$(basename "$target_dir")-backup/$STAMP"
  if [ -e "$dest/$name" ] || [ -L "$dest/$name" ]; then
    printf 'refusing to replace backup %s/%s\n' "$dest" "$name" >&2
    exit 1
  fi
  run mkdir -p "$dest"
  run mv "$target_dir/$name" "$dest/$name"
  [ "$dry_run" -eq 1 ] || printf '  moved %s/%s to %s/\n' "$target_dir" "$name" "$dest"
}

links_here() {
  [ -L "$1" ] && [ "$(readlink "$1")" = "$SKILLS_DIR/${1##*/}" ]
}

install_into() {
  local target_dir="$1" name src dest
  printf '%s\n' "$target_dir"
  run mkdir -p "$target_dir"
  for name in "${names[@]}"; do
    src="$SKILLS_DIR/$name"
    dest="$target_dir/$name"
    if links_here "$dest"; then
      printf '  ok        %s\n' "$name"
      continue
    elif [ -e "$dest" ] || [ -L "$dest" ]; then
      if [ "$replace" -eq 1 ]; then
        backup "$target_dir" "$name"
      else
        printf '  skipped   %s (already exists, rerun with --replace to back it up)\n' "$name"
        continue
      fi
    fi
    run ln -s "$src" "$dest"
    [ "$dry_run" -eq 1 ] || printf '  linked    %s\n' "$name"
  done
  if [ "$remove_legacy" -eq 1 ] && [ -n "$LEGACY" ]; then
    for name in $LEGACY; do
      if [ -e "$target_dir/$name" ] || [ -L "$target_dir/$name" ]; then
        backup "$target_dir" "$name"
      fi
    done
  fi
}

clean_stale() {
  local target_dir="$1" name
  [ -d "$target_dir" ] || return 0
  if [ "$target_dir" -ef "$CLAUDE_DIR" ] || [ "$target_dir" -ef "$AGENTS_DIR" ] || [ "$target_dir" -ef "$SKILLS_DIR" ]; then
    return 0
  fi
  printf '%s\n' "$target_dir"
  for name in "${names[@]}" $LEGACY; do
    if [ -e "$target_dir/$name" ] || [ -L "$target_dir/$name" ]; then
      backup "$target_dir" "$name"
    fi
  done
}

json_escape() {
  printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}

agy_manifest() {
  printf '{\n  "entries": [\n    { "path": "%s" }\n  ]\n}\n' "$(json_escape "$SKILLS_DIR")"
}

install_agy() {
  local manifest="$AGY_DIR/skills.json" entry
  entry="\"$(json_escape "$SKILLS_DIR")\""
  printf '%s\n' "$manifest"
  if [ ! -d "$AGY_DIR" ]; then
    printf '  skipped   (no %s: Antigravity CLI is not set up on this machine)\n' "$AGY_DIR"
    return 0
  elif [ ! -e "$manifest" ] && [ ! -L "$manifest" ]; then
    if [ "$dry_run" -eq 1 ]; then
      printf '  would write an entry for %s\n' "$SKILLS_DIR"
    else
      agy_manifest > "$manifest"
      printf '  wrote     an entry for %s\n' "$SKILLS_DIR"
    fi
  elif grep -qF "$entry" "$manifest"; then
    printf '  ok        entry for %s\n' "$SKILLS_DIR"
  else
    printf '  skipped   (the file has other entries; add { "path": %s } to "entries" by hand)\n' "$entry"
    return 0
  fi
  agy_installed=1
}

uninstall_agy() {
  local manifest="$AGY_DIR/skills.json" entry
  entry="\"$(json_escape "$SKILLS_DIR")\""
  printf '%s\n' "$manifest"
  if [ ! -f "$manifest" ] || ! grep -qF "$entry" "$manifest"; then
    return 0
  fi
  if [ "$(tr -d '[:space:]' < "$manifest")" = "$(agy_manifest | tr -d '[:space:]')" ]; then
    run rm "$manifest"
    [ "$dry_run" -eq 1 ] || printf '  removed   (it held only the entry for this repo)\n'
  else
    printf '  kept      (the file has other entries; remove { "path": %s } by hand)\n' "$entry"
  fi
}

uninstall_from() {
  local target_dir="$1" link name
  [ -d "$target_dir" ] || return 0
  printf '%s\n' "$target_dir"
  local -a links=()
  if [ "$selected" -eq 1 ]; then
    for name in "${names[@]}"; do links+=("$target_dir/$name"); done
  else
    links=("$target_dir"/*)
  fi
  for link in "${links[@]}"; do
    if links_here "$link"; then
      run rm "$link"
      [ "$dry_run" -eq 1 ] || printf '  removed   %s\n' "$(basename "$link")"
    fi
  done
}

if [ "$uninstall" -eq 1 ]; then
  uninstall_from "$CLAUDE_DIR"
  uninstall_from "$AGENTS_DIR"
  if [ "$selected" -eq 0 ]; then uninstall_agy; fi
else
  for dir in "$CLAUDE_DIR" "$AGENTS_DIR"; do
    if [ "$dir" -ef "$SKILLS_DIR" ]; then
      printf 'refusing to install over the source directory %s\n' "$dir" >&2
      exit 1
    fi
  done
  install_into "$CLAUDE_DIR"
  install_into "$AGENTS_DIR"
  install_agy
fi

if [ -n "${STALE_SKILLS_DIRS:-}" ]; then
  read -r -a STALE_DIRS <<< "$STALE_SKILLS_DIRS"
elif [ "$uninstall" -eq 1 ] || [ "$agy_installed" -eq 1 ]; then
  STALE_DIRS+=("$HOME/.gemini/skills" "${AGY_SKILL_DIRS[@]}")
elif [ ! -d "$AGY_DIR" ]; then
  STALE_DIRS+=("$HOME/.gemini/skills")
fi
for dir in "${STALE_DIRS[@]}"; do
  if [ "$uninstall" -eq 1 ]; then
    uninstall_from "$dir"
  elif [ "$remove_legacy" -eq 1 ]; then
    clean_stale "$dir"
  fi
done
