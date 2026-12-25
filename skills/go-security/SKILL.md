---
name: go-security
description: Secures Go applications. Use when threat modeling a Go service, reviewing OWASP Web or API risks, or securing net/http auth, RBAC, ownership, Argon2id, JWTs, webhooks, secrets, slog, alerts, uploads, os.Root, CORS or CrossOriginProtection. Use go-github-workflow for CI/CD.
license: MIT
metadata:
  author: kenesparta
  version: "1.1.0"
---

# Go application security

Owns the security-specific components of a Go service: auth middleware and permission matrix, login, tokens, credentials, secrets, `slog` redaction, files, CORS and cookies, mostly in `internal/api/*` and `internal/accounts/*`. Rules that protect code written elsewhere (owner-scoped ports, conditional updates, DTO caps) live in the skill that owns that code, and the review checklist cites them. Precedence: the shared conventions, then this skill, then `go-best-practices`; in an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## Where things go

| Piece | Lives in |
|---|---|
| `Actor`, `Role`, `Staff` (built only by `NewStaff`), `UserID` | the only BC while there is one; `internal/sharedkernel` once a second BC needs them |
| `PlainPassword`, `PasswordHash`, `CheckNewPassword`, `UserStatus`, `User.GrantRole` | `internal/accounts/domain` |
| `PasswordHasher` and `UserRepository` ports; `RegisterUser`, `LogIn`, `ChangePassword`, `GrantRole` | `internal/accounts/application` |
| `Permission`, `Allowed`, `TokenKeys`, `IssuedToken`, `Argon2Hasher`, `LoginLimiter`, `RevokedTokens`, `ConfiguredOrigin` | `internal/api/auth` |
| `NewRouter`, `protect`, `Authenticator`, `ActorFromContext`, login, session and logout handlers | `internal/api/httpapi` |
| `InvoiceStore`, `WriteAtomic`; `PgUserRepository`, `PgRevokedTokens`; `Config`, `Build` | `internal/api/storage`, `internal/api/pgstore`, `internal/api/config.go`, `internal/api/startup.go` |

## Rules

