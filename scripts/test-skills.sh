#!/usr/bin/env bash
# Regression tests for discovery and installation. Never use the caller's skill folders.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd -P)"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/test-skills.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT
export HOME="$WORK/test home"
unset CLAUDE_SKILLS_DIR AGENTS_SKILLS_DIR AGY_CONFIG_DIR STALE_SKILLS_DIRS

fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }

fixture="$WORK/go-project"
cp -R "$ROOT/skills/go-project" "$fixture"
check() { ruby "$ROOT/scripts/check-frontmatter.rb" "$fixture"; }
reject() {
  if check > "$WORK/output" 2>&1; then fail "accepted $1"; fi
  grep -Fq "$2" "$WORK/output" || { cat "$WORK/output" >&2; fail "$1 failed for the wrong reason"; }
}
check
original="$ROOT/skills/go-project/SKILL.md"
sed 's/^description: .*/description: Go tools: Use only when explicitly requested./' "$original" > "$fixture/SKILL.md"
reject 'invalid colon in YAML' 'invalid YAML'
sed 's/^description:.*/& # silently dropped/' "$original" > "$fixture/SKILL.md"
reject 'truncated description' 'YAML comments'
sed '/^name:/p' "$original" > "$fixture/SKILL.md"
reject 'duplicate name' 'duplicate key'
sed '/^disable-model-invocation:/d' "$original" > "$fixture/SKILL.md"
reject 'automatic Claude invocation' 'disable-model-invocation'
cp "$original" "$fixture/SKILL.md"
printf 'policy:\n  # allow_implicit_invocation: false\n  allow_implicit_invocation: true\n' > "$fixture/agents/openai.yaml"
reject 'commented Codex policy' 'policy.allow_implicit_invocation'
printf 'ok    skill metadata and invocation policies\n'

install_skills() { "$ROOT/scripts/install.sh" "$@" > "$WORK/install.log" 2>&1; }
claude="$HOME/.claude/skills"
shared="$HOME/.agents/skills"
agy="$HOME/.gemini/config"
mkdir -p "$agy" "$HOME/.codex/skills/.system" "$claude/synced" "$HOME/other"
install_skills --dry-run
[ ! -e "$shared" ] && [ ! -e "$agy/skills.json" ] || fail 'dry run changed the home directory'
if install_skills go-domain ../skills/go-ui; then fail 'accepted a path as a skill name'; fi
[ ! -e "$shared" ] || fail 'invalid arguments partially installed skills'

ln -s "$HOME/other" "$claude/go-plan"
mkdir -p "$shared/go-plan" "$HOME/.gemini/skills/go-plan" "$agy/skills/go-plan"
printf 'keep\n' > "$shared/go-plan/SKILL.md"
install_skills go-plan
[ "$(readlink "$claude/go-plan")" = "$HOME/other" ] || fail 'replaced an unrelated link'
[ -f "$shared/go-plan/SKILL.md" ] || fail 'replaced an unrelated directory'
install_skills --replace --remove-legacy
for link in "$claude"-backup/*/go-plan; do
  [ -L "$link" ] && [ "$(readlink "$link")" = "$HOME/other" ] || fail 'missing symlink backup'
done
grep -qx keep "$shared"-backup/*/go-plan/SKILL.md || fail 'missing directory backup'
for dir in "$HOME/.gemini/skills-backup"/*/go-plan "$agy/skills-backup"/*/go-plan; do
  [ -d "$dir" ] || fail "missing backup $dir"
done
install_skills
for md in "$ROOT"/skills/*/SKILL.md; do
  dir="${md%/*}"
  for target in "$claude" "$shared"; do
    [ "$(readlink "$target/${dir##*/}")" = "$dir" ] || fail "wrong link for $dir"
  done
done
ruby -rjson -e 'abort unless JSON.parse(File.read(ARGV[0])) == {"entries"=>[{"path"=>ARGV[1]}]}' "$agy/skills.json" "$ROOT/skills"

install_skills --uninstall go-domain
[ ! -L "$shared/go-domain" ] && [ -L "$shared/go-plan" ] && [ -f "$agy/skills.json" ] || fail 'uninstall ignored skill selection'
install_skills --uninstall
[ ! -L "$shared/go-plan" ] && [ ! -e "$agy/skills.json" ] || fail 'uninstall left managed entries'
[ -d "$claude/synced" ] && [ -d "$HOME/.codex/skills/.system" ] || fail 'changed managed folders'
printf '{"entries":[{"path":"other"}]}\n' > "$agy/skills.json"
cp "$agy/skills.json" "$WORK/manifest"
mkdir -p "$agy/skills/go-plan" "$HOME/.gemini/skills/go-plan"
install_skills --remove-legacy go-plan
[ -d "$agy/skills/go-plan" ] && [ -d "$HOME/.gemini/skills/go-plan" ] || fail 'removed a skill before Antigravity could see its replacement'
install_skills --uninstall
cmp "$WORK/manifest" "$agy/skills.json" || fail 'rewrote an unrelated manifest'
if CLAUDE_SKILLS_DIR="$WORK/manifest" install_skills go-plan; then fail 'ignored failed mkdir'; fi
printf 'ok    install, backups, stale copies, repeat install and removal\n'

