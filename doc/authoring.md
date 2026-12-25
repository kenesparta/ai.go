# Skill Authoring Standard

How every skill in this repository is written, so all of them stay minimal, consistent and loadable by **Claude Code, Codex, Gemini CLI and Antigravity CLI**. Technical content follows [conventions.md](conventions.md); rule ownership follows [rule-map.md](rule-map.md); how skills connect follows [graph-eng/intro.md](graph-eng/intro.md).

**Family.** All thirty-three skills in this repo are Go skills (`go-*`) and follow this whole standard. The twelve `go-vuln-*` skills share one rule prefix, `VUL-`, and the rule map's Home column names the skill that defines each rule.

Contents:

1. [Format and cross-agent compatibility](#1-format-and-cross-agent-compatibility)
2. [Descriptions](#2-descriptions)
3. [SKILL.md structure](#3-skillmd-structure)
4. [References](#4-references)
5. [Rules](#5-rules)
6. [Shared example model](#6-shared-example-model)
7. [Writing style](#7-writing-style)
8. [Validation and evals](#8-validation-and-evals)

---

## 1. Format and cross-agent compatibility

Every agent below reads the open [Agent Skills](https://agentskills.io/specification) format: a directory named after the skill that contains `SKILL.md` and optional `references/`, `scripts/` and `assets/` directories.

Use these shared frontmatter fields. The name matches the folder and the quoted version changes with every content edit.

```yaml
---
name: go-domain
description: Models Go domain invariants. Use when implementing or reviewing aggregates, entities, value objects, typed IDs, domain events, state transitions or FromPersistence in internal/<bc>/domain. Use go-application for use cases and ports.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---
```

Reserve `go-project`, `go-plan` and `go-architecture` for explicit requests. Preserve both machine-readable switches and the instruction in the description.

| Agent | How |
|---|---|
| [Claude Code](https://code.claude.com/docs/en/skills#control-who-invokes-a-skill) and [Antigravity](https://antigravity.google/docs/build-plugins/) | Add `disable-model-invocation: true` at the top level of the frontmatter. This is a host extension. |
| [Codex](https://learn.chatgpt.com/docs/build-skills) | `agents/openai.yaml` with `policy: { allow_implicit_invocation: false }` |
| Gemini CLI | State “Use only when explicitly asked for” and the skill name. This is a language cue, with no enforcement by the checker at runtime. |

`agents/openai.yaml` exists **only** where it changes behavior. Never copy the description into `default_prompt`: copies drift.

**Install locations** (`scripts/install.sh` links each skill into `~/.claude/skills` and `~/.agents/skills`, and lists this repo's `skills/` folder in Antigravity CLI's `~/.gemini/config/skills.json`):

| Agent | User-level path | Project-level path | Instructions file |
|---|---|---|---|
| Claude Code | `~/.claude/skills/<name>` | `.claude/skills/<name>` | `CLAUDE.md` (imports `@AGENTS.md`) |
| Codex, GitHub Copilot, OpenCode | `~/.agents/skills/<name>` | `.agents/skills/<name>` | `AGENTS.md` |
| Gemini CLI | `~/.agents/skills/<name>`, read before `~/.gemini/skills/<name>` | `.agents/skills/<name>`, read before `.gemini/skills/<name>` | `GEMINI.md` |
| Antigravity CLI (`agy`) | `~/.gemini/config/skills/<name>`, or a folder listed in `~/.gemini/config/skills.json` | `.agents/skills/<name>`, or a folder listed in `.agents/skills.json` | `AGENTS.md` or `GEMINI.md` |

## 2. Descriptions

A loader may shorten or omit descriptions as the catalog grows. Put the Go task and distinguishing terms first. Aim for 300 characters here. The [Agent Skills specification](https://agentskills.io/specification) allows up to 1,024.

- Use third person, a short capability statement and “Use when …” or “Use only when …”. Include concrete terms from requests, such as `net/http`, `pgx`, `sqlc`, `govulncheck` or `internal/<bc>/domain`.
- Distinguish likely neighbors. For example, `go-application` defines a repository interface and `go-adapters` implements it against Postgres. Test both directions in the evals.
- Keep version numbers, links, angle brackets and implementation checklists out of descriptions.
- Use a single unquoted YAML line. A colon followed by a space can break parsing. A space followed by `#` starts a comment and loses the remaining text.

## 3. SKILL.md structure

```markdown
---
(frontmatter)
---

# <Title>

<2–3 sentences: what this governs, where it applies (package), precedence.>

## Rules

### <Group>
- **DOM-01** <Imperative rule.> <Why, ≤ 1 line.> [→ details](references/<topic>.md#dom-01)

## Workflow            (procedures only, e.g. go-project: numbered steps)

## Review checklist    (optional, ≤ 15 lines, rule IDs only)

## References
- [<topic>.md](references/<topic>.md): read when <situation>.
```

**Size limits**

| File | Target | Hard limit |
|---|---|---|
| `SKILL.md` | ≤ 200 lines | 500 lines and 24,000 body bytes |
| A reference file | ≤ 300 lines | — |

A reference file over 100 lines starts with a table of contents in its first 40 lines. Move conditional detail into focused references and direct the agent to a script’s `--help` for its interface.

**Links**
- Links go **one level deep**: `SKILL.md` → `references/x.md`, never `references/x.md` → `references/y.md`.
- Never link into another skill's files. Name the skill in prose ("see the `go-security` skill"); relative paths break when skills are installed separately.

**Precedence**: say it once in each skill's intro. A specific skill wins over `go-best-practices`, and [conventions.md](conventions.md) wins over everything. In the same place, say that in an existing project the code is the source of truth for patterns (naming, layout) and the skill is the source of truth for rules.

## 4. References

- One file per topic, not one per rule. Examples: `value-objects.md`, `entities.md`, `http-stdlib.md`, `postgres-pgx.md`.
- Each rule section starts with a heading carrying its ID (`## DOM-02 Value objects validate in constructors`), so `SKILL.md` can link `#dom-02-…`.
- Each rule section has a **Bad** and a **Good** example. Each is ≤ 35 lines, compiles on Go 1.25+ and uses the shared model (§6).
- Stack-specific code goes in per-stack files (`http-stdlib.md`, `http-chi.md`). The `SKILL.md` rule stays stack-neutral.
- A reference may end with `## Pitfalls`: one line per mistake seen in real Go code, each naming the rule it breaks.
- `assets/` holds templates the agent copies, and `scripts/` holds deterministic steps (scaffolding, checks). Scripts run under plain `bash` on macOS and Linux.

## 5. Rules

- **Every rule serves a goal** in [conventions §0](conventions.md#0-goals) and pulls its weight. A rule that a baseline linter (conventions §9) checks names the linter, and a rule that needs no Bad/Good example has no reference section.
- **One concept per rule**, phrased as an imperative a reviewer can check ("Scope every update by id, owner and expected revision").
- **Stable IDs**: `BP-`, `DOM-`, `APP-`, `ADP-`, `SEC-`, `PRJ-`, `PLN-`, `PRF-` (`go-performance`), `DSK-` (`go-desktop`), `UI-` (`go-ui`), `ARC-`, `API-`, `DDD-`, `HEX-`, `PAT-`, `REQ-`, `SYS-`, `INF-`, `SPC-`, `IMP-`, `GIT-`, `VUL-` (the `go-vuln-*` family, one prefix for twelve skills) plus a two-digit number. Register each prefix in [skill-prefixes.tsv](../scripts/skill-prefixes.tsv) for validation and graph generation. Never renumber. A retired ID stays listed in [rule-map.md](rule-map.md) §8 and is never reused.
- **One home per rule.** A rule lives in the skill where the code it governs is written. `go-security` owns security-specific components and a review checklist that cites other skills' IDs instead of restating them.
- **Defaults, not menus.** Give one way. When an alternative is legitimate, write "only when `<condition>`".
- **Sources stay in the rule map.** Where a rule comes from goes in `rule-map.md`'s Source column, never in the skill.

## 6. Shared example model

Every example in every skill uses the same names, so an agent never has to translate between skills. The model compiles in [`model/`](../model/), with tests and `-race`: a Good example is an excerpt of it or compiles against it. A type an example needs and the model lacks is added to both.

**`internal/sharedkernel`** (types used by two or more BCs)
- `ValidationError { Field, Reason string }`, `BoundedText(field, raw string, maxRunes int) (string, error)`
- `InfraError` (wraps cause via `Unwrap()`)
- `UserID`, `Role` (`RoleCustomer`, `RoleStaff`, `RoleAdmin`), `Actor { ID UserID; Role Role }`
- `Staff`, capability built only by `NewStaff(actor Actor) (Staff, error)` (error `ErrNotStaff`) when role is `RoleStaff` or `RoleAdmin`, with `IsZero()`
- `PageRequest` (`NewPageRequest`, default limit 50, max 100), `Page[T any] { Items []T; Total int64 }`
- `CheckedAddInt64`, `CheckedSubInt64`, `CheckedMulInt64`

**`internal/orders`** bounded context
- `domain.Order` (aggregate root): `PlaceOrder(..)`, `OrderFromPersistence(..)`, `Confirm(now)`, `Ship(now)`, `Cancel(now)`, `ChangeQuantity(sku, qty)`, `RemoveLine(sku)`, `TakeEvents()`, unexported `advanceTo`
- `domain.OrderID`, `domain.OrderLine` (keyed by `SKU`), `domain.OrderStatus` (`StatusPlaced`, `StatusConfirmed`, `StatusShipped`, `StatusCancelled`), `shippedAt *time.Time`
- `domain.Money` (integer cents + `Currency`: `CurrencyEUR`, `CurrencyUSD`), `domain.Quantity` (`1..=1000`), `domain.SKU`
- `domain.DeliveryAddress` (orders' own shape, not imported from accounts), `domain.LineDiscount`, `domain.DiscountedTotal`, `domain.NetCents`
- `domain.OrderError` + `OrderErrorKind` + sentinels (`ErrOrderEmpty`, `ErrOrderTooManyLines`, `ErrOrderDuplicateLine`, `ErrOrderLineNotFound`, `ErrOrderUnknownSKU`, `ErrOrderNotEditable`, `ErrOrderInvalidTransition`, `ErrOrderNotFound`, `ErrOrderConflict`, `ErrOrderCorrupt`, `ErrOrderInfrastructure`), `domain.OrderEvent` (`OrderPlaced`, `OrderConfirmed`, `OrderShipped`, `OrderCancelled`)
- `domain.InvoiceID` (stored invoice PDFs: `os.Root` file-storage examples)
- `application`: `LoadedOrder { Order *domain.Order; Revision int64 }`, `OrderRepository` (`FindByID`, `FindByIDUnscoped`, `Insert`, `Update`), `OrderQueries` (`FindView`, `ListForCustomer`), `Catalog` (`UnitPrices`)
- Read models: `OrderView`, `OrderLineView`, `OrderSummary`, `OrderFilter`
- Use cases: `PlaceOrder` (customer), `CancelOrder` (customer, owner-scoped), `ConfirmOrder` (staff, takes `sharedkernel.Staff`), `ShipOrder` (message-driven, idempotent, returns `ShipOutcome`)
- Commands: `PlaceOrderCommand` (`RequestedLine { SKU, Quantity }`), `CancelOrderCommand`, `ConfirmOrderCommand`, `ShipOrderCommand`
- Fakes (`internal/orders/application/fakes`): `InMemoryOrderRepository`, `InMemoryOrderQueries`, `InMemoryCatalog`

**`internal/accounts`** bounded context
- `domain.User`: `RegisterUser(..)`, `UserFromPersistence(..)`, `ChangePassword`, `Disable`, `GrantRole(role, by Actor)`; `UserStatus` (`UserActive`, `UserDisabled`)
- `domain.Email`, `domain.PlainPassword` (redacting `String`/`GoString`/`LogValue`), `domain.PasswordHash` (redacting `String`/`GoString`/`LogValue`); `CheckNewPassword` (NIST length-based policy, creation path only)
- `domain.UserError` + `UserErrorKind` + sentinels (`ErrUserEmailTaken`, `ErrUserInvalidCredentials`, `ErrUserInvalidTransition`, `ErrUserRoleNotHeld`, `ErrUserRoleUnchanged`, `ErrUserNotFound`, `ErrUserConflict`, `ErrUserCorrupt`, `ErrUserInfrastructure`)
- `application`: `UserRepository` (`FindByEmail`, `FindByID`, `Insert`, `UpdateRole`, `UpdatePassword`), `PasswordHasher` (`Hash`, `Verify(plain, hash)` verifying a dummy hash when `hash` is zero)
- Use cases: `RegisterUser`, `LogIn` (disabled account fails like wrong password), `ChangePassword`, `GrantRole`
- Fakes (`internal/accounts/application/fakes`): `InMemoryUserRepository`, `FakePasswordHasher`

**`internal/api`** app package (`model/internal/api`: adapter, HTTP, security and performance examples)
- HTTP (`httpapi`): `APIError`, `Problem`, `FieldError`, `WriteProblem`, `DecodeJSON`, `PlaceOrderRequest`, `OrderResponse`, `OrderSummaryResponse`, `ListOrdersParams`, `PageResponse[T]`, `BodyLimit`, `Dependencies`, `CreatedResponse`, `NewRouter`, test-only `headerAuth`
- Runtime: `Config`, `Build(cfg, deps)`, `Run(ctx, ln, app)`
- Auth (`auth`): `Authenticate`, `Require(Permission, ..)`, `Permission`, `TokenKeys`, `IssuedToken` (redacting), `Argon2Hasher`, `LoginLimiter`, `RevokedTokens`, `StartSession`, `ConfiguredOrigin`, `FinishCallback`
- Persistence (`pgstore` design examples in `go-adapters`, outside the executable model): `OrderRow`, `PgOrderRepository`, `PgOrderQueries`, `PgCatalog`, `PgUserRepository`, `PgRevokedTokens`, `OutboxMessage`, `AppendOutbox`, `ClaimBatch`, `RecordFailure`, `RelayBatch`
- Vulnerability classes (`go-vuln-code`): `outbound.NewSafeClient`, `outbound.ValidateTarget`, `outbound.IsPublicAddr` (carrier tracking webhook over HTTPS, allowlisted host, `net.Dialer.Control` public-unicast check); `manifest.CarrierKeyMatches` (`crypto/subtle.ConstantTimeCompare`)
- Performance (`go-performance`): `export.ExportCSV`, `export.WriteCSVRow`, `export.CSVHeader`; `manifest.ReadManifest`, `manifest.OrdersToShip`, `manifest.MaxIDs`; `cache.CachedOrderQueries`, `cache.MaxViews`, `cache.ViewTTL`; benchmarks and `testing.AllocsPerRun` tests; struct size tests on `OrderSummary` and `Money`

**`tools/checkrules`** (`model/tools/checkrules`: deterministic workspace checks, also scaffolded by `go-project`)
- `checkAppliedMigrations` passes `--end-of-options` before `--base` ref given to `git diff` (VUL-35), with a test showing `--output=<file>` is rejected as a bad revision

**`internal/desktop`** + **`cmd/desktop`** (`model/internal/desktop`, `model/cmd/desktop`: Wails command and frontend examples; no Wails import in `internal/desktop`)
- Commands (plain Go methods taking `ctx`): `PlaceOrder`, `GetOrder`, `ListOrders`, `CancelOrder`, `ConfirmOrder`, `ExportOrders` (atomic file replacement via `SaveExport`, progress callback/channel `ExportProgress`, `ExportResponse`)
- `State`, `CommandError` (`kind`, `code`, `fields`), `HelpTopic`, DTOs with `json` tags; amounts use exact decimal strings of minor units. TypeScript types live in `cmd/desktop/ui/src/bindings/` and are drift-checked against the DTOs

**`internal/inventory`** bounded context (ledger examples only)
- `StockItem`, `StockItemID`, `StockMovement` (`MovementIn`, `MovementOut`), `StockSnapshot`, inventory's own `Quantity` (zero allowed; never imports `orders`), `StockError`, and pure fold `Balance(snapshot, movements)`

**Ownership**: `Order.CustomerID() sharedkernel.UserID`. This one relation carries every owner-scoping example.

**Non-English examples** (BP-30 only) use the traceability vocabulary: `Galpon`, `GalponID`, `GalponError`, `HabilitarGalpon`.

## 7. Writing style

- English throughout. Code identifiers follow [conventions.md §3](conventions.md#3-naming).
- No time-sensitive text: no "new in…", no "latest", no dates. Versions appear only in `go-project/assets/`. The one exception is advisory data in `go-vuln-*` examples (affected and fixed versions, ledger row dates), which never recommend a version.
- One term per concept, from the naming table in conventions §3. Write "value object" (VO after first use).
- No Obsidian wikilinks (`[[…]]`), no glossary sections, no "connections with other skills" tables.
- Don't explain what models already know (what `error` is, how `defer` works). Spend lines on decisions and pitfalls.
- Code must compile. Mark an intentionally broken Bad example `// does not compile: …` only when the failure is the point.
- Comments in examples follow BP-31. Trailing `//` notes pointing at a bug or rule (`// panics on multi-byte input`) comment on the example and are not a pattern for real code.

## 8. Validation and evals

Before merging a skill change, run the following checks:

1. `scripts/test-skills.sh` exercises invalid metadata, invocation policy, unique rule-map rows and owners, stable behavior IDs, transcript isolation and installation under a temporary home.
2. `scripts/check-skills.sh` uses Ruby's standard YAML parser on each original file and checks invocation controls, description length, line/byte limits, TOCs, links, paths, rule IDs against `doc/rule-map.md`, evals and `scripts/skill-graph.sh --check`.
3. `scripts/test-go-examples.sh` compiles and tests Go skill snippets against `model/`, and `node --test scripts/test-ui-examples.mjs` checks TypeScript client examples against generated bindings.
4. `skills/go-project/scripts/test-scaffold.sh` scaffolds sample Go modules and runs `gofmt`, `go vet`, `go run ./tools/checkrules` and `go test -race ./...` on them.
5. `skills/go-vuln-ledger/scripts/test-check-ledger.sh` verifies pass and failure cases of the ledger and ignore validator.
6. Run `go vet` and `go test -race` on each standalone set of Go files, `skills/go-prd-writer/scripts/*.go` and `skills/go-github-workflow/scripts/*.go`.

**Evals**: one file per skill, `evals/<skill>.md`, outside the skill so it's never loaded into context:
- **≥ 3 trigger prompts** that should load the skill.
- **≥ 2 near-miss prompts** that should not load it (or should load a neighbor instead).
- **≥ 3 behavior scenarios**: a prompt or starting code, the rule IDs the output must satisfy, and what failure looks like.
