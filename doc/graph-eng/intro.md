# Graph engineering

The skills in this repo form a graph. An agent walks it at run time, one hop at a time; a maintainer edits it at write time. Graph engineering means designing that graph on purpose: what each node holds, which edges exist, which invariants they keep, and which check enforces each invariant. [skills.md](skills.md) is the generated view of the current graph.

Contents:

1. [Why a graph](#why-a-graph)
2. [Nodes](#nodes)
3. [Edges](#edges)
4. [The process graph](#the-process-graph)
5. [Invariants](#invariants)
6. [Changing the graph](#changing-the-graph)

## Why a graph

A user may install a skill without this repo's docs or model. Agents discover skills by name and description, then load the selected `SKILL.md` and relevant references. Invocation policies and context limits can hide descriptions. Each hop costs context. A missing edge means the agent never reaches the rule it needed; a wrong edge loads a skill that competes with the right one. Claude Code, Codex and Antigravity CLI install each skill on its own, so an edge between two skills can't be a relative link: it is a name the agent resolves itself.

## Nodes

| Node | Lives in | Reaches an agent | Holds |
|---|---|---|---|
| Description | `SKILL.md` frontmatter | during discovery, subject to policy and context limits | what the skill covers, when to use it, its near misses |
| Skill body | `SKILL.md` | when the description triggers, or by name (explicit-only) | rules (ID, one line, the reason), workflow, review checklist, reference index |
| Reference | `references/<topic>.md` | when the body says "read when …" applies | Bad and Good examples, procedures, templates, pitfalls |
| Asset or script | `assets/`, `scripts/` | when a workflow step uses it | templates to copy, deterministic steps |
| Rule | a bold ID in one `SKILL.md` | with its skill | one checkable imperative |
| Eval | `evals/<skill>.md` | never | trigger, near-miss and behavior scenarios |
| Convention | `doc/` | never | the decisions every rule follows, and why |
| Model | `model/` | never | the compiling Go source of every Good example |

## Edges

| Edge | From → to | Written as | Checked by |
|---|---|---|---|
| triggers | a prompt → a description | the description's "Use when …" (explicit-only skills: the name) | the eval's Trigger and Near miss prompts |
| discloses | `SKILL.md` → a reference | a relative link with "read when …" | `check-skills.sh`: resolves, stays inside the skill, one level deep, anchor exists |
| names | a skill → a skill | prose: "see the `go-security` skill", "Use Y for X" | `skill-graph.sh --check`: the target exists |
| cites | a skill → a rule's home | the plain ID; bold only at its home | `check-skills.sh`: the ID is in the rule map and defined once |
| near miss | an eval → a neighbor | "→ `<skill>`" under Near miss | `skill-graph.sh --check`: the target exists |
| example from | a Good example → the model | an excerpt, or code that compiles against it | `model/` Go gate + `test-go-examples.sh` in CI |
| precedence | conventions → layer skill → `go-best-practices` | one sentence in each skill's intro | review |

## The process graph

The layer skills load by description while Go code is being written. The explicit process skills run one stage of the work and hand off to the next by name:

```mermaid
flowchart TD
  idea([Go product brief]) --> prd[go-prd-writer]
  prd --> system[go-system-design]
  system --> infra[go-infrastructure-design]
  system -->|explicit blueprint| arch[go-architecture]
  system --> spec[go-spec-writer]
  spec --> build[go-implement-feature]
  build --> layers
  arch --> spec
  project --> github[go-github-workflow]
  arch -->|explicit scaffold| project[go-project]
  project --> layers
  change([a change to an existing Go repo]) --> plan[go-plan]
  plan --> layers
  subgraph layers [layer skills, loaded by description]
    ddd[go-ddd]
    hex[go-hexagonal]
    patterns[go-design-patterns]
    contracts[go-api-design]
    domain[go-domain]
    application[go-application]
    adapters[go-adapters]
    desktop[go-desktop]
    ui[go-ui]
    security[go-security]
    performance[go-performance]
    bp[go-best-practices]
  end
  findings([govulncheck, osv-scanner, gosec, pentest, alert]) --> vprogram[go-vuln-program]
  onboarding[go-vuln-onboarding] -.->|docs/security, scans| vprogram
  subgraph vuln [vulnerability program, one agent, state in docs/security]
    vprogram --> vledger[go-vuln-ledger]
    vledger --> vexploit[go-vuln-exploitability]
    vledger --> vcode[go-vuln-code]
    vexploit -.-> vruntime[go-vuln-runtime-evidence]
    vexploit --> vprio[go-vuln-prioritization]
    vcode --> vprio
    vprio --> vremed[go-vuln-remediation]
    vremed --> vupgrade[go-vuln-upgrade]
    vremed --> vreduce[go-vuln-scope-reduction]
    vremed --> vverify[go-vuln-verify]
    vexploit -.->|decision, not a fix| vcase[go-vuln-case]
    vremed -.-> vcase
  end
  vcode --> layers
```

## Invariants

1. **One home per rule.** Defined in bold in exactly one `SKILL.md`; cited without bold elsewhere. Enforced by `check-skills.sh`.
2. **Disclosure is one level deep.** `SKILL.md` links to references; references never link to other references. Enforced by `check-skills.sh`.
3. **No link leaves a skill.** Cross-skill edges are names, not relative links. Enforced by `check-skills.sh`.
4. **Every name resolves.** Enforced by `skill-graph.sh --check`.
5. **Each intent has one owner.** Neighbors name each other as near misses in descriptions and evals.
6. **Precedence has no cycles.** Conventions > layer skill > `go-best-practices`.
7. **Each hop stays cheap.** Description ≤ 1024 chars (target 300); `SKILL.md` ≤ 500 lines (target 200) and ≤ 24,000 body bytes; references over 100 lines start with a TOC. Enforced by `check-skills.sh`.
8. **Explicit workflows require a named request.** `go-project`, `go-plan` and `go-architecture` use `disable-model-invocation: true`, `agents/openai.yaml` (`allow_implicit_invocation: false`), and "Use only when …". Enforced by `check-skills.sh`.

## Changing the graph

- **Add a node:** write evals first, assign its rule prefix in `scripts/skill-prefixes.tsv` and `doc/rule-map.md`, write the skill, then regenerate `doc/graph-eng/skills.md` with `scripts/skill-graph.sh`.
- **Rename or remove a node:** `scripts/skill-graph.sh --check` flags every dangling reference; list retired names in `install.sh`'s `LEGACY`.
