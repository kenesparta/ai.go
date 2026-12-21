# Security review checklist

For reviewing a diff, package or full Go service. Each item cites the rule it checks; rules outside `SEC-` live in the skill owning that layer (`go-best-practices`, `go-domain`, `go-application`, `go-adapters`, `go-project`, `go-vuln-code`, `go-vuln-ledger`, `go-vuln-onboarding`).

Contents:

- [How to review](#how-to-review)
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
4. Report each finding with its rule ID, `file:line`, a concrete exploit or failure scenario ("customer A downloads customer B's invoice via `GET /invoices/<B's id>`"), and the fix. Order by severity: authz and credential flaws first.
5. An issue without a concrete failure scenario is a question, not a finding.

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

## Persistence

- [ ] SQL binds parameters (`$1`, verified by `sqlc`); sort columns and identifiers come from closed enum switches (`gosec` G201/G202) (ADP-14).
- [ ] User text never reaches `to_tsquery` (`tools/checkrules`); `LIKE` metacharacters are escaped (ADP-30).
- [ ] Creation is insert-only with app-generated IDs; no client-reachable upsert (ADP-13).
- [ ] Updates filter by ID, owner and `revision` and check `RowsAffected() == 0` (ADP-11).
- [ ] Each service uses a least-privilege Postgres role; append-only tables have no `UPDATE`/`DELETE` grant (SEC-18).
- [ ] Audit rows (when required) commit in the change's `pgx.Tx` and record refusals with subject IDs only (SEC-26).

## Runtime and supply chain

- [ ] `govulncheck ./...` and `gosec` run in CI; `go.sum` is committed and verified by `GOSUMDB`; no unreviewed `replace` forks (SEC-19).
- [ ] Advisories are scanned on PRs and daily, and every ignore maps to a ledger row (`go-vuln-onboarding`, `go-vuln-ledger`, VUL-50, VUL-07).
- [ ] External commands run without a shell via `exec.CommandContext` with untrusted args after `--` or `--end-of-options` (`gosec` G204, VUL-35).
- [ ] Outbound requests to dynamic URLs require HTTPS, allowlisted hosts, `net.Dialer.Control` public-unicast checks via `net/netip.Addr`, and disabled redirects (VUL-36).
- [ ] Secrets, MACs and tokens compare with `crypto/subtle.ConstantTimeCompare` or `hmac.Equal` (VUL-37).
- [ ] Untrusted decodes bound bytes (`io.LimitReader(r, max+1)`), counts and nesting before allocating (VUL-38).
- [ ] Untrusted input uses literal string matching or Go's linear-time `regexp` with bounded pattern/input size, never backtracking engines (VUL-39).
- [ ] `unsafe` is banned by default (`depguard`, `tools/checkrules`); existing uses are isolated and tested with `-race` and `go vet -unsafeptr` (VUL-40).
- [ ] Dev services bind `127.0.0.1`; agent DB tooling uses a read-only role and pinned packages (SEC-18).
