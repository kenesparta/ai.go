# Trust audit

Which rules in `ai.go` a deterministic tool checks (`gofmt`, Go compiler, `go vet`, `golangci-lint` v2, `go test -race`, `govulncheck`, `tools/checkrules`, `check-ledger.sh`, CI) and which stay with review. Read this before adding a rule to see whether a check can carry it instead of prose.

Contents:

1. [Principle: the inverse pyramid](#1-principle-the-inverse-pyramid)
2. [How rules are checked today](#2-how-rules-are-checked-today)
3. [Deterministic checks in generated Go modules](#3-deterministic-checks-in-generated-go-modules)
4. [The vulnerability family](#4-the-vulnerability-family)
5. [Keeping it current](#5-keeping-it-current)

---

## 1. Principle: the inverse pyramid

Most of an agent's guidance belongs in deterministic layers: Go types and `internal/` package visibility first, then `gofmt`, `go vet`, `golangci-lint` v2 (`gosec`, `depguard`, `forbidigo`, `exhaustive`, `errorlint`, `bodyclose`, `noctx`, `nolintlint`), `tools/checkrules` AST/layout/SQL/secret checks, `go test -race` and native fuzzing, then `govulncheck`. Prose in `SKILL.md` and `AGENTS.md` is the thin top, kept for judgment.

Every lint ban (`forbidigo`, `depguard`) and every `tools/checkrules` finding prints **the rule ID and the fix**, because agents read diagnostics directly.

## 2. How rules are checked today

A rule counts as **checked** when breaking it fails a tool in the generated module's gate or CI. *Partial* `(p)` means a tool catches the common form of the mistake.

| Skill | Rules | Checked | Checked (IDs) |
|---|---:|---:|---|
| `go-best-practices` | 33 | 19 | BP-02 (p), 03, 07 (p), 12 (p), 14, 16, 17 (p), 18 (p), 20, 25 (p), 26, 27 (p), 28 (p), 31 (p), 32, plus compiler/vet checks on 01 (p), 05 (p), 19 (p), 23 (p) |
| `go-domain` | 25 | 7 | DOM-01, 07 (p), 08 (p), 12, 19 (p), 21 (p), 24 |
| `go-application` | 21 | 3 | APP-02 (p), 17, 19 (p) |
| `go-adapters` | 31 | 10 | ADP-02, 04 (p), 14, 15 (p), 16, 18, 21 (p), 24 (p), 26 (p), 27 (p), 30 (p) |
| `go-security` | 30 | 6 | SEC-08 (p), 12 (p), 13 (p), 19, 23 (p), plus `gosec` surface checks |
| `go-project` | 15 | 13 | PRJ-01 to 11, 13, 14: `scaffold.sh` writes them, `tools/checkrules` checks PRJ-06, 07, 10, 14, and `test-scaffold.sh` gates generated layouts |
| `go-plan` | 5 | 0 | judgment |
| `go-performance` | 16 | 3 | PRF-04 (p), 07 (p), 09 (p) |
| `go-desktop` | 17 | 4 | DSK-01, 04 (p), 15 (p), 17 (p) |
| `go-ui` | 15 | 6 | UI-01 (CI drift check), and `go-ui` `checks.md` for UI-02, 08, 09 (p), 12 (p), 15 |
| `go-architecture` | 14 | 2 | ARC-04, ARC-07 once scaffolded |
| `go-api-design` | 16 | 1 | API-06 (p) via `exhaustive` on typed switches. Contract behavior still requires router and client tests. |
| `go-ddd` | 5 | 0 | Business ownership and semantic equivalence need review. |
| `go-hexagonal` | 5 | 1 | HEX-01 (p) via package checks. Behavioral parity still needs adapter tests. |
| `go-design-patterns` | 6 | 0 | Review variation, lifetime and observable behavior. |
| `go-prd-writer` | 5 | 0 | Optional `scripts/waves.go` checks dependency cycles and computes waves (REQ-04). |
| `go-system-design` | 5 | 0 | Review decisions, trust boundaries and traceability. |
| `go-infrastructure-design` | 5 | 0 | Review measured capacity and recovery evidence. |
| `go-spec-writer` | 5 | 0 | Review agreed scope, contracts and test coverage. |
| `go-implement-feature` | 5 | 0 | The Go gate tests code. Review the mapping from evidence to criteria. |
| `go-github-workflow` | 8 | 0 | Review. Optional offline Go helper checks selected ruleset fields (GIT-04, GIT-05) against snapshots outside the generated module's gate. |
| `go-vuln-*` (12 skills) | 53 | 8 | VUL-05 (p), 06, 07, 08, 47, 52 by `check-ledger.sh`; VUL-35 (p) in `tools/checkrules` + `gosec` G204; VUL-40 (p) by `depguard` + `go vet -unsafeptr` |

**Rules carried by the Go compiler and `internal/` visibility:**
- Package encapsulation via `internal/` (conventions §2).
- Unexported VO and entity fields (DOM-02, DOM-09) and named ID structs (DOM-07).
- `sharedkernel.Staff` capability type for staff-only commands (APP-19).
- Data-race freedom verified dynamically by `go test -race ./...` (BP-25).

**What stays prose:** bounded context boundaries (ARC-05, DOM-13), shallow abstraction judgment (BP-21), cache justification (PRF-08), audience field visibility (SEC-15), exploitability and prioritization judgment (VUL-10…16, VUL-42…49).

## 3. Deterministic checks in generated Go modules

- **`.golangci.yml` (`version: "2"`):**
  - `govet` (`copylocks`, `unsafeptr`, `shadow`), `errcheck`, `staticcheck`, `unused`, `ineffassign`
  - `errorlint` (BP-03), `exhaustive` (DOM-08, ADP-04, DSK-04), `bodyclose` (BP-14, PRF-07), `noctx` (BP-14, ADP-27), `rowserrcheck` & `sqlclosecheck` (ADP-15), `nolintlint` (BP-20), `revive` (dot-imports BP-32, receiver naming, bare returns)
  - `gosec` (G101 secrets, G115 integer conversion overflow, G201/G202 SQL formatting, G204 command execution, G304 file traversal, G404 weak rand)
  - `depguard`: enforces BC isolation (DOM-01, DOM-24, APP-17), app isolation (ARC-04), bans `unsafe` by default (VUL-40), mocking libraries (`go.uber.org/mock`, `stretchr/testify/mock`, BP-26), and deprecated `io/ioutil`/`github.com/pkg/errors`
  - `forbidigo`: bans `os.Exit` outside `cmd/*/main.go` (ADP-21, ADP-26, DSK-15), `os.Chdir`/`os.Getwd` (ADP-24, BP-27), `http.Get`/`http.Post`/`http.DefaultClient` (BP-14, ADP-27), `time.Sleep` in tests (BP-27)
- **`tools/checkrules` (`go run ./tools/checkrules`):**
  - Import graph checks (`go/parser`): production shared kernel isolation, local BC package allowlist, known infrastructure roots and subpackages (HEX-01), no `domain` → `application`, no BC → BC, no app → app, no `unsafe` in prod, no Wails import in `internal/desktop` (DSK-01)
  - Layout & Markdown allowlist (PRJ-10), no grab-bag packages (`utils`, `helpers`, `common`, `types`, `misc`, `pkg/`, BP-16), `internal/<bc>/domain` and `docs/domain/<bc>.md` per BC (PRJ-07, PRJ-14)
  - Comments & directives (`go/scanner`): bans `TODO`/`FIXME`/`HACK`/`XXX`/`WORKAROUND`/`NOCOMMIT`, commented-out Go code, bare `//nolint` (BP-20, BP-31)
  - AST (`go/ast`, skipping `*_test.go`): no `time.Now()`/`rand.*`/`New*ID()` inside `domain/` outside ID constructors (DOM-12), no `json:`/`db:` struct tags in `domain/` or `sharedkernel/` (DOM-01, DOM-19, ADP-02), no `context.Context` fields in structs (BP-14), redacting `String()`/`GoString()`/`LogValue()` on secret wrappers (SEC-13), state-machine transition test presence for ≥3-state `*Status` types (BP-28, DOM-21)
  - SQL & migrations: bans `to_tsquery(` (ADP-30), bans bare `TIMESTAMP` without timezone in `migrations/*.sql` (ADP-16), applied-migration immutability check via `git diff --end-of-options <base>` (ADP-18, VUL-35)
  - Secret scan: rejects committed private key headers and common token prefixes (SEC-12)

## 4. The vulnerability family

- `skills/go-vuln-ledger/scripts/check-ledger.sh` validates the 14-column TSV header, closed status set and required fields (VUL-06), duplicate keys/aliases and workspace-relative paths (VUL-05), non-future `first_seen` dates (VUL-08), overdue `review_by` dates (VUL-47), and every ignore in `osv-scanner.toml` and `docs/security/govulncheck-ignore.toml` against the ledger and supporting `units/` or `cases/` files (VUL-07, VUL-52).
- `tools/checkrules` demonstrates VUL-35 by passing `--end-of-options` before `--base` in `git diff`, locked by a regression test rejecting `--output=<file>`.

## 5. Keeping it current

When a rule gains or loses a deterministic check, update §2 and §3 here, conventions §9 and the rule's row in `doc/rule-map.md`.
