# Security review checklist

For reviewing a diff, package or full Go service. Follow each cited rule in the skill that owns that layer. Use `go-vuln-code` for reported code findings and `go-vuln-program` for advisory triage.

Contents:

- [How to review](#how-to-review)
- [SEC-30 Threat model](#sec-30-threat-model)
- [OWASP review](#owasp-review)
- [The eight guardrails](#the-eight-guardrails)
- [Access control](#access-control)
- [Credentials and tokens](#credentials-and-tokens)
- [Input, output and data](#input-output-and-data)
- [Persistence](#persistence)
- [Runtime and supply chain](#runtime-and-supply-chain)

## How to review

1. List every entry point touched: HTTP routes, queue consumers, CLI commands, Wails bound services, scheduled jobs.
2. Trace each request from HTTP/IPC decode to SQL/file I/O and back: who is the caller, what proves their role and status, which owner filter runs, what reaches `slog`, and what goes in the response DTO.
3. Walk every applicable section below by reading the actual code—never infer safety from function names.
4. Report the caller, operation, observed failure, impact, rule ID, `file:line` or configuration evidence, fix and regression test. Prioritize by exposure and impact. Separate unanswered questions.

## SEC-30 Threat model

Identify the assets, entry points, actors, trust boundaries and assumptions for the requested scope. Walk each data flow, including workers, operator endpoints, third parties and failure paths. Record one row per plausible abuse case with the enforcing Go package, evidence or proposed negative test, remaining exposure and owner. Revisit assumptions when the system changes. Design intent alone leaves enforcement unverified.

**Bad** The orders service uses JWTs and passed `govulncheck`, so cache access is marked safe.

**Good** Customer A warms the order cache. Customer B asks for that order. Trace caller identity from the protected handler through `OrderQueries.FindView` and the cache key. Use `httptest` with both callers to verify B receives 404 even on a warm cache. The edge cache remains unverified until its effective configuration and isolation test are available.

## OWASP review

Use the requested list and edition. The mappings below cover Web 2025 and API 2023. Record scope, edition and outcome for each category. Mark **checked** with evidence, **finding** with the occurrence, **unverified** with the missing evidence, or **inapplicable** with a reason. Track uncovered paths even when a related test passes. An owner-filter defect can carry both `A01:2025` and `API1:2023` in one occurrence (VUL-05). Keep the labels in ledger notes. ASVS verification needs separate evidence per agreed requirement, level and edition.

### Web applications

| ID | Evidence in a Go service | Rules |
|---|---|---|
| A01 | Owner filtering applies on reads and writes. Unknown operations and disallowed outbound destinations fail closed. | SEC-02, SEC-04, APP-06, VUL-36 |
| A02 | Production config limits origins, database grants, diagnostics and debug routes such as pprof. | ADP-24, SEC-17, SEC-18 |
| A03 | Compare the deployed Go toolchain and modules to reviewed inputs, including replacements and transitive packages. | SEC-19, VUL-51 |
| A04 | Inspect credential storage, verified transport and separate key grants for data and backups. | SEC-07, SEC-12, SEC-27 |
| A05 | Verify SQL bindings, command arguments and escaping of untrusted rendered text. | ADP-14, ADP-30, VUL-35, UI-15 |
| A06 | Exercise illegal transitions and concurrent claims on a business limit. | SEC-30, APP-21, DOM-21 |
| A07 | Verify recovery, sign-in, logout and revocation across clients. | SEC-09, SEC-10, SEC-11 |
| A08 | Validate update and callback provenance. Replays produce no second effect. | DSK-13, SEC-28, APP-20 |
| A09 | Check redaction and test alert delivery and lost telemetry. | SEC-14, SEC-29 |
| A10 | Policy store failure denies access. Interrupted writes leave no partial outbox or early acknowledgment. | SEC-02, APP-14, ADP-31 |

### APIs

| ID | Evidence in a Go service | Rules |
|---|---|---|
| API1 | Check each nested or batched ID, cached result and conditional response for owner isolation. | APP-06, ADP-11, PRF-08, API-09 |
| API2 | Confirm equivalent authentication and per-attempt limits across clients, batches and recovery. | SEC-09, SEC-22 |
| API3 | Compare writable request fields and returned properties for each audience, including sparse projections. | SEC-05, SEC-15, APP-18, API-16 |
| API4 | Bound total wire and expanded bytes, query fan-out, goroutines and paid work per call. | ADP-03, BP-13, VUL-38, API-16 |
| API5 | Exercise staff-only actions as a customer across methods and endpoint versions. | SEC-03, SEC-06, APP-19 |
| API6 | Check repeated valid requests across replicas against the same atomic business limit, including fresh request keys. | APP-21, API-10 |
| API7 | Inspect outbound dialing and redirects in the actual shared HTTP client. | VUL-36, ADP-27 |
| API8 | Check effective TLS, allowed origins and methods, media types and error bodies at each hop. | SEC-17, SEC-27, ADP-05, ADP-06 |
| API9 | Reconcile deployed hosts and mux registrations with the catalog, including legacy, test and retired endpoints. | API-13, API-15, ADP-08, SEC-01 |
| API10 | Verify partner response size, type and relation to the request before trusting returned IDs or prices. | APP-13, ADP-27, VUL-38 |

Use `go-github-workflow` for CI/CD evidence, `go-infrastructure-design` for deployed boundaries and `go-api-design` for contract inventory.

## The eight guardrails

Any violation blocks a merge.

- [ ] Authorization is deny-by-default: an unclassified route, method or caller is denied (SEC-02).
- [ ] Every write and owned read is scoped by owner in the use case and SQL (APP-06, ADP-11).
- [ ] No panics, ignored errors or unchecked slice/map indexing on input paths (BP-02).
- [ ] No PII or secrets in `slog` logs, stdout or parser errors (SEC-14).
- [ ] CPU-heavy work (Argon2id hashing) bounds concurrency and honors `ctx`, and no `sync.Mutex` is held across I/O (BP-11, BP-12, SEC-07).
- [ ] Business invariants are enforced in Postgres: unique constraints and conditional `WHERE ... AND revision = $3` updates (ADP-12, ADP-11).
- [ ] The Go gate is green: `gofmt -l`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...` (PRJ-12).
- [ ] `go.sum` is committed, verified by `GOSUMDB`, and built with `-mod=readonly` in CI (PRJ-04, SEC-19).

## Access control

- [ ] Public routes are a short explicit list; every other route goes through `protect` (SEC-01).
- [ ] Every protected route declares its `auth.Permission` where registered on `http.ServeMux`; no middleware parses `r.URL.RawPath` or `r.RequestURI` (SEC-03).
- [ ] Handlers obtain the caller only via `ActorFromContext`, populated solely by `protect` (SEC-02).
- [ ] Ownership is checked below the route; `FindByIDUnscoped` appears only in staff or message-driven use cases (SEC-04).
- [ ] Ordinary request DTOs omit `id`, owner and role (`DisallowUnknownFields()` rejects smuggled fields); owner identity comes from the verified token (SEC-05, APP-18).
- [ ] Staff-only commands require `sharedkernel.Staff` built via `NewStaff` and reject zero values (APP-19).
- [ ] The permission matrix uses typed constants, exhaustive `switch` (`exhaustive`), and full pair-by-pair tests (SEC-06).
- [ ] Role changes require `PermRoleGrant` and check caller, current target role and requested role in `User.GrantRole` (SEC-21).
- [ ] Role and `UserActive` status are read from the store on each request; JWT role claims are never trusted (SEC-22).
- [ ] A non-owner receives 404, not 403 (ADP-05).

## Credentials and tokens

- [ ] Argon2id (`golang.org/x/crypto/argon2`) bounds concurrency and honors `ctx`; length-based rune policy (`CheckNewPassword`) runs on server before hashing, never on login (SEC-07).
- [ ] No credential is derived from personal data; one-time credentials use `crypto/rand` (`gosec` G404) and force rotation (SEC-08).
- [ ] Login returns identical `user.invalid_credentials` (401) after verifying a real dummy hash with `crypto/subtle.ConstantTimeCompare` for unknown users; bounded rate limits per IP and account run before hashing (429); hasher errors return 500 (SEC-09).
- [ ] Recovery does comparable work for unknown users. Each batched attempt consumes its own limit and every client enforces equivalent factors (SEC-09).
- [ ] JWT verification pins HS256 (`jwt.WithValidMethods`), requires `exp`/`sub`/`jti`/`iss`/`aud`, builds keys once, and refuses `<32`-byte or placeholder secrets at startup (SEC-10).
- [ ] Logout revokes `jti` server-side through the full acceptance window with fail-closed checks, or docs state client-side-only logout (SEC-11).
- [ ] Changing a credential re-verifies the current credential before hashing the new one (SEC-20).
- [ ] Auth cookies (if any) are `HttpOnly; Secure; SameSite=Lax` or `Strict`, protected by `http.NewCrossOriginProtection()`, and revoked + expired at matching path on logout (SEC-24).
- [ ] OAuth (if any) validates `state` cookie in constant time, handles denials without `code`, expires both cookies on consumed callbacks even on error, uses PKCE, and links only by `(provider, subject)`, never email (SEC-25).

## Input, output and data

- [ ] Every string and slice in request DTOs is capped; `http.MaxBytesReader` and `DisallowUnknownFields()` apply to every JSON body (ADP-03).
- [ ] Clients send intents; no use case saves client-supplied aggregate state (APP-18).
- [ ] Uploads check size cap (`http.MaxBytesReader` + `io.LimitReader`), MIME allowlist, and magic bytes (`http.DetectContentType` + header prefix) (SEC-16).
- [ ] Stored files use server-generated typed IDs inside `os.OpenRoot` (`os.Root`), bounded reads (`io.LimitReader(f, max+1)`), atomic `0o600` temp replacement in `0o700` dirs, and authenticated owner-scoped downloads (SEC-23).
- [ ] Response DTOs are projected field by field with separate audience DTOs, zero secrets, and no existence oracles (SEC-15).
- [ ] Secret-holding types implement redacting `String()`, `GoString()` and `LogValue()` (`tools/checkrules`) (SEC-13).
- [ ] Secrets arrive only from environment variables or secret stores; none in committed files or examples (`tools/checkrules`, `gosec` G101) (SEC-12).
- [ ] `ValidationError` holds static `Field` and `Reason` codes only, never the rejected value (DOM-15).
- [ ] 5xx bodies are generic RFC 9457 problems; internal causes are logged once with `slog` (ADP-05).
- [ ] CORS denies by default and allows only exact canonical configured origins (`ConfiguredOrigin`) (SEC-17).
- [ ] Verify encryption, key separation and expiry for exports, caches and backups (SEC-27).
- [ ] Authenticate signed webhook bytes, freshness and scope before dispatch. Replay a delivery through a different replica (SEC-28).

## Persistence

- [ ] SQL binds parameters (`$1`, verified by `sqlc`); sort columns and identifiers come from closed enum switches (`gosec` G201/G202) (ADP-14).
- [ ] User text never reaches `to_tsquery` (`tools/checkrules`); `LIKE` metacharacters are escaped (ADP-30).
- [ ] Creation is insert-only with app-generated IDs; no client-reachable upsert (ADP-13).
- [ ] Updates filter by ID, owner and `revision` and check `RowsAffected() == 0` (ADP-11).
- [ ] Each service uses a least-privilege Postgres role; append-only tables have no `UPDATE`/`DELETE` grant (SEC-18).
- [ ] Audit rows (when required) commit in the change's `pgx.Tx` and record refusals with subject IDs only (SEC-26).

## Runtime and supply chain

- [ ] Test redaction and delivery of alerts to a controlled receiver, including a telemetry outage (SEC-29).

- [ ] `govulncheck ./...` and `gosec` run in CI; `go.sum` is committed and verified by `GOSUMDB`; no unreviewed `replace` forks (SEC-19).
- [ ] Advisories are scanned on PRs and daily, and every ignore maps to a ledger row (`go-vuln-onboarding`, `go-vuln-ledger`, VUL-50, VUL-07).
- [ ] External commands run without a shell via `exec.CommandContext` with untrusted args after `--` or `--end-of-options` (`gosec` G204, VUL-35).
- [ ] Outbound requests to dynamic URLs require HTTPS, allowlisted hosts, `net.Dialer.Control` public-unicast checks via `net/netip.Addr`, and disabled redirects (VUL-36).
- [ ] Secrets, MACs and tokens compare with `crypto/subtle.ConstantTimeCompare` or `hmac.Equal` (VUL-37).
- [ ] Untrusted decodes bound bytes (`io.LimitReader(r, max+1)`), counts and nesting before allocating (VUL-38).
- [ ] Untrusted input uses literal string matching or Go's linear-time `regexp` with bounded pattern/input size, never backtracking engines (VUL-39).
- [ ] `unsafe` is banned by default (`depguard`, `tools/checkrules`); existing uses are isolated and tested with `-race` and `go vet -unsafeptr` (VUL-40).
- [ ] Dev services bind `127.0.0.1`; agent DB tooling uses a read-only role and pinned packages (SEC-18).