### Access control
- **SEC-01** Authenticate every route except a short, explicit list of public routes. A new route is protected unless explicitly listed as public. [→ details](references/access-control.md#sec-01-authenticate-everything-except-an-explicit-public-list)
- **SEC-02** Authorization fails closed: if the resource, action or HTTP method cannot be classified, deny. Only the route's permission wrapper installs the `Actor` in request context, so an unprotected route cannot serve. [→ details](references/access-control.md#sec-02-authorization-fails-closed)
- **SEC-03** Declare the authorization policy on the route or mux group where it is registered; never re-parse `r.URL.RawPath` or `r.RequestURI` in middleware. Percent-encoding and path cleaning bypass raw string matches. [→ details](references/access-control.md#sec-03-declare-the-policy-where-the-route-is-registered)
- **SEC-04** Use two layers: RBAC (role × action × resource kind) at the route, and ownership in the use case and query filter (APP-06, ADP-11). Random UUIDs are not access control. [→ details](references/access-control.md#sec-04-two-layers-rbac-at-the-route-ownership-in-the-use-case-and-query)
- **SEC-05** For an owner-role caller, take identity from the verified token and ignore client-supplied owner IDs; ordinary request DTOs omit `id`, owner and role, and only the dedicated role request carries the requested role. Reject ambiguous parameter combinations with 400. [→ details](references/access-control.md#sec-05-the-callers-identity-comes-from-the-token)
- **SEC-06** Keep the permission matrix small, keyed by typed constants, embedded in code and fully tested with an exhaustive `switch` (`exhaustive`). A new role or permission fails linting until every pair is decided. [→ details](references/access-control.md#sec-06-a-small-typed-permission-matrix-fully-tested)
- **SEC-21** Require a dedicated role-assignment permission and check caller, current target role and requested role against an explicit delegation policy. Otherwise "update user" becomes "become admin". [→ details](references/access-control.md#sec-21-check-role-delegation)
- **SEC-22** Read role and active status from the store on each request (cached for seconds at most); a role claim in a JWT is never authority on its own. Demoting or disabling a user takes effect immediately. [→ details](references/access-control.md#sec-22-role-and-status-come-from-the-store-on-every-request)

### Credentials
- **SEC-07** Hash passwords with Argon2id (`golang.org/x/crypto/argon2`, `IDKey`, `crypto/rand` salt) or bcrypt (cost ≥ 10 only when migrating an existing store), honoring context cancellation and concurrency bounds. Enforce NIST SP 800-63B length-based policy in runes on the server before hashing. [→ details](references/credentials.md#sec-07-argon2id-with-bounded-concurrency-and-a-length-based-policy)
- **SEC-08** Never derive a credential from identifiers or personal data; generate random one-time credentials with `crypto/rand` (`gosec` G404) and force rotation. Anyone who knows the person can guess a derived credential. [→ details](references/credentials.md#sec-08-never-derive-a-credential-from-personal-data)
- **SEC-09** Prevent account enumeration on login and recovery with uniform replies and comparable work. Verify a dummy hash for unknown logins and return 500 on hasher error. Require equivalent factors across login paths and charge each attempt in a batch against bounded IP and account limits (429). [→ details](references/credentials.md#sec-09-login-fails-the-same-way-after-the-same-work)
- **SEC-10** JWT verification pins allowed algorithms (`jwt.WithValidMethods`), requires `exp` and `sub` (plus `iss`/`aud` across services), builds keys once and rejects short secrets (<32 random bytes) or sample placeholders at startup. [→ details](references/credentials.md#sec-10-verify-tokens-strictly-with-keys-built-once)
- **SEC-11** Logout revokes server-side via a `jti` store on the verification path that fails closed and retains revocations throughout the token acceptance window; otherwise document that logout is client-side only. [→ details](references/credentials.md#sec-11-logout-revokes-server-side)
- **SEC-20** Changing a credential re-verifies the current credential first. A stolen session must not suffice to take over the account. [→ details](references/credentials.md#sec-20-changing-a-credential-re-verifies-the-current-one)

### Secrets and data
- **SEC-12** Secrets come only from environment variables or a secret store, never committed files (`tools/checkrules`, `gosec` G101, gitleaks). Git history is permanent and widely copied. [→ details](references/secrets.md#sec-12-secrets-come-only-from-the-environment-or-a-secret-store)
- **SEC-13** Every type holding or borrowing a secret implements redacting `String()`, `GoString()` and `slog.LogValuer` (`LogValue()`) (`tools/checkrules`). Entities containing secrets wrap them in such types. [→ details](references/secrets.md#sec-13-redacting-string-gostring-and-logvalue-on-every-secret-type)
- **SEC-14** No PII or secrets in `slog` logs, stdout or parser errors: log subject IDs, expose only a safe category and byte offset/line when decoding secret-bearing files (discarding raw text and wrapped causes), and never log raw untrusted newlines or control characters. [→ details](references/secrets.md#sec-14-no-pii-or-secrets-in-logs-or-parser-errors)
- **SEC-15** Response DTOs never carry secrets; show restricted fields only to authorized roles via audience-specific DTOs, and expose no existence oracles. [→ details](references/secrets.md#sec-15-responses-carry-no-secrets-and-expose-no-oracles)
- **SEC-27** Minimize sensitive copies, separate key access from storage access and verify retention limits for caches, exports and backups. [→ details](references/data-and-events.md#sec-27-trace-sensitive-copies)
- **SEC-29** Test that redacted security events trigger a timely alert to the designated responder. Request logs alone can hide repeated denials. [→ details](references/data-and-events.md#sec-29-verify-alert-delivery)

### Surface
- **SEC-16** Validate uploads: MIME allowlist, bounded size (`http.MaxBytesReader` and `io.LimitReader`), and magic-byte sniffing (`http.DetectContentType` and header checks). Filename and `Content-Type` are attacker-controlled. [→ details](references/surface.md#sec-16-validate-uploads)
- **SEC-17** CORS starts at deny-all and allows only exact parsed origins from config (scheme, host and effective port). Wildcards or prefix matches open the API to cross-origin abuse. [→ details](references/surface.md#sec-17-cors-starts-at-deny-all)
- **SEC-18** The app uses a least-privilege DB user, dev services bind `127.0.0.1`, and agent tooling with DB access uses a read-only role and pinned packages. [→ details](references/surface.md#sec-18-least-privilege-for-the-database-and-dev-services)
- **SEC-19** Run `govulncheck` and `gosec` in CI, commit `go.sum`, keep `GOSUMDB` on, reject unreviewed replacements and track advisories. On credible compromise stop affected builds and releases. Compare selected modules with reachable packages, investigate prior builds, remove or restore the dependency from a verified source and rescan. [→ details](references/surface.md#sec-19-supply-chain)
- **SEC-23** Store files under server-generated typed IDs inside an `os.Root` (`os.OpenRoot`) so `..`, separators and symlinks cannot escape (`filepath.Join` does not confine traversal; `forbidigo`). Cap reads with `io.LimitReader(r, max+1)`, replace state/secret files atomically via a same-dir `0o600` temp file (`0o700` dir), and keep downloads authenticated and owner-scoped. [→ details](references/surface.md#sec-23-files-live-under-server-generated-ids-inside-osroot)
- **SEC-24** *Only when the API sets cookies:* auth cookies are `HttpOnly; Secure; SameSite=Lax` (or `Strict`), protected with `http.NewCrossOriginProtection()`, set by the server and revoked on logout. [→ details](references/surface.md#sec-24-auth-cookies-are-httponly-secure-and-samesite)

### Only when needed
- **SEC-25** *Only with OAuth:* keep `state` and PKCE verifier in `HttpOnly; Secure` cookies checked on callback; expire both cookies on consumed callbacks even on failure. Link an OAuth identity to an existing account only after proving control, never by email match alone. [→ details](references/oauth.md#sec-25-state-in-an-httponly-cookie-link-only-after-proof-of-control)
- **SEC-26** *Only when needed:* audit records are append-only, written in the same transaction as the change (never after the response), include rejected authorization attempts, and name subjects by ID, not PII. [→ details](references/audit.md#sec-26-append-only-in-the-same-transaction-subjects-by-id)
- **SEC-28** Authenticate signed webhook deliveries over bounded original bytes. Check signed freshness where supported and sender authority before dispatch. Deduplicate effects across retries and restarts. [→ details](references/data-and-events.md#sec-28-authenticate-webhook-deliveries)

### Threat modeling
- **SEC-30** For a threat review, trace each trust boundary to the asset and caller, abuse case, enforcing control, negative test and residual risk. Separate missing evidence from confirmed failures. [→ details](references/checklist.md#sec-30-threat-model)

## Review checklist

The eight guardrails; any violation blocks a merge:
- deny-by-default authorization (SEC-02) · ownership on writes and owned reads (APP-06, ADP-11)
- no panics or unchecked errors on input paths (BP-02) · no PII or secrets in logs (SEC-14)
- bounded CPU-heavy work honoring context and no mutex held across I/O (BP-11, BP-12, SEC-07) · invariants enforced by Postgres (ADP-12, ADP-11)
- green Go gate (`gofmt`, `go vet`, `golangci-lint`, `checkrules`, `go test -race`: PRJ-12) · committed `go.sum` with `GOSUMDB` and `-mod=readonly` (PRJ-04, SEC-19)

Also check: clients send intents (APP-18), staff commands carry `Staff` (APP-19), DTO caps and `http.MaxBytesReader` (ADP-03), status mapping and 404 for non-owners (ADP-05), insert-only creation (ADP-13), bound SQL (ADP-14), safe full-text search (ADP-30), value-free validation errors (DOM-15), and the vulnerability classes owned by `go-vuln-code`: no shell (VUL-35), checked outbound URLs via `net.Dialer.Control` (VUL-36), constant-time comparison (VUL-37), bounded decoding (VUL-38), linear-time regexes (VUL-39) and `unsafe` isolation (VUL-40). Send existing scanner or pentest findings to `go-vuln-code`, and dependency advisories to `go-vuln-program`. Full procedure in [checklist.md](references/checklist.md).

## References

- [access-control.md](references/access-control.md): read when adding routes, auth middleware, permissions, ownership checks or role management.
- [credentials.md](references/credentials.md): read when implementing registration, login, password changes, JWTs or logout.
- [secrets.md](references/secrets.md): read when handling configuration secrets, `String`/`GoString`/`LogValue` redaction, `slog` logging or response DTOs.
- [surface.md](references/surface.md): read when accepting uploads, serving files with `os.Root`, configuring CORS or cookies, setting DB roles and dev services, or reviewing supply chain.
- [oauth.md](references/oauth.md): read when adding sign-in with an external OAuth provider.
- [audit.md](references/audit.md): read when a requirement asks for an append-only audit trail.
- [data-and-events.md](references/data-and-events.md) covers retention, signed carrier webhooks and alerts.
- [checklist.md](references/checklist.md) covers threat modeling and security review of a diff or service, including [OWASP Web and API risk tables](references/checklist.md#owasp-review).