repo="$WORK/review"
mkdir -p "$repo/doc" "$repo/evals" "$repo/scripts"
cp "$ROOT"/scripts/{check-skills.sh,check-frontmatter.rb,eval-skills.sh,skill-prefixes.tsv} "$repo/scripts/"
ln -s "$ROOT/skills" "$repo/skills"
cp "$ROOT/doc/rule-map.md" "$repo/doc/"
sed 's/^### B2 /### B102 /' "$ROOT/evals/go-plan.md" > "$repo/evals/go-plan.md"
cd "$repo"
scripts/eval-skills.sh --list go-plan | awk '/^go-plan:B/ { print $1 }' > listed
scripts/eval-skills.sh --dry-run echo go-plan | awk '{ print $3 }' > run
[ -s listed ] && cmp listed run || fail 'behavior IDs differ between --list and --dry-run'
scripts/eval-skills.sh --run 'cat >/dev/null && echo' --out logs go-plan | awk '/^running / { print $2 }' > executed
cmp listed executed || fail 'agent reading stdin swallowed later scenarios'
if scripts/eval-skills.sh --run echo --out repeated go-plan go-plan > output 2>&1; then
  fail 'repeated eval selection would overwrite transcripts'
fi
[ ! -d repeated ] || fail 'agent ran before checking the full selection'
cp evals/go-plan.md good.md
sed 's/^\*\*Prompt:\*\* .*/**Prompt:**  /' good.md > evals/go-plan.md
if scripts/eval-skills.sh --dry-run echo go-plan > output 2>&1; then fail 'accepted empty behavior prompts'; fi
grep -Fq 'missing **Prompt:**' output || fail 'wrong empty prompt diagnostic'
: > evals/go-plan.md
if scripts/eval-skills.sh --run echo --out empty go-plan > output 2>&1; then fail 'empty eval reported success'; fi
[ ! -d empty ] || fail 'empty suite reached execution'
cp good.md evals/go-plan.md
printf '\n### B1 Duplicate\n**Prompt:** "Test"\n**Must satisfy:** PLN-01\n**Failure looks like:** Duplicate ID.\n' >> evals/go-plan.md
if scripts/eval-skills.sh --check go-plan > output 2>&1; then fail 'accepted duplicate case ID'; fi
grep -Fq 'duplicate behavior ID B1' output || fail 'wrong behavior ID diagnostic'
cp good.md evals/go-plan.md
printf 'ok    stable and unique behavior IDs\n'

cp doc/rule-map.md original-map
printf '\n| VUL-99 | go-vuln-case | Missing definition | test |\n' >> doc/rule-map.md
if scripts/check-skills.sh go-plan > output 2>&1; then fail 'accepted an undefined rule'; fi
grep -Fq 'VUL-99 is not defined' output || fail 'wrong missing rule diagnostic'
cp original-map doc/rule-map.md
grep '^| VUL-05 ' original-map >> doc/rule-map.md
if scripts/check-skills.sh go-plan > output 2>&1; then fail 'accepted repeated rule map entry'; fi
grep -Fq 'duplicate rule-map row VUL-05' output || fail 'wrong duplicate row diagnostic'
cp original-map doc/rule-map.md
printf '\n| VUL-99 | go-vuln-missing | Missing home | test |\n' >> doc/rule-map.md
if scripts/check-skills.sh go-plan > output 2>&1; then fail 'accepted nonexistent rule home'; fi
grep -Fq 'VUL-99 has invalid home go-vuln-missing' output || fail 'wrong rule owner diagnostic'
printf 'ok    shared rule owners exist\n'

cp original-map doc/rule-map.md
grep '^| PAT-01 ' original-map >> doc/rule-map.md
if scripts/check-skills.sh go-plan > output 2>&1; then fail 'accepted duplicate pattern rule'; fi
grep -Fq 'duplicate rule-map row PAT-01' output || fail 'missed pattern prefix'
sed '/^go-hexagonal[[:space:]]/d' "$ROOT/scripts/skill-prefixes.tsv" > scripts/skill-prefixes.tsv
if scripts/check-skills.sh go-plan > output 2>&1; then fail 'accepted missing family'; fi
grep -Fq 'skills/go-hexagonal: register its rule prefix' output || fail 'wrong unregistered prefix diagnostic'
printf 'ok    rule prefixes cover the complete catalog\n'
