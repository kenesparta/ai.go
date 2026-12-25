# AGENTS.md

This repo holds thirty-three Go skills in the open Agent Skills format (`skills/<name>/SKILL.md`), loaded by Claude Code, Codex, Gemini CLI and Antigravity CLI: twenty-one for planning, designing, building and delivering Go projects (`go-*`), and twelve that run a Go vulnerability program (`go-vuln-*`, which share the `VUL-` prefix and name each rule's home in the rule map). All skills follow `doc/conventions.md`, `doc/authoring.md` and `doc/rule-map.md`. Read only what the task needs.

## Docs map

| Read | When |
|---|---|
| [doc/conventions.md](doc/conventions.md) | Before writing any rule or example. A skill may say less than it, never something different. §0 lists the goals every rule serves. |
| [doc/authoring.md](doc/authoring.md) | Before creating or restructuring a skill: frontmatter, descriptions, size limits, links, the shared example model. |
| [doc/rule-map.md](doc/rule-map.md) | Before adding, moving or rewording a rule: its one home and its source. |
| [doc/style-guides.md](doc/style-guides.md) | Before adopting, citing or departing from Effective Go, Go Code Review Comments, Go Test Comments, Google's Go Style Guide or go.dev security guidance: where each item landed. |
| [doc/graph-eng/intro.md](doc/graph-eng/intro.md) | Before adding, renaming or removing a skill, or a hand-off between skills: the nodes, edges and invariants of the skill graph. |
| [doc/trust-audit.md](doc/trust-audit.md) | Before adding a rule: whether a check (a type, a linter, a `depguard`/`forbidigo` ban, `tools/checkrules`, a test) can carry it instead of prose, and where each skill's rules are checked today. |

## Layout

```
skills/<name>/        SKILL.md, references/, assets/, scripts/, agents/openai.yaml (explicit-only skills)
evals/<name>.md       trigger, near-miss and behavior scenarios; never loaded into an agent's context
model/                the shared example model as a compiling Go module
scripts/              check-skills.sh (validation), skill-graph.sh (the generated skill graph), install.sh (links into ~/.claude/skills and ~/.agents/skills, lists skills/ in agy's ~/.gemini/config/skills.json), test-go-examples.sh, test-ui-examples.mjs
doc/                  conventions, authoring standard, rule map, style guides, trust audit, graph-eng/ (skill graph)
```

## Commands

```bash
scripts/check-skills.sh [skill...]             # must pass before any commit that touches skills/, evals/ or doc/rule-map.md;
                                               # a full run (no arguments) also runs scripts/skill-graph.sh --check
scripts/eval-skills.sh --check                 # validates eval scenario structure across evals/*.md (--list / --dry-run / --run to execute)
scripts/skill-graph.sh                         # after changing which skills a skill names, which rules it cites or its near misses;
                                               # commit the regenerated doc/graph-eng/skills.md with the change
(cd model && test -z "$(gofmt -l .)" && go vet ./... && golangci-lint run && go run ./tools/checkrules && go test -race ./...)
                                               # tests, race detector, linter and deterministic workspace rules on the shared model
go test -race skills/go-prd-writer/scripts/*.go  # check the offline feature dependency helper
go test -race skills/go-github-workflow/scripts/*.go  # check the offline GitHub ruleset helper
scripts/test-go-examples.sh                    # compile and test Go skill examples against model/
node --test scripts/test-ui-examples.mjs       # check frontend client examples against generated bindings
skills/go-project/scripts/test-scaffold.sh     # after any change to go-project assets or scripts
skills/go-vuln-ledger/scripts/test-check-ledger.sh  # after any change to check-ledger.sh
scripts/install.sh --dry-run                   # see what an install would change
```

## Rules

- **One home per rule.** A rule is defined (`**DOM-07**`) in exactly one `SKILL.md`, the one matching its prefix (for `VUL-`, the one its rule-map Home column names). Other skills cite the ID without bold. Never renumber or reuse an ID; retire it in rule-map §8.
- **Change conventions first.** To change a technical decision, edit `doc/conventions.md`, then every skill that mentions it (grep the old term), then `doc/rule-map.md`.
- **Examples come from the model.** Every Good example in a `go-*` skill uses the names in authoring §6 and either is an excerpt of `model/` or compiles against it. When an example needs a type the model lacks, add it to the model (with a test) and to authoring §6.
- **A check before prose.** When the same authoring mistake comes up twice (a broken link, a missing ID, a description YAML truncates), add the check to `scripts/check-skills.sh` with a message that names the fix, instead of another line here. When a skill rule can be checked by `go vet`, `golangci-lint` (`gosec`, `depguard`, `forbidigo`, `exhaustive`), or `tools/checkrules`, add the check to the scaffold and the model, and keep the rule's prose for the why.
- **Evals before bodies.** Write or update `evals/<name>.md` before the skill text it tests.
- **Versions only in `skills/go-project/assets/`.** Skill prose never says "latest" or names a module version. The exception is advisory data in `go-vuln-*` examples (affected and fixed versions), never a recommended version.
- **Bump `metadata.version`** in a skill's frontmatter on every content change.
- **No links out of a skill.** Name another skill in prose ("see the `go-security` skill"); relative paths break when skills install separately. References never link to other references.

## Eval file format

`scripts/check-skills.sh` counts these sections:

```markdown
# Evals: <skill>

## Trigger
1. "<prompt that should load the skill>"        (≥ 3)

## Near miss
1. "<prompt that should not load it>" → <skill it should load instead, or none>   (≥ 2)

## Behavior
### B1 <short title>                            (≥ 3)
**Prompt:** <prompt or starting code>
**Must satisfy:** <rule IDs>
**Failure looks like:** <the bug a weak answer contains>
```
