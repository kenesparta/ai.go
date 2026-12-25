# ai.go

Thirty-three Go skills share one set of conventions. Twenty-one cover planning, architecture, implementation and delivery. Twelve run a Go vulnerability program. All follow the open [Agent Skills](https://agentskills.io/specification) format for Claude Code, Codex, Gemini CLI and Antigravity CLI.

The collection covers all 30 skills in `ai.rs`. Each `rs-*` skill has a `go-*` counterpart. The five `engineering-*` workflows use the same suffixes under `go-*`, and `gh-working-tree` maps to `go-github-workflow`. Distinct names let both catalogs coexist. Three additional Go skills cover strategic DDD, hexagonal architecture and design patterns.

### Choose a design skill

| Go task | Start here | Rules |
|---|---|---|
| Decide which context owns an invariant, translate a partner term or model a race for the last unit | [`go-ddd`](skills/go-ddd/SKILL.md) | DDD-01…05 |
| Trace imports and runtime calls, extract a use case or test a repository and fake against the same contract | [`go-hexagonal`](skills/go-hexagonal/SKILL.md) | HEX-01…05 |
| Compare a Go function, struct, interface or wrapper against a named creational, structural or behavioral pattern | [`go-design-patterns`](skills/go-design-patterns/SKILL.md) | PAT-01…06 |
| Define REST, RPC, query or async contracts, HATEOAS, conditional writes, retry behavior and compatibility | [`go-api-design`](skills/go-api-design/SKILL.md) | API-01…16 |

For example, ask `$go-ddd` whether orders and inventory should share `Quantity`. Then use `$go-hexagonal` to trace the translation and `$go-design-patterns` to evaluate a query decorator. The [rule map](doc/rule-map.md) records the sources and the [Go example checks](scripts/test-go-examples.sh) exercise the shared model.

### Go engineering and delivery

| Skill | Loads when | Rules |
|---|---|---|
| [`go-prd-writer`](skills/go-prd-writer/SKILL.md) | Write a Go product brief with stable stories, acceptance criteria and dependency waves. | REQ-01…05 |
| [`go-system-design`](skills/go-system-design/SKILL.md) | Translate the PRD into service boundaries, trust decisions, failure modes and budgets. | SYS-01…05 |
| [`go-infrastructure-design`](skills/go-infrastructure-design/SKILL.md) | Size a Go workload, compare providers or plan recovery and infrastructure changes. | INF-01…05 |
| [`go-spec-writer`](skills/go-spec-writer/SKILL.md) | Agree on a feature's Go contracts, test evidence, scope and phased plan. | SPC-01…05 |
| [`go-implement-feature`](skills/go-implement-feature/SKILL.md) | Implement an agreed feature and trace each included criterion to evidence. | IMP-01…05 |
| [`go-github-workflow`](skills/go-github-workflow/SKILL.md) | Audit or prepare Go CI, repository protection, release policy and provenance. | GIT-01…08 |

For PRD work, keep the product brief, design and feature plans under `docs/plans/`. The optional [wave checker](skills/go-prd-writer/scripts/waves.go) reads the two feature tables. The [ruleset helper](skills/go-github-workflow/scripts/rulesets.go) renders proposed policies or compares selected fields against saved snapshots. Both run offline.

### Go implementation and explicit workflows

| Skill | Loads when | Rules |
|---|---|---|
| `go-best-practices` | any Go code: HTTP backends, workers, CLIs, internal libraries | BP-01…33 |
| `go-domain` | the domain layer of a bounded context (`internal/<bc>/domain`) | DOM-01…25 |
| `go-application` | use cases, business limits, ports, commands and read models (`internal/<bc>/application`) | APP-01…21 |
| `go-adapters` | app packages (`internal/{api,worker,cli}`, `cmd/*`): `net/http`, `pgx/v5` + `sqlc`, outbox, workers, Cobra CLI, runtime | ADP-01…31 |
| `go-security` | authn/authz, credentials, tokens, secrets, `os.Root` files, CORS/CSRF, audit, webhooks, threat modeling and [OWASP reviews](skills/go-security/references/checklist.md) | SEC-01…30 |
| `go-project` | **explicit only**: scaffold a new Go module (BC packages, api/worker/cli/desktop apps, CI, Docker, `AGENTS.md`, `tools/checkrules`) | PRJ-01…15 |
| `go-plan` | **explicit only**: plan a Go change without a PRD (blind research, agreed contracts, green phases) | PLN-01…05 |
| `go-architecture` | **explicit only**: the module blueprint (`docs/architecture.md`): apps, bounded contexts, package graph, cross-context ports, budgets, decisions | ARC-01…14 |
| `go-performance` | slow builds and CI, high allocations, growing memory or large binaries: budgets, `benchstat`, `pprof`, `trace`, `GOMEMLIMIT`, streaming, buffers, caches, PGO | PRF-01…16 |
| `go-desktop` | a Wails desktop app (`cmd/desktop`, `internal/desktop`): bound services, state, IPC validation, CSP, SQLite, keychain, signed builds | DSK-01…17 |
| `go-ui` | the frontend of a Go app (Wails webview or browser client): generated TypeScript wire types (`tygo`/Wails), API client, states, accessibility, design | UI-01…15 |

### Go vulnerability program

One agent with many skills, and no sub-agents: the agent runs the whole program by moving each finding through these skills in order, and the state lives in `docs/security/` (a policy, a ledger, one file per remediation unit and per decision) instead of in the conversation. The skills are tool-neutral: `govulncheck`, `osv-scanner`, `go list`, `go mod why` and `go version -m` first, and any other scanner's export is input. They share the `VUL-` prefix, and the [rule map](doc/rule-map.md#13-go-vuln--vul) names each rule's home. [Conventions §12](doc/conventions.md#12-vulnerability-management) fixes the files and statuses.

| Skill | Loads when | Rules |
|---|---|---|
| `go-vuln-program` | triage across scanners, catching up, status reports, the audit evidence pack | VUL-01…04 |
| `go-vuln-ledger` | importing scanner output into `docs/security/ledger.tsv`, merging `GO-`, `GHSA-` and `CVE-` aliases, checking ignores (`check-ledger.sh`) | VUL-05…09 |
| `go-vuln-prioritization` | priorities from verdict, exposure and known exploitation; SLA deadlines from the policy; remediation units | VUL-10…12 |
| `go-vuln-exploitability` | is a module advisory in the shipped build, are the affected symbols called (`govulncheck`), OpenVEX/VEX justifications, retracted and unmaintained modules | VUL-13…16 |
| `go-vuln-remediation` | one unit end to end: the fix ladder, proving the fix, the unit file, stopping at a local branch | VUL-17…21 |
| `go-vuln-upgrade` | targeted `go get`, parent module upgrades, toolchain upgrades, `replace` overrides, `/vN` major upgrades | VUL-22…25 |
| `go-vuln-scope-reduction` | no fix available: drop the module, narrow imports or build tags, replace it, or mitigate with an exploit test | VUL-26…29 |
| `go-vuln-verify` | proving the fix in the deployed binary (`go version -m`, `govulncheck -mode binary`, SBOM) per environment, then closing the rows | VUL-30…32 |
| `go-vuln-code` | `gosec`, SAST, pentest, fuzzer and secret findings in your own code: SSRF, command/option injection, timing, unbounded decoding, regex, `unsafe`/`cgo`, leaked keys | VUL-33…41 |
| `go-vuln-runtime-evidence` | read-only log, trace and metric queries: is the path reached, with attacker input, exploited? | VUL-42…45 |
| `go-vuln-case` | decisions that are not fixes: risk acceptance, false-positive disputes, scope changes, SLA extensions | VUL-46…49 |
| `go-vuln-onboarding` | an existing Go repo joins the program: daily `govulncheck` scans, verifiable release binaries or SBOMs, `osv-scanner.toml` / ignore policy, `docs/security/` | VUL-50…53 |

Precedence: [conventions](doc/conventions.md), then the specific skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout); the skills are the source of truth for rules.

Where the conventions are silent, the skills follow [Effective Go](https://go.dev/doc/effective_go), [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments), [Go Test Comments](https://go.dev/wiki/TestComments), [Google's Go Style Guide](https://google.github.io/styleguide/go/) and [Go Security Best Practices](https://go.dev/security/); [doc/style-guides.md](doc/style-guides.md) maps every item, and conventions §11 records where the skills deliberately differ.

The [process graph](doc/graph-eng/intro.md) shows how the skills hand off to each other. The [generated graph](doc/graph-eng/skills.md) lists the actual references.

## Install

```bash
scripts/install.sh --dry-run --replace          # preview the install
scripts/install.sh --replace                    # install and back up conflicting folders/symlinks
scripts/install.sh                              # later installs (idempotent)
scripts/install.sh --uninstall go-domain        # remove one set of links, keep the shared manifest
scripts/install.sh --uninstall                  # remove repo links and a repo-only manifest
```

The installer links each skill into `~/.claude/skills` for [Claude Code](https://code.claude.com/docs/en/skills) and `~/.agents/skills` for [Codex](https://learn.chatgpt.com/docs/build-skills) and Gemini CLI. [Antigravity](https://antigravity.google/docs/customization-discovery/) reads one entry for the whole `skills/` folder in `~/.gemini/config/skills.json`. When that config directory exists the installer creates a missing manifest or prints the entry to add to an existing one. A named install limits the links only. Start a new conversation after changing skills, or run `/skills reload` in Antigravity CLI.

All three locations follow the **current checkout**. Keep the installed checkout on `main` and use another worktree for development if changes should go live only after merge.

Invoke the explicit-only skills by name: `/go-project`, `/go-plan` or `/go-architecture` in Claude Code and Antigravity CLI, `$go-project`, `$go-plan` or `$go-architecture` in Codex; in Gemini CLI, name the skill in the prompt.

## Develop

The authoring checks use Bash, Ruby with the standard YAML library, and optionally `skills-ref`. The generated Go modules do not require Ruby. The vulnerability ledger checker uses Python 3.11+ with the standard library's `tomllib`. The scanner intake regression also uses `jq`. The UI example tests need Node 24 or newer.

```bash
scripts/test-skills.sh                           # isolated metadata, installer, rule home and eval ID regressions
scripts/eval-skills.sh --check                   # check eval structure without executing prompts
scripts/check-skills.sh                          # frontmatter, sizes, links, anchors, rule IDs vs rule map, evals, skill graph
scripts/skill-graph.sh                           # regenerate doc/graph-eng/skills.md after changing what a skill names or cites
(
  set -e
  cd model
  test -z "$(gofmt -l .)"
  go vet ./...
  golangci-lint run
  go run ./tools/checkrules
  go test -race ./...
)
go test -race skills/go-prd-writer/scripts/*.go
go test -race skills/go-github-workflow/scripts/*.go
scripts/test-go-examples.sh                      # compile and test Go skill examples against model/
node --test scripts/test-ui-examples.mjs         # check client examples against generated bindings
skills/go-project/scripts/test-scaffold.sh       # scaffold sample Go modules and run the Go gate on them
skills/go-vuln-ledger/scripts/test-check-ledger.sh  # the ledger checker's pass and failure cases
```

CI also generates a sample module and runs the linter and vulnerability scanner pinned in its workflow. [`scripts/check-scaffold-ci.rb`](scripts/check-scaffold-ci.rb) checks that both generated jobs select Go from `go.mod` and use the same actions as the scaffold job here.

- [`AGENTS.md`](AGENTS.md): the rules for editing this repo (also read by agents).
- [`doc/conventions.md`](doc/conventions.md): every technical decision. Change it first, then the skills.
- [`doc/authoring.md`](doc/authoring.md): how a skill is written, and the shared example model.
- [`doc/rule-map.md`](doc/rule-map.md): every rule's one home and source.
- [`doc/style-guides.md`](doc/style-guides.md): Effective Go, Go Code Review Comments, Google's Go Style Guide and Go security docs, item by item, mapped to the rules.
- [`doc/trust-audit.md`](doc/trust-audit.md): which rules a tool checks, which stay with review, and why checks come before prose.
- [`doc/graph-eng/`](doc/graph-eng/intro.md): the skill graph (nodes, edges, invariants) and its generated view.
- [`model/`](model/) is the tested example Go module for the `go-*` skills. It contains `sharedkernel`, `orders`, `accounts`, `inventory`, a `net/http` API with in-memory test adapters, the command layer of a Wails `desktop` app with its generated TypeScript types, and `tools/checkrules`.
- `evals/<skill>.md`: trigger, near-miss and behavior scenarios. Validate with `scripts/eval-skills.sh --check` and run them via `scripts/eval-skills.sh --run <agent-cmd>` before bumping a skill's version.

## Layout

```
skills/<name>/   SKILL.md · references/ · assets/ · scripts/ · agents/openai.yaml (explicit-only skills)
evals/           one file per skill
model/           shared example Go module
scripts/         skill-prefixes.tsv · check-skills.sh · check-frontmatter.rb · check-scaffold-ci.rb · eval-skills.sh · test-skills.sh · skill-graph.sh · install.sh · test-go-examples.sh · test-ui-examples.mjs
doc/             conventions, authoring standard, rule map, style guides, trust audit, graph-eng/
```
