# Rule Map

Every rule the Go skills contain, with its **one home** and its **source**.

**Source codes**
- `EG:` [Effective Go](https://go.dev/doc/effective_go)
- `CRC:` [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- `TC:` [Go Test Comments](https://go.dev/wiki/TestComments)
- `GSG:` [Google's Go Style Guide](https://google.github.io/styleguide/go/)
- `GSEC:` [Go Security Docs](https://go.dev/security/) (`vuln`, `best-practices`, `policy`, `fuzz`)
- `GDIAG:` [Go Diagnostics & GC Guide](https://go.dev/doc/diagnostics) and [gc-guide](https://go.dev/doc/gc-guide)
- `GLAY:` [Organizing a Go module](https://go.dev/doc/modules/layout)
- `DDD:` Domain-Driven Design and hexagonal architecture invariants ported from `ai.rs`
- `TA:` [trust-audit.md](trust-audit.md) deterministic checks (`golangci-lint`, `tools/checkrules`, CI)
- `VP:` Go vulnerability program (`govulncheck`, `osv-scanner`, OpenVEX, `go version -m`)
- `ENG` — Go adaptation of the five engineering workflows in `ai.rs`, conventions §2.
- `SRE` — [Implementing SLOs](https://sre.google/workbook/implementing-slos/) and [Handling Overload](https://sre.google/sre-book/handling-overload/).
- `OWASP:` [Web Top 10](https://owasp.org/Top10/2025/), [API Top 10](https://owasp.org/API-Security/editions/2023/en/0x11-t10/), [threat modeling](https://owasp.org/www-community/Threat_Modeling), [storage](https://cheatsheetseries.owasp.org/cheatsheets/Cryptographic_Storage_Cheat_Sheet.html) and [logging](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html)
- `HOOK:` [Go HMAC](https://pkg.go.dev/crypto/hmac), [webhook validation](https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries) and [signed timestamps](https://docs.stripe.com/webhooks#preventing-replay-attacks)
- `GH:` [GitHub Actions security](https://docs.github.com/en/actions/reference/security/secure-use), [rulesets](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets), [immutable releases](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases) and [OWASP CI/CD](https://cheatsheetseries.owasp.org/cheatsheets/CI_CD_Security_Cheat_Sheet.html), adapted from `ai.rs`’s `gh-working-tree`
- `GODESIGN` — [Clean Architecture in Go](https://threedots.tech/post/introducing-clean-architecture/), [DDD and CQRS in Go](https://threedots.tech/post/ddd-cqrs-clean-architecture-combined/) and [Repository pattern in Go](https://threedots.tech/post/repository-pattern-in-go/). Use this repo's application-owned ports.
- `GOF` — [Refactoring.Guru's Go catalog](https://refactoring.guru/design-patterns/go), including [Factory Method](https://refactoring.guru/design-patterns/factory-method/go/example), [Strategy](https://refactoring.guru/design-patterns/strategy/go/example) and [Decorator](https://refactoring.guru/design-patterns/decorator/go/example). The examples here use the local Go model.
- `GOCMD` — [Go build, test and cache behavior](https://pkg.go.dev/cmd/go) and [module checksums](https://go.dev/ref/mod#go-sum-files).

**Go skill comparisons.** The [Go design-patterns skill](https://github.com/eduardo-sl/go-agent-skills/blob/main/skills/%28architecture%29/go-design-patterns/SKILL.md), [Go security skill](https://github.com/samber/cc-skills-golang/blob/main/skills/golang-security/SKILL.md) and [hexagonal-go examples](https://github.com/Remy349/skills#readme) informed the coverage review. Local rules keep consumer-owned application interfaces, the module layout in [conventions §2](conventions.md#2-module-layout) and the shared Go examples in [authoring §6](authoring.md#6-shared-example-model).

Rule IDs are stable. Never renumber them; mark retired ones in [§8](#8-retired-and-dropped).

Contents:

1. [go-best-practices (BP)](#1-go-best-practices-bp)
2. [go-domain (DOM)](#2-go-domain-dom)
3. [go-application (APP)](#3-go-application-app)
4. [go-adapters (ADP)](#4-go-adapters-adp)
5. [go-security (SEC)](#5-go-security-sec)
6. [go-project (PRJ)](#6-go-project-prj)
7. [go-plan (PLN)](#7-go-plan-pln)
8. [Retired and dropped](#8-retired-and-dropped)
9. [go-performance (PRF)](#9-go-performance-prf)
10. [go-desktop (DSK)](#10-go-desktop-dsk)
11. [go-ui (UI)](#11-go-ui-ui)
12. [go-architecture (ARC)](#12-go-architecture-arc)
13. [go-vuln-* (VUL)](#13-go-vuln--vul)
14. [go-api-design (API)](#14-go-api-design-api)
15. [go-ddd (DDD)](#15-go-ddd-ddd)
16. [go-hexagonal (HEX)](#16-go-hexagonal-hex)
17. [go-design-patterns (PAT)](#17-go-design-patterns-pat)
18. [go-prd-writer (REQ)](#18-go-prd-writer-req)
19. [go-system-design (SYS)](#19-go-system-design-sys)
20. [go-infrastructure-design (INF)](#20-go-infrastructure-design-inf)
21. [go-spec-writer (SPC)](#21-go-spec-writer-spc)
22. [go-implement-feature (IMP)](#22-go-implement-feature-imp)
23. [go-github-workflow (GIT)](#23-go-github-workflow-git)

---

## 1. go-best-practices (BP)

Applies to any Go code: BC packages, apps, CLIs, internal modules.

| ID | Rule | Source |
|---|---|---|
| **Errors** | | |
| BP-01 | Return typed errors or sentinels for callers that inspect failures (`errors.Is`, `errors.As`); keep opaque `fmt.Errorf` messages only at binary boundaries where errors are only reported. | EG · GSG · DDD |
| BP-02 | Never panic, ignore returned errors, or index unchecked slices/maps on input-dependent paths (`errcheck`, `forbidigo`). Panic only for unreachable programmer invariants in startup wiring, never on request or file input. | EG · CRC · TA |
| BP-03 | Preserve causes with `%w` or `Unwrap()`; never discard a cause or inspect `err.Error()` strings (`errorlint`). Error messages are lowercase without trailing punctuation and omit `%#v`/`%+v` dumps. | CRC · GSG · TA |
| BP-04 | Log an error once, where it is handled; never log and also return it. | GSG |
| **Types** | | |
| BP-05 | Use typed constants (enums) instead of bools and raw strings for closed sets and modes. Use defined types (not `type A = B` aliases) to separate distinct domain concepts. | GSG · DDD |
| BP-06 | Use explicit `(T, bool)` or pointers for absence; never overload sentinel values (`""`, `0`, `time.Time{}` epoch) where an empty value is ambiguous. | CRC · DDD |
| BP-07 | Never convert integers across signedness or smaller widths without bounds checks (`gosec` G115). Keep one integer width per concept end to end. | GSEC · TA |
| BP-08 | Measure user-facing text lengths in runes (`utf8.RuneCountInString`), validate UTF-8 (`utf8.ValidString`), and never byte-slice untrusted strings (`s[:n]`). | GSEC · DDD |
| BP-09 | Reject the whole collection if any element fails validation; never silently skip invalid inputs with `continue`. | DDD |
| BP-10 | Compile literal regexes (`regexp.MustCompile`) and read-only lookup tables once at package scope or startup, never inside loops or handlers. | EG · GDIAG |
| **Concurrency** | | |
| BP-11 | Keep library APIs synchronous and let callers choose concurrency; move CPU-heavy or blocking work cleanly with context cancellation checks rather than spawning unowned goroutines. | CRC · GSG |
| BP-12 | Never hold a `sync.Mutex` across network/disk I/O or callbacks, and never copy a value containing a `sync` primitive (`go vet` copylocks). For immutable shared state, share read-only values without locks. | CRC · EG · TA |
| BP-13 | Bound concurrency and document every goroutine's exit condition: no unbounded `go func()` per item; use `errgroup.SetLimit(n)` or a bounded semaphore, bounded channels, and preserve positional order or correlation keys. | CRC · GSG |
| BP-14 | Every network or I/O call takes `ctx context.Context` as its first parameter with an explicit deadline (`noctx`), closes response bodies (`bodyclose`), and never stores `context.Context` in a struct (`tools/checkrules`). | CRC · GSG · TA |
| BP-15 | Run independent I/O concurrently with `errgroup.WithContext`; keep dependent steps sequential. | GSG |
| **Idioms** | | |
| BP-16 | Short, lowercase, single-word package names (`orders`, `domain`, `httpapi`); never grab-bag packages (`utils`, `helpers`, `common`, `types`, `misc`, `pkg/`). Keep helpers unexported unless part of the package API (`tools/checkrules`). | EG · GSG · GLAY · TA |
| BP-17 | Choose value vs pointer receivers deliberately and keep them consistent across a type; prefer `var s []T` for empty slices; copy slices/maps crossing package boundaries when mutability would leak. | CRC · GSG |
| BP-18 | Indent the happy path left with early-return guard clauses; omit `else` after `return`, and avoid naked returns in non-trivial functions. | CRC · EG |
| BP-19 | Name getters without a `Get` prefix (`Status()`, `ID()`); follow Go method conventions (`String`, `IsZero`, `Parse*`, `New*`, `Take*`) and avoid package-name stutter. | EG · GSG |
| BP-20 | Every `//nolint:<linter> // <reason>` directive names the specific linter and gives the reason; never a bare `//nolint` (`nolintlint`, `tools/checkrules`). | TA |
| BP-21 | No shallow abstractions: define interfaces only at the consumer when a second implementation (such as a fake) exists; no builder for three fields or fewer; no `any`/reflection where concrete types or generics work. | GSG · CRC |
| BP-22 | Accept small interfaces, return concrete structs. Use generics for data structures and containers (`Page[T]`), not to duplicate simple interfaces. | GSG · EG |
| **Tests** | | |
| BP-23 | Use stdlib `testing` (`t.Errorf`/`t.Fatalf`) asserting exact error kinds (`errors.Is`/`errors.As`) with clear `got ... want ...` messages; never bare `err != nil`. | TC · GSG |
| BP-24 | Make each negative test invalid in exactly one field. Test both sides of every limit, using inputs in the real unit (multi-byte UTF-8 runes). | TC · DDD |
| BP-25 | A test states the intended rule, not today's output. Run `go test -race ./...` on every change and verify tests catch real one-line mutations. | TC · GSEC · TA |
| BP-26 | Use hand-written concurrency-safe fakes that record their inputs. No mocking frameworks (`gomock`, `testify/mock`) and no unimplemented panicking stubs (`depguard`). | TC · GSG · TA |
| BP-27 | No wall-clock, cwd or env hacks in tests: inject `now`, config and root paths (`t.TempDir()`, `t.Setenv` only in non-parallel config tests). Use `testing/synctest` instead of `time.Sleep` (`forbidigo`). | TC · GSEC · TA |
| BP-28 | Write a native Go fuzz target (`func Fuzz*`) for every parser of untrusted input, and test every ≥3-state lifecycle against an independent reference state model (`tools/checkrules`). | GSEC · TA |
| BP-29 | Each aggregate has one valid test fixture helper (`placedOrder(t)`). A test overrides only the field it is about. Test data is deterministic: no unseeded randomness. | TC · DDD |
| **Naming** | | |
| BP-30 | In a project whose ubiquitous language isn't English, domain words use that language, and Go idioms and pattern names stay English (the split table in conventions §3). | DDD |
| **Comments** | | |
| BP-31 | Comment only what the code can't say: exported doc comments begin with the symbol name and state the contract; inline `//` comments give the reason. No `TODO`/`FIXME`/workaround markers or commented-out code (`tools/checkrules`). | CRC · EG · TA |
| **More idioms** | | |
| BP-32 | Import every package explicitly: never dot-import (`import . "pkg"`) and alias imports only to resolve a real package-name collision (`revive`). | CRC · TA |
| BP-33 | Prefer clear `for` / `for range` loops over clever nested closures or callback-heavy iterators; keep loop bodies flat and readable. | EG · GSG |

Reference only, no rules: `internal-modules.md` covers private Go modules shared across repositories (zero-value behavior, doc comments, backwards compatibility, `internal/` hiding, error contracts, `go.mod` hygiene).

## 2. go-domain (DOM)

Applies to `internal/<bc>/domain` and `internal/sharedkernel`.

| ID | Rule | Source |
|---|---|---|
| DOM-01 | The domain depends only on pure stdlib packages and allowed pure domain deps (conventions §2): no `encoding/json` tags, `net/http`, `database/sql`, `pgx`, `log/slog` logging (SEC-13 permits redaction), `os` or `unsafe`. It never imports `application` (`depguard`, `tools/checkrules`). | DDD · TA |
| DOM-02 | A VO is a struct with unexported field(s), `IsZero() bool`, and validating constructors (`Parse<VO>` / `New<VO>`) returning `ValidationError`. Reject zero VOs wherever a value is required. | DDD · GSG |
| DOM-03 | The VO constructor normalizes (trim, case, canonical form), so equal values compare equal with `==`. | DDD |
| DOM-04 | VO constructors enforce structural invariants only. Policy rules that may tighten go in the creation path, and tightening a structural rule needs a data migration. | DDD |
| DOM-05 | Character allow-lists validate UTF-8, use Unicode classes (`unicode.IsLetter`, `\p{L}`), and reject control and bidi formatting runes. | GSEC · DDD |
| DOM-06 | Money, points, counters, quantities and capacities are integer value types with overflow-checked arithmetic returning an error. A float, if unavoidable, rejects `math.IsNaN` and `math.IsInf`. | DDD |
| DOM-07 | One named ID struct per aggregate wrapping an unexported `uuid.UUID` (v7), with `New<Agg>ID()`, `Parse<Agg>ID(string)`, `FromUUID` and `IsZero()`. Zero IDs are invalid and never auto-generate a fresh ID. | DDD · TA |
| DOM-08 | A closed set is a typed string constant with `Parse*` and `IsValid()`, switched exhaustively (`exhaustive`). Never compare raw state strings. Status types stay flat; state-specific data (`shippedAt *time.Time`) is validated in `FromPersistence`. | DDD · TA |
| DOM-09 | Entity fields are unexported, read through getters without `Get`, with no setters. State changes are pointer-receiver domain verbs returning `error` that reject an invalid source state. | EG · DDD |
| DOM-10 | Create through named domain verbs (`PlaceOrder`). Rehydrate through `<Agg>FromPersistence`, which checks cross-field structural invariants only. There is no third way in. | DDD |
| DOM-11 | Every cross-field invariant lives in the aggregate (a factory or a transition), never in adapters or callers. | DDD |
| DOM-12 | `now` (`time.Time`, normalized UTC) and new IDs are parameters; domain logic never calls `time.Now()`, `rand.*` or `New<Agg>ID()` (`tools/checkrules`). | DDD · TA |
| DOM-13 | Reference other aggregates by ID. One aggregate is one consistency boundary. | DDD |
| DOM-14 | Compute derived values on read; store them only when a measurement justifies it. | DDD · GDIAG |
| DOM-15 | One typed `*<Agg>Error` with `Kind` enum, `Code()`, `Unwrap()` and `Is(error)` per aggregate (conventions §4), and one shared `ValidationError` whose `Field` and `Reason` are static codes, never holding the rejected value. | DDD · GSG |
| DOM-16 | A rule spanning entities is a pure, synchronous, deterministic function (or stateless struct) in `domain/` returning `error`. It enforces cardinality and dedupe and rejects unknown keys. | DDD |
| DOM-17 | Snapshot data inside the aggregate at the moment it becomes immutable (invoiced, priced), and reject later edits to the source. One field never holds two shapes. | DDD |
| DOM-18 | Name types for what they hold (`PasswordHash` vs `PlainPassword`), and encode a shared concept once. | DDD · GSEC |
| DOM-19 | *Only when needed:* domain events are one sealed interface per aggregate (`OrderEvent`), recorded by transitions and drained with `TakeEvents()`. `FromPersistence` never records events, entities hold no callbacks, and events carry no `json` tags (`tools/checkrules`). | DDD · TA |
| DOM-20 | A lifecycle has one exported method per business step (`Confirm`, `Ship`, `Cancel`), each taking that step's data, and one unexported `advanceTo` owning the sequence. No exported `SetStatus` or generic `Advance(status)`. | DDD |
| DOM-21 | A rejected call leaves the aggregate unchanged: check everything before the first mutation. Table-test every `(state × transition)` pair, asserting error kind, unchanged aggregate and no new events (`tools/checkrules`). | DDD · TC · TA |
| DOM-22 | Children are exposed only via defensive copies (`slices.Clone`) or read-only lookups. Changes go through the root by child key, and the root restores collection invariants on every change. | GSG · DDD |
| DOM-23 | An invalid operation returns an error, never a silent no-op, coercion or fallback. A transition to the current state returns `Err<Agg>InvalidTransition`, except in message-driven steps (APP-20). | DDD |
| DOM-24 | A BC never imports another BC package (`depguard`, `tools/checkrules`). It models foreign concepts locally (`CustomerID sharedkernel.UserID`, its own `DeliveryAddress`). | DDD · TA |
| DOM-25 | *Only when needed:* an auditable balance is an append-only ledger of movements plus snapshots, folded by a pure function `Balance(snapshot, movements)`. Record the last included append position with the snapshot and append debits only on guarded writes (ADP-11). | DDD |

## 3. go-application (APP)

Applies to `internal/<bc>/application`.

| ID | Rule | Source |
|---|---|---|
| APP-01 | A use case is a concrete struct holding port interfaces, constructed with `New<UseCase>(...)`, exposing one `Execute(ctx context.Context, cmd <UseCase>Command) (..., error)` method. No generic `UseCase` interface wrapper. | GSG · DDD |
| APP-02 | Port interfaces live in `internal/<bc>/application/ports.go`, one per aggregate, holding only the operations that aggregate needs. Every method takes `ctx context.Context` first (`noctx`). | CRC · GSG · DDD |
| APP-03 | Ports speak domain types and aggregate errors; no SQL, column names or driver types leak through. They take VOs so every lookup uses the normalized form. | DDD |
| APP-04 | The repository is the write side (one aggregate in, one out). Lists and projections go through `<Agg>Queries`, which returns view structs. | DDD |
| APP-05 | Updates are conditional: `Update(ctx, order, expectedRevision, events)` returns `ErrOrderConflict` when the stored revision differs, guarding same-status edits too. | DDD |
| APP-06 | A command for owned data carries the caller (`Actor`), and the use case passes it to every port call. Staff flows are separate use cases (APP-19). | DDD · GSEC |
| APP-07 | No pass-through use cases. A read with no logic may call a query port directly; owner-scoped query methods take `owner` as a required parameter. | DDD |
| APP-08 | Business decisions (existence checks, transitions) happen in the use case or domain, never in adapters. | DDD |
| APP-09 | Do cheap validation and zero-value checks first and expensive work (Argon2id hashing, I/O) last. | DDD · GSEC |
| APP-10 | The use case obtains `now` (`time.Now().UTC()`) and new IDs (`NewOrderID()`) and passes them in. Inject a `now func() time.Time` only when a test must pin it. | DDD · TC |
| APP-11 | A create use case returns the new ID (or a view). IDs are generated in the application layer, never by adapters or database defaults. | DDD |
| APP-12 | Validate batch size, zero values and uniqueness before I/O, then persist the complete batch in one port call. | DDD |
| APP-13 | Enforce live references in the write transaction. A catalog quote snapshots prices for all distinct SKUs at lookup. | DDD |
| APP-14 | Cross-aggregate atomic writes go through one port method implemented in one `pgx.Tx`. Otherwise use events plus an outbox (only when needed). | DDD |
| APP-15 | Test use cases with concurrency-safe `InMemory*` fakes in `internal/<bc>/application/fakes/` that mirror conditional field updates. | TC · DDD |
| APP-16 | Paginate with a `PageRequest` whose `Limit` is capped (default 50, max 100), returning `Page[T]` with items and total from one snapshot, including an empty page. Use keyset/cursor pagination only when needed. | DDD |
| APP-17 | A call into another BC goes through a port the calling BC owns, implemented in the app package (`depguard`, `tools/checkrules`). A use case never calls another BC's use case. | DDD · TA |
| APP-18 | Clients send intents, never state. A command names the change; a use case never builds or saves an aggregate from client-supplied state. | DDD |
| APP-19 | A staff-only command carries `sharedkernel.Staff`, built only by `sharedkernel.NewStaff(actor)` after the role check, and the use case rejects `cmd.Actor.IsZero()`. | DDD · GSEC |
| APP-20 | A step driven by messages or retries is idempotent: when the aggregate is already in the target state, return an already-applied outcome with no write and no event. | DDD |
| APP-21 | Reserve scarce or paid work atomically across entry points and replicas. Count batch units, deduplicate retries and test the last slot under contention. | OWASP · APP-14 · API-10 |

## 4. go-adapters (ADP)

Applies to `internal/{api,worker,cli}` and `cmd/*`: `net/http`, `pgx/v5` + `sqlc`, outbox, workers, Cobra CLI, runtime.

| ID | Rule | Source |
|---|---|---|
| **HTTP** | | |
| ADP-01 | A handler is a thin `http.HandlerFunc`: decode bounded JSON, convert Request DTO to Command, execute the use case, write the Response DTO. It holds no business logic. | DDD · EG |
| ADP-02 | `*Request`/`*Response` carry `json` tags and live only in the app package (`tools/checkrules`). Never JSON-marshal domain entities; write one response DTO per audience. | DDD · TA |
| ADP-03 | Cap every string and slice length in request DTOs, apply `http.MaxBytesReader`, set `dec.DisallowUnknownFields()` and reject trailing JSON tokens. | GSEC · DDD |
| ADP-04 | One `APIError` / `WriteProblem` mapper per app switches exhaustively over each aggregate's error kind (`exhaustive`) with no hidden domain catch-all. | DDD · TA |
| ADP-05 | Status categories per conventions §6. A 5xx returns a generic body and logs the cause once via `slog`. A non-owner gets 404. | DDD · GSEC |
| ADP-06 | Decode, path, query, body-limit (413) and content-type (415) rejections all use the same RFC 9457 problem-details JSON shape (ADP-28). | DDD |
| ADP-07 | A 201 returns the ID and a `Location` header. Never answer 2xx for a no-op. PUT is idempotent; appends are POST. | DDD |
| ADP-08 | One route registration table per module (`http.ServeMux` `"METHOD /path/{id}"`), literal segments before parameters. IDs go in the path; no PII in query strings. | EG · GSEC |
| ADP-09 | Never emit hand-typed hypermedia links. Generate them from route helpers covered by a contract test, or omit links. | DDD |
| **Persistence** | | |
| ADP-10 | One `<Agg>Row` (or `sqlc` struct) per stored shape, mapped via `toDomain<Agg>(row)` through VOs and `<Agg>FromPersistence`. Never ignore parse errors, default malformed fields, or silently drop rows. | DDD |
| ADP-11 | Scope reads and updates by ID and owner. Guard updates by expected revision (`WHERE id = $1 AND customer_id = $2 AND revision = $3`), checking `RowsAffected() == 0` for `Conflict`. | DDD · GSEC |
| ADP-12 | Uniqueness is a DB constraint; map SQLSTATE `23505` (`*pgconn.PgError`) to `Conflict` or a named variant. A pre-check is only a fast path. | DDD |
| ADP-13 | Creation is insert-only with application-generated IDs. No client-reachable upsert, explicit column lists, never persist request DTOs. | DDD · GSEC |
| ADP-14 | Bind parameters only (`$1`, verified by `sqlc`); never `fmt.Sprintf` SQL (`gosec` G201/G202). Identifiers and sort columns come from a closed enum `switch`. | GSEC · TA |
| ADP-15 | Select only needed columns; never load secrets for lists. Paginate or limit every list, and avoid N+1 queries (`= ANY($1)`, joins). Close `pgx.Rows` and check `rows.Err()` (`rowserrcheck`, `sqlclosecheck`). | GDIAG · TA |
| ADP-16 | Instants are `TIMESTAMPTZ` (UTC); nullable columns map to pointers or `pgtype` nullables. Writer and reader agree on optionality (`tools/checkrules`). | DDD · TA |
| ADP-17 | A driver or I/O error becomes the cause of `Infrastructure`. Map known codes to domain variants; never discard the error or collapse an unreadable source into an empty slice. | DDD · GSEC |
| ADP-18 | Change root and desktop schemas only with new migrations, never by editing an applied one (`tools/checkrules --base`, CI). A column added to a table with rows is nullable or backfilled. Index frequent filters and sorts. | DDD · TA |
| ADP-19 | Test Postgres adapters against real Postgres (`testcontainers-go`): constraints, conditional updates, round-trips including NULLs. | TC · DDD |
| **Workers and CLI** | | |
| ADP-20 | Worker handlers are idempotent (keyed by message ID or conditional write), ack after commit, run with bounded concurrency (`errgroup.SetLimit`), and dead-letter poison messages after bounded attempts. | DDD · GSG |
| ADP-21 | A CLI uses `cobra`. Data goes to `os.Stdout`, logs and human/child output go to `os.Stderr` when stdout is structured (`--json`, pipes). Prompt interactively only when stdin/stdout are terminals and quiet/test modes are off. Library code returns `error`; only `main` calls `os.Exit` (`forbidigo`). | GSG · TA |
| **Runtime** | | |
| ADP-22 | An app is an `internal/<app>` library plus a thin `cmd/<app>/main.go`. `startup.Build(ctx, cfg)` builds use cases once and `startup.Run(ctx, ln, handler)` serves an injected `net.Listener` (tests bind `127.0.0.1:0`). | GSG · DDD |
| ADP-23 | Create `pgxpool.Pool` and `*http.Client` once, share through state, set explicit connect/query/server timeouts, and ping pools with a short timeout before serving. | GDIAG · GSEC |
| ADP-24 | Config comes from environment variables over an optional file. Decode external files into an unvalidated `rawConfig` (checking schema `version` first) and validate at startup. No cwd-relative paths (`forbidigo`); ship a valid example config. | GSEC · TA |
| ADP-25 | One `log/slog` logger configured in `main`. An outermost access-log middleware records method, path without query string, status, latency and request ID. Keep liveness separate from readiness. | EG · GSEC |
| ADP-26 | Shut down gracefully on `os.Interrupt` and `syscall.SIGTERM` via `signal.NotifyContext` and `srv.Shutdown` with a bounded deadline (api and worker) (`forbidigo`). | EG · TA |
| ADP-27 | Use one shared `*http.Client` with explicit timeouts (`noctx`, `forbidigo` banning `http.DefaultClient`/`http.Get`). Reject redirects by default and check status, media type and bounded decoded bytes. Retry only transient failures of idempotent calls with bounded backoff and jitter. | [net/http](https://pkg.go.dev/net/http#Client) · [io.LimitReader](https://pkg.go.dev/io#LimitReader) · GSEC · TA |
| **Errors on the wire** | | |
| ADP-28 | Error bodies are RFC 9457 problem details (`application/problem+json`) with extension members `code` (from `<Agg>Error.Code()`) and, on 422, `fields`. Clients key on `code`; never derive `code` from `err.Error()`. | DDD |
| ADP-29 | Request-to-Command conversion validates every field and collects all `[]ValidationError`; the 422 returns every field failure. VOs still fail fast individually. | DDD |
| **More persistence** | | |
| ADP-30 | Never pass user text to `to_tsquery` (`tools/checkrules`); use `websearch_to_tsquery` or `plainto_tsquery`, and escape `%`, `_` and `\` in `LIKE` input. | GSEC · TA |
| ADP-31 | *Only when needed:* outbox rows are appended by a helper requiring `pgx.Tx`, with typed envelope columns (conventions §6). Claim only the earliest unpublished row per aggregate with `FOR UPDATE SKIP LOCKED`, blocking successors on locked/delayed/failed predecessors, preserving `occurred_at`, bounding publish attempts, and recording `(consumer, message_id)` atomically. | DDD |

## 5. go-security (SEC)

Owns security-specific components. Its review checklist cites other skills' IDs: APP-06, APP-18, APP-19, ADP-03, ADP-05, ADP-11, ADP-13, ADP-14, ADP-30, DOM-15, BP-02, BP-12.

| ID | Rule | Source |
|---|---|---|
| **Access control** | | |
| SEC-01 | Authenticate every route except a short, explicit list of public routes. | GSEC · DDD |
| SEC-02 | Authorization fails closed: if the resource, action or HTTP method cannot be classified, deny. | GSEC |
| SEC-03 | Declare the authorization policy on the route or mux group where it is registered. Never re-parse `r.URL.RawPath` or `r.RequestURI` in middleware, which percent-encoding or path cleaning can bypass. | GSEC |
| SEC-04 | Use two layers: RBAC (role × action × resource kind) at the route, and ownership in the use case and query filter (APP-06, ADP-11). Random UUIDs are not access control. | GSEC · DDD |
| SEC-05 | For an owner-role caller, take identity from the verified token and ignore client-supplied owner IDs. Ordinary request DTOs omit `id`, owner and role; only the dedicated role request carries the requested role. Reject ambiguous parameter combinations with 400. | GSEC |
| SEC-06 | Keep the permission matrix small, keyed by typed constants, embedded in code and fully tested with an exhaustive `switch`. | GSEC |
| **Credentials** | | |
| SEC-07 | Hash passwords with Argon2id (`golang.org/x/crypto/argon2`, `IDKey`, `crypto/rand` salt) or bcrypt (cost ≥ 10), honoring context cancellation and concurrency bounds. Enforce NIST SP 800-63B length-based policy on the server before hashing. | GSEC |
| SEC-08 | Never derive a credential from identifiers or personal data. Generate random one-time credentials with `crypto/rand` (`gosec` G404) and force rotation. | CRC · GSEC · TA |
| SEC-09 | Use uniform responses and comparable work for login and recovery. Verify a dummy hash for unknown logins and map hasher errors to 500. Require equivalent factors on all login paths and count each attempt in a batch against bounded IP and account limits (429). | GSEC · OWASP |
| SEC-10 | JWT verification pins allowed algorithms (`jwt.WithValidMethods`), requires `exp` and `sub` (plus `iss`/`aud` across services), and rejects short secrets (<32 random bytes) or sample placeholders at startup. | GSEC |
| SEC-11 | Logout revokes server-side via a `jti` store on the verification path that fails closed and retains revocations throughout the token acceptance window. Otherwise document that logout is client-side only. | GSEC |
| **Secrets and data** | | |
| SEC-12 | Secrets come only from environment variables or a secret store, never committed files (`tools/checkrules`, `gosec` G101, gitleaks). | GSEC · TA |
| SEC-13 | Every type holding or borrowing a secret implements redacting `String()`, `GoString()` and `slog.LogValuer` (`LogValue()`) (`tools/checkrules`). Entities containing secrets wrap them in such types. | GSEC · TA |
| SEC-14 | No PII or secrets in `slog` logs, stdout or parser errors; log subject IDs. When decoding secret-bearing files/payloads, expose only a safe category and offset/line; discard raw text and wrapped causes. Never log raw untrusted newlines/control chars. | GSEC |
| SEC-15 | Response DTOs never carry secrets. Show hidden values only to authorized roles via audience-specific DTOs, and expose no oracles. | GSEC · DDD |
| **Surface** | | |
| SEC-16 | Validate uploads: MIME/scheme allowlist, bounded size (`http.MaxBytesReader` + `io.LimitReader`), and magic-byte sniffing (`http.DetectContentType` / header verification). | GSEC |
| SEC-17 | CORS starts at deny-all and allows exact parsed origins from config (scheme, host, effective port). | GSEC |
| SEC-18 | The app uses a least-privilege DB user; dev services bind `127.0.0.1`. Agent tooling with DB access uses a read-only role and pinned packages. | GSEC |
| SEC-19 | Supply chain: `govulncheck` in CI, committed `go.sum` verified by `GOSUMDB`, `gosec` enabled, no `replace` to unreviewed forks, GHSA/GO advisories tracked. Configuration lives in `go-project`. | GSEC · TA |
| **Account management** | | |
| SEC-20 | Changing a credential re-verifies the current credential first. | GSEC |
| SEC-21 | Role changes require a dedicated permission and explicit delegation rules over caller, current target role and requested role. | GSEC |
| SEC-22 | Role and active status are read from the store on each request (cached for seconds at most). A role claim in a JWT is never authority on its own. | GSEC |
| **More surface** | | |
| SEC-23 | Store files under server-generated typed IDs inside an `os.Root` (`os.OpenRoot`, Go 1.24+) so `..`, separators and symlinks cannot escape (`filepath.Join` does not confine traversal). Cap reads with `io.LimitReader(r, max+1)`, replace state/secret files atomically via same-dir `0o600` temp file (`0o700` dir), and keep downloads authenticated and owner-scoped (`forbidigo`). | GSEC · TA |
| SEC-24 | *Only when the API sets cookies:* auth cookies are `HttpOnly; Secure; SameSite=Lax` (or `Strict`), protected with `http.NewCrossOriginProtection()` (Go 1.25+), set by the server and revoked on logout. | GSEC |
| SEC-25 | *Only with OAuth:* `state` (and PKCE verifier) live in `HttpOnly; Secure` cookies checked on callback; expire both cookies on consumed callbacks even on failure. Link OAuth identity to an existing account only after proving control, never by email match alone. | GSEC |
| SEC-26 | *Only when needed:* audit records are append-only, written in the same transaction as the change (never after response), include rejected authorization attempts, and name subjects by ID, not PII. | GSEC |
| SEC-27 | Minimize sensitive copies, separate storage and key privileges, and verify expiry for exports, caches and backups. | OWASP |
| SEC-28 | Verify bounded original webhook bytes, signed freshness when supported, and sender authority before dispatch. Deduplicate effects durably. | HOOK · APP-20 · ADP-31 |
| SEC-29 | Test delivery of redacted security alerts to a designated responder. | OWASP |
| SEC-30 | Trace trust boundaries to assets, actors, abuse cases, controls, negative tests and residual risk. Distinguish missing evidence from failures. | OWASP |

## 6. go-project (PRJ)

A procedure (workflow steps), explicit-only. The rules below describe what it generates.

| ID | Rule | Source |
|---|---|---|
| PRJ-01 | Single Go module `go.mod` (`internal/`, `cmd/`, `tools/checkrules`, `migrations/`, `docs/`), checking BC names, aggregate error names and group membership against existing names before generation. | GLAY · DDD |
| PRJ-02 | `go.mod` pins the `go` language directive and exact `toolchain` from `go version` at creation, keeping CI and local toolchains aligned. | GLAY · GSEC |
| PRJ-03 | `.golangci.yml` (`version: "2"`) per conventions §9: `govet`, `errcheck`, `staticcheck`, `errorlint`, `exhaustive`, `bodyclose`, `noctx`, `gosec`, `depguard`, `forbidigo` (with fix-naming reasons), `nolintlint`, `rowserrcheck`, `sqlclosecheck`; `gofmt` defaults only. | TA · GSEC |
| PRJ-04 | Commit `go.sum`, keep `GOSUMDB` enabled, and run CI with `-mod=readonly`. | GSEC · TA |
| PRJ-05 | Supply-chain & vulnerability baseline: `govulncheck` and `gosec` in CI, `depguard` banning deprecated/mocking/unsafe packages, and optional `osv-scanner.toml` ready for `go-vuln-onboarding`. | GSEC · VP |
| PRJ-06 | BC packages (`internal/<bc>/{domain,application}`) have zero infrastructure imports, enforced by `depguard` and `tools/checkrules`. | DDD · TA |
| PRJ-07 | No empty packages: add a BC or app package only when it has code (`tools/checkrules`). | GLAY · TA |
| PRJ-08 | GitHub Actions pinned by full commit run on PRs and merge groups with `gofmt -l`, `go vet`, `golangci-lint run`, `go run ./tools/checkrules`, applied-migrations check (ADP-18), `go test -race ./...`, `govulncheck ./...`, frontend binding drift + npm checks when present, and a weekly schedule (fuzz smoke + `govulncheck`), with read-only permissions and concurrency cancel. | TA · GSEC · GH |
| PRJ-09 | Dockerfile: multi-stage (`golang` builder with `CGO_ENABLED=0 -trimpath` → non-root `distroless/static:nonroot`), no baked secrets, `.dockerignore`. Compose: pinned images, named volumes, ports bound to `127.0.0.1`. | GSEC |
| PRJ-10 | Generate `AGENTS.md` (commands, layout, key rules, docs map, markdown allowlist enforced by `tools/checkrules`, and a check-first corrections rule), `CLAUDE.md` importing `@AGENTS.md`, and `tools/checkrules`. | TA |
| PRJ-11 | App types: `api` (`net/http` + `pgx/v5` + `sqlc` + migrations), `worker`, `cli` (Cobra), `desktop` (Wails). Each is `internal/<name>` + thin `cmd/<name>/main.go`. | GLAY · DDD |
| PRJ-12 | Before reporting done, the generated module passes `gofmt -l`, `go vet ./...`, `go run ./tools/checkrules`, `go test -race ./...` (and `golangci-lint run` when installed). | TA |
| PRJ-13 | With two or more subdomains, BC trees are grouped one level deep (`internal/<subdomain>/<bc>/{domain,application}`), updating `depguard` and `tools/checkrules` paths cleanly. | DDD |
| PRJ-14 | Each BC gets `docs/domain/<bc>.md` from a template: vocabulary, invariants, events and consumers, use-case pre- and postconditions (`tools/checkrules`). | DDD · TA |
| PRJ-15 | The scaffold asks one question instead of inferring a mode, refuses when the target already exists, and never overwrites a file. | TA |

## 7. go-plan (PLN)

A procedure for tasks without a PRD, invoked explicitly.

| ID | Rule | Source |
|---|---|---|
| PLN-01 | Research before planning, blind to the task: when the change spans several areas, read-only subagents told where to look (never what the task is) report paths, contracts, conventions, and code not to copy with the rule it breaks; a 1–2 file change reads directly and writes findings down. | TA |
| PLN-02 | Agree the public contracts with the user before writing the plan: packages and files touched, interface and function signatures, error kinds/codes, migrations and test names. Omit unchanged kinds. Write no plan file until agreed. | DDD |
| PLN-03 | Phases are vertical slices. Each leaves the module green (`gofmt`, `go vet`, `golangci-lint`, `checkrules`, `go test -race`). Phase 1 produces something observable. An aggregate's invariants land in the same phase as the aggregate. | DDD |
| PLN-04 | The plan file is the state: the current phase is the first one with an unchecked item, and implementation ticks items as it finishes them, so work resumes across sessions. | DDD |
| PLN-05 | The plan lives at `docs/plans/<YYYY-MM-DD>-<slug>.md` with Goal, Context (doc/code links, agreed decisions) and Phases (description, public contracts, checklist ending with the Go gate). | DDD |

## 8. Retired and dropped

Nothing is retired yet. Rust-only concepts deliberately **not** ported to Go:

| Rust concept | Why not carried over to Go |
|---|---|
| `Cargo.toml` virtual workspaces, `resolver = "3"`, `rust-toolchain.toml`, `Cargo.lock` `--locked` | Replaced by Go modules (`go.mod`, `go.sum`, `GOSUMDB`, `toolchain` directive, `-mod=readonly`) |
| `thiserror` / `anyhow` / `Result<T, E>` / `Option<T>` / `TryFrom` / `#[must_use]` / `Deref` | Replaced by Go typed `*<Agg>Error`, `%w`, `errors.Is`/`As`, `(T, bool)` / pointers, `Parse*`/`New*`, `IsZero()` |
| Tokio `spawn_blocking`, `MutexGuard` across `.await`, `async-trait`, RPITIT, `Pin`/futures | Go goroutines use an M:N preemptive runtime with netpoller; replaced by `context.Context`, `errgroup`, `sync.Mutex` discipline and `testing/synctest` |
| `#[expect(clippy::...)]`, `clippy.toml`, `mod.rs` vs file-based modules, `cargo-nextest`, `cargo-mutants`, `Miri`, `divan`, `dhat`, `jemalloc` | Replaced by `golangci-lint` v2 (`//nolint:<linter> // <reason>`), `go vet`, `go test -race`, native `go test -fuzz`, `for b.Loop()`, `benchstat`, `testing.AllocsPerRun`, `pprof`, `go tool trace`, `GOMEMLIMIT`/`GOGC` |
| `cargo deny`, `cargo audit`, `cargo auditable`, `RUSTSEC-` | Replaced by `govulncheck`, `vuln.go.dev` (`GO-YYYY-NNNN`), `osv-scanner`, `go version -m` built-in binary buildinfo, `go list -deps`, `go mod why -m` |
| Tauri 2 (`src-tauri/`, `tauri.conf.json`, `capabilities/`, `ts-rs`) | Replaced by Wails (`cmd/desktop/`, `internal/desktop/`, `wails.json`, narrow bound services, `tygo`/Wails bindings) |

## 9. go-performance (PRF)

Applies to code whose CPU time, allocations, GC overhead, peak memory or binary size matter.

| ID | Rule | Source |
|---|---|---|
| **Measure first** | | |
| PRF-01 | Start from a budget: a number per app with its condition (p99 latency, allocs/op, peak RSS, GC CPU %, binary size), from `docs/architecture.md` or the user. Without one, only defaults apply. | GDIAG |
| PRF-02 | Measure with the right Go tool on realistic inputs: `go test -bench -benchmem -count=10` + `benchstat` (`for b.Loop()`), `pprof` (CPU, allocs, heap, goroutine, mutex, block), `go tool trace` / `FlightRecorder`, `go build -gcflags=-m` escape analysis. Never `time.Since` on a tiny run. | GDIAG |
| PRF-03 | One change at a time, before/after `benchstat` or profile numbers kept with the change, and a kept gain locked by a test (`reflect.TypeOf(T{}).Size()`, `testing.AllocsPerRun`, benchmark). | GDIAG |
| **Defaults while writing** | | |
| PRF-04 | Lock the size of every type held in bulk (`reflect.TypeOf(T{}).Size()`) and order struct fields to avoid wasted alignment padding (`govet` fieldalignment). | GDIAG |
| PRF-05 | Stream instead of collecting (`pgx.Rows`, `bufio.Scanner`, `csv.Writer`), and bound physical records and bytes per record independently of distinct keys. Reject truncated records at the `LimitReader` boundary. | ADP-03 · APP-16 · GDIAG |
| PRF-06 | Reuse buffers in loops ([`bytes.Buffer.Reset`](https://pkg.go.dev/bytes#Buffer.Reset), avoid relying on [`strings.Builder.Reset`](https://go.dev/src/strings/builder.go) to keep capacity, `strconv.AppendInt`) instead of `fmt.Sprintf` per item; preallocate slices and maps (`make([]T, 0, n)`) when size is known. | GDIAG · EG |
| PRF-07 | Buffer file and socket I/O (`bufio.Reader`/`bufio.Writer`), flush and check `Flush()`/`Close()` errors before returning, and always close HTTP response bodies (`bodyclose`). | GDIAG · TA |
| PRF-10 | Pick the data structure for the access pattern: `map[K]struct{}` for repeated membership, ring buffer / slice queue (nil popped pointers so GC can collect them!), streamed queries or keyset pagination instead of `OFFSET` loops. | APP-16 · GDIAG |
| **Growth in long-running processes** | | |
| PRF-08 | Every cache and map keyed by external input has a hard entry cap, TTL/eviction policy (preserving live rate limits), a key carrying every scope (tenant/owner), singleflight coalescing (`singleflight.Group`) or stale rejection, read-start freshness, and a measurement justifying it. | APP-06 · GDIAG |
| PRF-09 | Bounded memory per connection: cap concurrent handlers/workers, bound request and frame buffers (`http.MaxBytesReader`, pooled buffers sized to need), and check goroutine counts so idle connections never leak goroutines. | BP-13 · GDIAG |
| PRF-11 | Reduce GC scan and heap overhead cheapest step first: avoid pointer-heavy slices when flat value structs work, copy live values when oversized backing storage matters ([`slices.Clip`](https://pkg.go.dev/slices#Clip) keeps the array), intern/pool (`sync.Pool`, resetting and capping returned buffers) only after a heap profile. | GDIAG |
| PRF-12 | Compare live heap (`pprof` `inuse_space`), goroutine profiles and container RSS over a soak before tuning GC: growing `inuse_space` or goroutines is a leak; flat heap with high GC CPU or OOM spikes is tuned with `GOMEMLIMIT` (~80–90% of container memory limit) and `GOGC` (`go.dev/doc/gc-guide`). Keep changes only with numbers. | GDIAG |
| **Build** | | |
| PRF-13 | Release builds use `-trimpath` and `CGO_ENABLED=0` where possible; servers keep symbols/DWARF (or store debug symbols separately) for `pprof` and adopt PGO (`default.pgo`) only from representative production CPU profiles; CLIs and desktop builds may strip with `-ldflags="-s -w"` and measure binary size. | GDIAG · SEC-19 |
| PRF-14 | Compare cold and warm build costs and attribute download, compile, link, test and service startup time. | GOCMD · PRF-02 |
| PRF-15 | Reuse compatible trusted caches without dropping checks. Distinguish cached results from fresh runs. | GOCMD · GH |
| PRF-16 | Share a test server only for measured startup cost. Isolate data and pools, bound concurrency and verify cleanup. | TC · BP-25 |

## 10. go-desktop (DSK)

Applies to a Wails desktop app (`cmd/desktop` + `internal/desktop`): bound services, state, IPC, CSP, local data, packaging.

| ID | Rule | Source |
|---|---|---|
| **Layout and state** | | |
| DSK-01 | `cmd/desktop/` holds the Wails root (`main.go`, `wails.json`, `migrations/`, `ui/` with its own `package.json`); `internal/desktop/` holds all command logic, state, DTOs and SQLite adapters with zero Wails runtime imports (`tools/checkrules`). | GLAY · DDD · TA |
| DSK-02 | Build `DesktopState` once at startup (app dirs, `slog`, SQLite pool, embedded migrations, use cases) and inject it into narrow bound service structs. Bound methods never construct use cases or open pools. | ADP-22 · DDD |
| **Commands** | | |
| DSK-03 | A bound method is thin: request DTO, conversion to Command with caller from state, execute use case, response DTO. Domain entities and BC types never cross the Wails IPC boundary. | ADP-01 · ADP-02 · SEC-05 |
| DSK-04 | One JSON-serializable `CommandError` with `kind`, `code` and `fields` (ADP-28 contract), mapped exhaustively per aggregate (`exhaustive`) with no hidden catch-all; causes are logged once and never serialized. | ADP-04 · ADP-28 · TA |
| DSK-05 | Bound methods never panic and never block indefinitely: honor `ctx`, bound I/O deadlines, and run long exports off the UI call with progress events/callbacks and cancellation (`BP-02`, `BP-13`). | BP-02 · BP-13 |
| DSK-06 | The webview is untrusted input: cap payload bytes, bound slice lengths, validate every string length in runes, and reject unknown JSON fields. | ADP-03 · GSEC |
| DSK-07 | A bound method never takes a filesystem path, URL or command to execute from the webview; Go opens native file dialogs (`runtime.SaveFileDialog` / `OpenFileDialog`) or confines operations to app directories with `os.Root`. | SEC-23 · GSEC |
| DSK-08 | Progress and streamed updates emit typed events (`EventsEmit` or channel callback) rather than polling status methods. Exports use one owner-scoped snapshot, a reusable buffer, and atomic temp-file replacement after flush. Large binary data uses an asset handler or file stream, never a JSON byte array. | PRF-05 · PRF-06 |
| **Webview security** | | |
| DSK-09 | Bind only narrow, purpose-specific service structs (`OrdersService`, `HelpService`); never bind a god struct or expose OS/filesystem helpers to the webview. Scope every window to its minimal capabilities. | GSEC |
| DSK-10 | Enforce a strict CSP in `index.html` (`default-src 'self'; script-src 'self'; object-src 'none'`; no `unsafe-eval`, no remote scripts); validate bundled/dev origins strictly and open allowlisted `https://` links in the system browser only. | GSEC |
| **Local data and secrets** | | |
| DSK-11 | Local data is SQLite via pure-Go `modernc.org/sqlite` inside `os.UserConfigDir()`/`os.UserDataDir` (`os.Root`, `0o700` dir, `0o600` db), with `//go:embed` SQL migrations run before any bound call. Never cwd-relative paths or edited migrations. | ADP-18 · ADP-24 · GSEC |
| DSK-12 | Secrets live in the OS keychain (`github.com/zalando/go-keyring`) and are read in Go: never in config files, SQLite, `localStorage` or the UI bundle. Long-lived tokens never reach the webview. | SEC-12 · SEC-13 |
| **Release and runtime** | | |
| DSK-13 | Ship signed: update manifests verified over HTTPS with cryptographic signatures (private key in CI secrets only), plus macOS code signing/notarization and Windows Authenticode signing in CI. | GSEC |
| DSK-14 | One `slog` logger writes JSON logs to the OS app log directory with size rotation and a cap on retained files, plus top-level panic recovery logging. No PII. | ADP-25 · SEC-14 |
| DSK-15 | Shut down cleanly in Wails `OnShutdown`: cancel background contexts, drain active exports/workers, and close SQLite within one deadline, reporting incomplete shutdown (`forbidigo`). | ADP-26 · TA |
| DSK-16 | Keep footprint small: create secondary windows on demand and destroy them when closed; keep large datasets in Go and send one page (`PageResponse`) at a time (APP-16). | APP-16 · PRF-09 |
| DSK-17 | Test every desktop command without a window: `cmd/desktop` wrappers only forward calls to `internal/desktop`, which unit tests exercise directly over `InMemory*` fakes with `-race`. | APP-15 · ADP-22 |

## 11. go-ui (UI)

Applies to the frontend of a Go app: the Wails webview UI (`cmd/desktop/ui`) or a browser client of `cmd/api` (`web/`).

| ID | Rule | Source |
|---|---|---|
| **Wire contract** | | |
| UI-01 | Wire types are generated from Go DTOs (`tygo` for HTTP, Wails bindings for desktop), committed, and drift-checked against a clean generation locally and in CI, including filenames. Money uses exact decimal strings of minor units. Other 64-bit integers use `number` only within JS safe integers. Timestamps are RFC 3339 strings. | DDD · TA |
| UI-02 | One client module per backend is the only code calling `fetch` or Wails bindings. Set deadlines (`AbortSignal.timeout`), abort superseded requests, discard stale responses and normalize transport/decoding failures to `AppError { kind, code, fields }`. | DDD |
| UI-03 | Handle errors by `code`, never by parsing `title`, `detail` or prose; an unknown code falls back on `kind` or HTTP status. | ADP-28 · DSK-04 |
| UI-04 | Map 422 `fields` onto form controls by field name with `reason` translated, plus a form-wide fallback when `fields` is absent. Client checks mirror server limits for quick feedback but never replace them. | ADP-29 |
| **Views** | | |
| UI-05 | Every async view renders four states: loading, empty, error (with retry when safe to repeat) and success. | DDD |
| UI-06 | Update optimistically only for idempotent operations, rolling back only on a definitive refusal. Keep pending writes disabled and reconcile uncertain results with a read before retry. | ADP-07 |
| UI-07 | The UI hides affordances a role lacks but never decides access: the Go server enforces every call and the UI handles 403 and 404. Browser sessions use a same-origin cookie adapter; tokens are never readable by script. | SEC-02 · SEC-04 · SEC-22 · SEC-24 · DSK-12 |
| UI-15 | Render server and user text as text, never as HTML: no `innerHTML` or raw-HTML escape hatch on data. In a Wails webview an XSS can invoke every bound Go method. | GSEC · DSK-10 |
| UI-11 | Long lists are paginated (`PageResponse`) or virtualized; never load an entire collection into the browser/webview to filter or count it. | APP-16 |
| UI-12 | Enforce a frontend memory and bundle budget in CI, cap client caches, and clean up every subscription, Wails `EventsOn` listener, timer and `AbortController` even on early unmount. | DSK-16 |
| **Design** | | |
| UI-08 | Design tokens are CSS custom properties for color, spacing, type, radius and motion; components use tokens, never raw values. Light and dark themes follow `prefers-color-scheme` with a stored override. | DDD |
| UI-09 | Meet WCAG 2.2 AA: semantic HTML, labels for all controls, visible unobscured focus, keyboard path for every action, 4.5:1 text and 3:1 control contrast, ≥24×24 px targets, no color-only meaning, and `prefers-reduced-motion`. | DDD |
| UI-10 | Messages come from catalogs keyed by error `code`, field `reason` and status, never concatenated fragments. Format numbers, money and dates via `Intl` in the user's locale without floating-point money math. | ADP-28 |
| UI-14 | Visual design names concrete choices: system font stack, tabular numerals in tables, one accent color, status as text plus color, data-appropriate density, and none of the named generic patterns (gradient heroes, glass cards, pill buttons everywhere, cream backgrounds, emoji icons, numbered section labels). | DDD |
| **Desktop UX** | | |
| UI-13 | A Wails desktop window behaves like a native app: native menus and accelerators for main actions, saved window bounds, file dialogs opened by Go (DSK-07), and external links opened in the system browser. | DSK-07 · DSK-10 |

## 12. go-architecture (ARC)

Applies before a new Go module or major addition is scaffolded: the module blueprint (`docs/architecture.md`), explicit-only.

| ID | Rule | Source |
|---|---|---|
| **Inputs and scope** | | |
| ARC-01 | Read the PRD, system design and (for an addition) existing `go.mod` and `internal/` before proposing; map every FR to a context, every design module to a context or app, every NFR to a decision or budget and every existing package to a constraint, citing IDs instead of copying them. | DDD |
| ARC-02 | Decide only the Go shape. Stack-agnostic trade-offs stay open for system design; any input contradicting conventions goes to the user first. | DDD |
| ARC-03 | Propose the blueprint in chat and write `docs/architecture.md` only once the user agrees. | DDD · PLN-02 |
| **Module shape** | | |
| ARC-04 | Add an app package (`internal/<app>` + `cmd/<app>`) only for a stated need: `api`, `worker`, `cli`, `desktop`. Apps adapt the same use cases independently and never import one another (`depguard`, `tools/checkrules`). A tool with no domain is one small module. | GLAY · PRJ-07 · PRJ-11 · TA |
| ARC-05 | Draw a context around one vocabulary and cohesive invariants, with its aggregate roots; a word with two meanings is two models joined by an ID; split on language or invariants, never per table or screen. Context sections seed `docs/domain/<bc>.md`. | DOM-13 · DOM-24 |
| ARC-06 | Name subdomains only for business areas the inputs describe, and group packages per PRJ-13 once there are two or more. | PRJ-13 |
| ARC-07 | No context-to-context import edge (`depguard`, `tools/checkrules`): cross-context needs use a port the caller owns (implemented in an app) or an event; `internal/sharedkernel` holds only types two contexts share. | DOM-24 · APP-17 · TA |
| **Requirements** | | |
| ARC-08 | Adopt an only-when-needed pattern (events and outbox, ledger, audit trail, OAuth, cursor pagination) only with the requirement that triggers it, cited. | DDD |
| ARC-09 | Record resource budgets as numbers per app with source and condition (p99 latency, peak RSS, allocs/req, GC CPU %, binary size, startup time); a missing number is an open question. | PRF-01 |
| ARC-10 | Take data and deployment from conventions (Postgres via `pgx/v5` + `sqlc` for services, `modernc.org/sqlite` for desktop, `go-project` CI and Docker); record departures as `BD-NNNN` decisions. | PRJ-08 · PRJ-09 |
| **Delivery** | | |
| ARC-11 | Milestones are vertical slices; milestone 1 is a walking skeleton through every app and store, built by CI and run as production runs it; each later milestone is observable, lists FRs and lands invariants with their aggregate. | PLN-03 |
| ARC-12 | Every unknown is an open question with what it blocks and a recommended answer; every risk names the check that retires it and its milestone. No hedged decisions. | DDD |
| ARC-13 | One document, `docs/architecture.md`, in the template's shape, with stable `BD-NNNN` decisions that are superseded, never renumbered or deleted; every FR, NFR and design module is traced. | PLN-05 |
| ARC-14 | Give the exact `go-project` `scaffold.sh` command when generating packages, any manual steps and `go-plan` per milestone. For additions without generation give only the manual handoff. Run no scaffold and write no code. | PRJ-15 |

## 13. go-vuln-* (VUL)

The vulnerability family shares one prefix, so each row names its **home**: the one `go-vuln-*` skill that defines it in bold. `scripts/check-skills.sh` checks that each skill defines exactly the rows whose Home is that skill. Files, ledger columns and statuses are in [conventions §12](conventions.md#12-vulnerability-management).

| ID | Home | Rule | Source |
|---|---|---|---|
| **Program** | | | |
| VUL-01 | go-vuln-program | The ledger (`docs/security/ledger.tsv`) is the program's state: every finding from every scanner has a row there, and triage, units, cases and reports read and update it. Nothing is tracked only in chat or an external tracker. | VP |
| VUL-02 | go-vuln-program | Report from the ledger, never from raw scanner counts: open findings and units by priority and age against the SLA, naming every overdue one. | VP |
| VUL-03 | go-vuln-program | Refresh against `vuln.go.dev`, rescan at `HEAD` (`govulncheck ./...`, `osv-scanner`), compare with the ledger and read units, cases and deployment records changed since the last report. Reopen due or invalidated decisions even for silent scanners. Distinguish source regressions from deployment rollbacks. | VP · GSEC |
| VUL-04 | go-vuln-program | The agent prepares decisions and people make them: accepting a risk, setting the SLA policy and changing scope are asked for, with the case or unit file supporting each. | VP |
| **Ledger** | | | |
| VUL-05 | go-vuln-ledger | One row per advisory, module and location: `GO-YYYY-NNNN`, `GHSA-` and `CVE-` aliases of one advisory merge into one row, including overlap through aliases alone. Code and secret rows use stable, non-sensitive occurrence IDs (`gosec:G304#id`). Keep OWASP and ASVS labels in `note` across reimports. The ledger check rejects recognized classification IDs in identity fields. | VP · GSEC · TA · OWASP |
| VUL-06 | go-vuln-ledger | Use the closed status set. `affected` needs a priority. `in-progress` and `fixed-pending-deploy` need priority and unit. `fixed` needs unit. `accepted` needs case and review date. `false-positive` and `not-affected` need unit or case. `not-affected` also needs a VEX justification and a review date for an inline mitigation (`check-ledger.sh`). | VP · TA |
| VUL-07 | go-vuln-ledger | Every advisory ignore (`osv-scanner.toml`, `docs/security/govulncheck-ignore.toml`) matches a `go.mod` ledger row that is `not-affected`, `accepted` or `false-positive` with no review due yet, cites the matching case or unit in its `reason`, and its supporting file exists (`check-ledger.sh`). | VP · TA |
| VUL-08 | go-vuln-ledger | `first_seen` is the date of the first scan that reported the finding. Keep the earliest known date and reject future dates. Re-imports, alias merges and version bumps leaving the advisory open keep it (`check-ledger.sh`). | VP · TA |
| VUL-09 | go-vuln-ledger | Map every scanner finding to a ledger row. A fresh scan of `HEAD` reporting a `fixed` finding again reopens its row as `new` for triage, retaining history. Reopen decisions when evidence becomes stale. A finding with missing data still gets a `new` row with a note. | VP |
| **Prioritization** | | | |
| VUL-10 | go-vuln-prioritization | Reassess all exposed rows through deployment verification. Priority comes from exploitability verdict (including `govulncheck` symbol reachability), artifact exposure and known exploitation (KEV, public exploit, EPSS) together, never CVSS base score alone. | VP · GSEC |
| VUL-11 | go-vuln-prioritization | SLA deadlines come from `docs/security/policy.md`, counted from `first_seen`. When the policy has none, ask for them and record the answer. Never invent a number of days. | VP |
| VUL-12 | go-vuln-prioritization | Group every affected row by fix action, reusing assigned units. Each unit can be tested and deployed independently and takes its findings' highest priority and earliest applicable deadline. | VP |
| **Exploitability** | | | |
| VUL-13 | go-vuln-exploitability | Separate shipped runtime exposure from test/tool exposure by running `govulncheck -show traces` and `go list -deps` with the exact release `GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags` and `./cmd/<app>` target on a matching builder. Check stdlib toolchain advisories against the build's `go version`. A `go.mod` line alone proves neither. | VP · GSEC |
| VUL-14 | go-vuln-exploitability | A `not-affected` verdict names its OpenVEX/CISA VEX justification and records the evidence (`govulncheck -format openvex` / `-show traces`, `go list -deps`, call-site grep, build tags) in the unit or case file. "Not used" without evidence stays `affected`. | VP · GSEC |
| VUL-15 | go-vuln-exploitability | Check the advisory's affected packages, symbols, `GOOS` and `GOARCH` (`vuln.go.dev` OSV entry) against the code, including interface calls, reflection, `init()` side effects and `govulncheck` call traces. A reachable symbol fed attacker-controlled input is affected. | VP · GSEC |
| VUL-16 | go-vuln-exploitability | Treat stdlib/runtime and memory-unsafety (`unsafe`/`cgo`) advisories with full urgency when reachable. Retracted (`retract` in `go.mod`) or unmaintained modules without an active exploit get a replacement unit with the policy's deadline, never P1 by default. | GSEC · VP |
| **Remediation** | | | |
| VUL-17 | go-vuln-remediation | Triage stops before implementation. Start or resume an authorized fix on one branch per unit, isolate uncommitted edits by worktree and end with a green Go gate (`gofmt`, `go vet`, `golangci-lint`, `checkrules`, `go test -race`). | VP |
| VUL-18 | go-vuln-remediation | Choose the fix in order, stopping at the first that works and recording why earlier ones didn't: a compatible `go get` upgrade (or Go toolchain point release for stdlib), upgrading the parent module that pins it, a `/vN` major upgrade, scope reduction, an inline mitigation in your own code, then a `replace` directive. | VP · GSEC |
| VUL-19 | go-vuln-remediation | Prove the fix: rerun the scanner that reported it plus `govulncheck ./...` on the updated `go.mod`/`go.sum`, and keep a regression test for own-code fixes. The unit file records commands and outputs for every finding and variant. | VP · GSEC |
| VUL-20 | go-vuln-remediation | The unit file `docs/security/units/U-NNNN.md` has one shape: findings, verdict and evidence, fix and rejected alternatives, gate result, deploy and verification. | VP |
| VUL-21 | go-vuln-remediation | A unit stops at a local branch with a green gate and an updated unit file. Never push, open a pull request, merge or deploy unless the user asks. | VP |
| **Upgrade** | | | |
| VUL-22 | go-vuln-upgrade | Upgrade only the target (`go get <module>@v<fixed>` and `go mod tidy`, or bump `go`/`toolchain` for stdlib advisories). Preserve pre-existing staged/unstaged work, diff `go.mod`/`go.sum` against the start, and accept only changes the fix requires. | VP · GSEC |
| VUL-23 | go-vuln-upgrade | When a parent module constrains or conflicts with the fix, inspect `go mod graph` and `go mod why -m <module>`, upgrade the parent module cleanly, and confirm the fixed version in `go list -m <module>`. | VP · GSEC |
| VUL-24 | go-vuln-upgrade | A `replace` directive in `go.mod` is a last resort only when no release fixes the advisory and the user agrees: point to a reviewed fork pinned to an exact pseudo-version/commit, record its upstream removal trigger in the unit, and never ship local filesystem `replace` paths. | VP · SEC-19 |
| VUL-25 | go-vuln-upgrade | A Go major upgrade (`/v2`, `/v3`) or Go toolchain minor bump is a code change: read breaking changes, update import paths, keep the module's compatibility target accurate, and run the full `-race` gate. | VP · GSEC |
| **Scope reduction** | | | |
| VUL-26 | go-vuln-scope-reduction | When no release fixes it or the upgrade is blocked, remove the vulnerable code from the build before mitigating around it: drop an unused module (`go mod tidy`), remove the import or disable the build tag pulling it, or replace the module. | VP |
| VUL-27 | go-vuln-scope-reduction | After a reduction, re-run `go list -deps` and `govulncheck` with every release artifact's exact `GOOS`/`GOARCH`/`CGO_ENABLED`/`-tags` and verify the vulnerable package is absent from runtime builds; assess remaining test/tool paths separately. | VP · GSEC |
| VUL-28 | go-vuln-scope-reduction | A replacement module passes dependency intake: prefer stdlib first, otherwise maintained, no open advisories in `vuln.go.dev`, permitted license, verified via `GOSUMDB`. Switching is gated like a major upgrade. | VP · SEC-19 |
| VUL-29 | go-vuln-scope-reduction | A mitigation in your own code counts as `inline_mitigations_already_exist` only with a regression test sending the exploit input and proving it is rejected before reaching the vulnerable package. | VP |
| **Verification** | | | |
| VUL-30 | go-vuln-verify | Keep changes `in-progress` until merge and `fixed-pending-deploy` until verified everywhere. Inspect the deployed binary with `go version -m` and `govulncheck -mode binary` (or matching SBOM). Tie own-code fixes to each running `vcs.revision`/image digest and passing regression test. | VP · GSEC |
| VUL-31 | go-vuln-verify | Verification only reads: inspect deployment records, image digests, `go version -m` buildinfo or version endpoints in every environment and region where the finding existed. Never redeploy or restart to check. | VP |
| VUL-32 | go-vuln-verify | Record verification date and evidence. Mark verified fixes and removals `fixed` and remove their ignores. Verified build-tag exclusions and inline mitigations get `not-affected` with VEX justification, unit and `review_by`. Rescan and run `check-ledger.sh`. | VP · TA |
| **Code findings** | | | |
| VUL-33 | go-vuln-code | Reproduce a code finding as a failing test (or fuzz/race reproducer) before fixing it, and keep it as the regression test. A trace disproving a scanner claim supports a false-positive case; failure to reproduce alone leaves an evidence gap. | VP · GSEC |
| VUL-34 | go-vuln-code | Fix in the layer owning the code under that skill's rule, then search for variants across the module, triage each separately and group by fix action. | VP |
| VUL-35 | go-vuln-code | Run external programs without a shell: `exec.CommandContext(ctx, fixedBin, args...)` with input-derived arguments after `--` or `--end-of-options`. Never `exec.Command("sh", "-c", ...)` with formatted input (`gosec` G204). | GSEC · TA |
| VUL-36 | go-vuln-code | For outbound URLs from input or stored data, require HTTPS and allowlisted hosts, enforce public-unicast destination checks inside `net.Dialer.Control` using `net/netip.Addr` (unmapping IPv4-mapped IPv6 and rejecting NAT64/CGNAT/reserved IANA ranges), and disable redirects (`http.ErrUseLastResponse`). | GSEC |
| VUL-37 | go-vuln-code | Compare secrets, MACs and tokens in constant time (`crypto/subtle.ConstantTimeCompare`, `hmac.Equal`), never with `==` or `bytes.Equal`. | GSEC |
| VUL-38 | go-vuln-code | Bound every decode of untrusted bytes before allocating: cap reads and decompression with `http.MaxBytesReader` and `io.LimitReader(r, max+1)`, cap slice/map/nesting limits, and never `make([]byte, declaredLen)` from untrusted input. | GSEC · ADP-03 |
| VUL-39 | go-vuln-code | Match literal input with `strings.Contains`/`strings.EqualFold`, or cap pattern and input size when compiling with Go's linear-time RE2 `regexp` package. Never pass untrusted patterns or input to third-party backtracking regex engines (`regexp2`, PCRE). | GSEC |
| VUL-40 | go-vuln-code | `unsafe` and unnecessary `cgo` are forbidden by default (`depguard`, `tools/checkrules`). In an existing codebase with `unsafe`, isolate it behind safe wrappers, document pointer invariants (`unsafe.Pointer` rules), and test under `go test -race` and `go vet -unsafeptr` (`checkptr`); replace with a safe API first. | GSEC · TA |
| VUL-41 | go-vuln-code | A leaked secret is revoked and rotated first, then removed from code. Rewriting git history is optional and never the fix because clones and caches retain old commits. | VP · SEC-12 |
| **Runtime evidence** | | | |
| VUL-42 | go-vuln-runtime-evidence | Investigations only read logs, traces and metrics. Never alter retention, sampling, alerts, configuration or data, and never replay a request against production. | VP |
| VUL-43 | go-vuln-runtime-evidence | Each query answers one question (reached, with attacker-controlled input, exploited) over a stated window and service, keeping query text, window, source and result count. | VP |
| VUL-44 | go-vuln-runtime-evidence | No hits proves nothing beyond the source's retention and coverage: record both, and open a unit to add observability for a blind path rather than claiming "not exploited". | VP |
| VUL-45 | go-vuln-runtime-evidence | Evidence holds IDs, counts and timestamps, never request bodies, tokens or personal data (SEC-14). | VP · SEC-14 |
| **Cases** | | | |
| VUL-46 | go-vuln-case | A finding needing a decision rather than a fix gets a case file (`docs/security/cases/C-NNNN.md`): question, options with risk, evidence and recommendation. A named person decides, and the case records who and when. | VP |
| VUL-47 | go-vuln-case | A risk acceptance names its owner, compensating controls with evidence and a policy-allowed `review_by` date. At that date the finding returns to triage and `check-ledger.sh` fails while overdue. | VP · TA |
| VUL-48 | go-vuln-case | A scope change (service out of scope, binary no longer shipped) is proved from the system (deploy config, network path, data flow), never asserted. | VP |
| VUL-49 | go-vuln-case | A false-positive dispute states the scanner's claim and evidence against it (`go.mod`, `go list -deps`, `govulncheck` output, affected version/symbol range) and links the upstream report. | VP |
| **Onboarding** | | | |
| VUL-50 | go-vuln-onboarding | Scan advisories (`govulncheck ./...` and `osv-scanner` when used) on every pull request and daily on the default branch. Run `check-ledger.sh` even after a failed advisory scan, and keep lint/ban/race checks in the general CI gate. | VP · SEC-19 · PRJ-08 |
| VUL-51 | go-vuln-onboarding | Build release binaries with embedded Go buildinfo intact (`-buildvcs=true`, no stripping of buildinfo) so `go version -m` and `govulncheck -mode binary` inspect what ships, or publish a CycloneDX/SPDX SBOM from the same `go.mod`/`go.sum`. | VP · GSEC |
| VUL-52 | go-vuln-onboarding | Maintain explicit vulnerability policy files (`osv-scanner.toml` and/or `docs/security/govulncheck-ignore.toml`) where every ignore is a structured table (`{ id, reason }` / `[[IgnoredVulns]]`) citing its `C-NNNN` or `U-NNNN`, paired with `gosec` and `GOSUMDB` verification. | VP · PRJ-05 · TA |
| VUL-53 | go-vuln-onboarding | `policy.md` lists every shipped artifact with its release command, builder host, `./cmd/<app>` path, `GOOS`/`GOARCH`, `CGO_ENABLED`, `-tags`, exposure class and environments, because exploitability and priority are judged per artifact. | VP |

## 14. go-api-design (API)

Owns service contracts at Go app boundaries. Handlers and persistence belong to `go-adapters`.

| ID | Rule | Source |
|---|---|---|
| API-01 | Select resource HTTP, typed RPC, a projection or async delivery per boundary. Express decisions in plain Go and isolate transport concerns in the app. | DDD · ADP-02 |
| API-02 | Start resource HTTP at Level 2. Use Level 3 when clients need to discover allowed actions or navigate results. | [Richardson Maturity Model](https://martinfowler.com/articles/richardsonMaturityModel.html) |
| API-03 | Derive templates, methods, typed ID expansion, discovery and registration from one route catalog. Include implicit HEAD in ServeMux tests. | [Go routing](https://go.dev/blog/routing-enhancements) · ADP-08 · ADP-09 |
| API-04 | Map lifecycle intents to subordinate resources under opaque aggregate IDs. | DOM-07 · DOM-20 · APP-18 |
| API-05 | Embed owned snapshots, refer to independent resources by ID and use summary projections for lists. | APP-04 · ADP-15 |
| API-06 | Filter actions by current role, ownership and state with exhaustive switches and fail-closed handling for unknown values. | DOM-08 · SEC-04 · SEC-06 |
| API-07 | Give actions stable relation identifiers, explicit methods and deterministic order. Test the generated targets against the real router. | [IANA relations](https://www.iana.org/assignments/link-relations/) · ADP-09 |
| API-08 | Keep links reachable and free of sensitive data. Prefer Link headers for navigation on lists and downloads. | [RFC 8288](https://www.rfc-editor.org/rfc/rfc8288.html) · SEC-14 |
| API-09 | Authorize first, scope validators to the selected representation, revalidate reads and guard conditional writes atomically. | [RFC 9110 §13](https://www.rfc-editor.org/rfc/rfc9110.html#section-13) · [RFC 6585 §3](https://www.rfc-editor.org/rfc/rfc6585.html#section-3) · APP-05 |
| API-10 | Persist a bounded caller- and target-scoped idempotency key with a fingerprint and outcome atomically. Reauthorize replay and document conflict and expiry. | [Safe retries](https://aws.amazon.com/builders-library/making-retries-safe-with-idempotent-APIs/) · conventions §6 |
| API-11 | Return 202 after durable acceptance with a scoped status resource and retry guidance. Define completion, failure and any push delivery. | [RFC 9110 §15.3.3](https://www.rfc-editor.org/rfc/rfc9110.html#section-15.3.3) · ADP-20 |
| API-12 | Bind opaque cursors to caller and query with a stable tie-breaker when keyset pagination is warranted. | [AIP-158](https://google.aip.dev/158) · APP-16 · ADP-14 |
| API-13 | Test the contract against actual Go routes and reconcile advertised and deployed surfaces per audience. | [OWASP API9](https://owasp.org/API-Security/editions/2023/en/0x11-t10/) · ADP-28 |
| API-14 | Test compatible additions with old clients and version breaking changes explicitly. | [AIP-180](https://google.aip.dev/180) |
| API-15 | Announce deprecation, successor and retirement separately and verify removal across every deployment. | [RFC 9745](https://www.rfc-editor.org/rfc/rfc9745.html) · [RFC 8594](https://www.rfc-editor.org/rfc/rfc8594.html) |
| API-16 | Bound total work and authorize items and fields on batch and flexible-query surfaces. Correlate results and specify atomicity. | [OWASP API1, API3, API4](https://owasp.org/API-Security/editions/2023/en/0x11-t10/) · ADP-03 |

## 15. go-ddd (DDD)

| ID | Rule | Source |
|---|---|---|
| DDD-01 | Discover each disputed term with a successful and rejected business example in the caller's language. | GODESIGN · ARC-05 |
| DDD-02 | Map the upstream authority, downstream translation, missing values and freshness before sharing a type. | GODESIGN · DOM-24 |
| DDD-03 | Prove a consistency boundary with conflicting commands and the invariant after either commits. | GODESIGN · DOM-13 |
| DDD-04 | Specify timeout, retry and late results across contexts. Distinguish a query, commitment and fact. | APP-14 · APP-20 · ARC-08 |
| DDD-05 | Check a boundary migration against producers, stored values, replay cases and consumers before retiring a translation. | GODESIGN · DOM-04 · API-14 |

## 16. go-hexagonal (HEX)

| ID | Rule | Source |
|---|---|---|
| HEX-01 | Trace calls and imports separately. Guard local core dependencies including sharedkernel, grouped contexts and infrastructure subpackages with `tools/checkrules`. | GODESIGN · GLAY · TA |
| HEX-02 | Trace each driver to an entry point and each effect to its consumer port and concrete wiring. | GODESIGN · APP-01 · APP-17 |
| HEX-03 | Track authority, scope, cancellation, transaction and resource ownership and errors at each crossing. | APP-06 · BP-14 · ADP-11 |
| HEX-04 | Apply the same behavioral contract to interchangeable implementations, including adverse paths. | GODESIGN · APP-15 · TC |
| HEX-05 | Characterize one operation, switch one writer at the composition root and verify parity before removing the old path. | GODESIGN · PLN-03 |

## 17. go-design-patterns (PAT)

| ID | Rule | Source |
|---|---|---|
| PAT-01 | Compare the actual variation and cost of a pattern with a direct Go implementation. | GOF · BP-21 |
| PAT-02 | Separate valid construction, optional settings and resource lifetime. | GOF · ADP-22 |
| PAT-03 | Pass a typed function for one varying algorithm. Select the policy outside the loop. | GOF · EG · BP-22 |
| PAT-04 | Translate with adapters and preserve behavior with decorators. Review promoted methods for policy bypass. | GOF · EG |
| PAT-05 | Verify middleware entry, refusal and unwind order, including short circuits. | GOF · SEC-04 |
| PAT-06 | Preserve closed lifecycles and durable delivery when selecting State, Command or Observer. | GOF · DOM-19 · DOM-20 · ADP-31 |

## 18. go-prd-writer (REQ)

| ID | Rule | Source |
|---|---|---|
| REQ-01 | Capture the actor, outcome, product constraints and unknowns of the Go brief before choosing implementation details. | ENG |
| REQ-02 | Preserve IDs and trace every story to a feature or an agreed deferral in both directions. | ENG |
| REQ-03 | Give stories observable acceptance criteria and consumed data integration criteria, including misuse and failure. | ENG · SEC-04 |
| REQ-04 | Generate dependency order, execution waves and diagram from one acyclic graph, serializing shared foundations (`scripts/waves.go`). | ENG |
| REQ-05 | Confirm scope, validate the eleven PRD sections and distinguish accepted questions from answers. | ENG |

## 19. go-system-design (SYS)

| ID | Rule | Source |
|---|---|---|
| SYS-01 | Base system decisions on the selected PRD and verified project constraints with explicit origins. | ENG · ARC-02 |
| SYS-02 | Assign each feature one owner and trace critical journeys through data authority, retries and failure. | ENG · DDD |
| SYS-03 | Connect trust boundaries to safe failure, detection and negative tests. | ENG · [OWASP authorization](https://cheatsheetseries.owasp.org/cheatsheets/Authorization_Cheat_Sheet.html) |
| SYS-04 | Map each quality requirement to a decision, measurable target and verification method or open question. | ENG · SRE · ARC-09 |
| SYS-05 | Supersede design decisions by ID and reconcile downstream graph, contract and test changes. | ENG · ARC-13 |

## 20. go-infrastructure-design (INF)

| ID | Rule | Source |
|---|---|---|
| INF-01 | Trace a Go workload to its durable effect, distinguishing deployed evidence from proposals. | ENG |
| INF-02 | Check peak resource use including overlap, backlog and failure against shared budgets. | ENG · SRE · PRF-01 |
| INF-03 | Require measured restoration and replay evidence before claiming a recovery objective. | ENG · SRE |
| INF-04 | Compare providers on the same workload and verify location, limits and price assumptions. | ENG |
| INF-05 | Map infrastructure ownership, preview and reversible migration steps, keeping live changes separately authorized. | ENG |

## 21. go-spec-writer (SPC)

| ID | Rule | Source |
|---|---|---|
| SPC-01 | Resolve the exact feature, current decisions and any existing spec or plan by stable ID. | ENG · ARC-13 |
| SPC-02 | Partition all criteria by agreed scope and verify each required provider capability in code. | ENG |
| SPC-03 | Agree on Go contracts before writing the feature pair and preserve existing work. | ENG · PLN-02 |
| SPC-04 | Map Included criteria and security decisions to named tests in the phase implementing them. | ENG · PLN-03 · BP-23 |
| SPC-05 | Batch only approved features from one wave and isolate conflicting work. | ENG · REQ-04 |

## 22. go-implement-feature (IMP)

| ID | Rule | Source |
|---|---|---|
| IMP-01 | Compare the current PRD, decisions, dependencies and test expectations with the agreed scope before editing. | ENG · SPC-02 |
| IMP-02 | Reconcile phase progress against history and pending work in the requested commit mode. | ENG · PLN-04 |
| IMP-03 | Validate each isolated phase with the Go gate and distinguish regressions, baseline failures and skipped checks. | ENG · PLN-03 · TA |
| IMP-04 | Preserve unrelated changes and limit commits and publication to the authorized verified range. | ENG |
| IMP-05 | Verify the final tree and report each Included criterion and required security check from executed evidence. | ENG · BP-25 |

## 23. go-github-workflow (GIT)

| ID | Rule | Source |
|---|---|---|
| GIT-01 | Scope a GitHub review to the verified upstream and record verified, missing and unknown evidence. Keep audits read-only. | GH |
| GIT-02 | Preserve existing templates and Go checks and stage changes on a topic branch with one publisher per event. | GH · PRJ-12 |
| GIT-03 | Isolate untrusted checks with read-only jobs, pinned actions and no secrets. Treat PR metadata as data. | GH |
| GIT-04 | Protect the actual default branch with PRs and observed check names bound to their apps, including merge queues. Preserve stricter review controls. | GH |
| GIT-05 | Separate tag creation authority from no-bypass update and deletion restrictions. Restrict publication credentials to the protected release environment. | GH |
| GIT-06 | Verify the exact tag object, reviewed commit, required signatures, ancestry and Go gates before building release artifacts. | GH · PRJ-12 |
| GIT-07 | Bind Go artifacts to a trusted builder and revision. Verify digests and assets before publishing an immutable release with isolated permissions. | GH · VUL-51 |
| GIT-08 | Reconcile publication and deployment separately after failures. Never move tags or rebuild a rollback target. | GH |
