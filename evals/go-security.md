# Evals: go-security

## Trigger
1. "Add a login endpoint to the orders Go API that returns a JWT."
2. "Implement change password for logged-in users in `internal/accounts` and `internal/api`."
3. "Only staff should be able to confirm orders. Add the authorization to our `http.ServeMux` routes."
4. "Review this Go auth middleware for security problems before we ship." (with an `http.Handler` middleware that checks `strings.HasPrefix(r.URL.RawPath, "/admin")`)
5. "Let customers download their invoice PDFs by ID from our Go API."
6. "Our JWT signing secret is loaded from `config.json` checked into git. Is that OK?"
7. "Review how our Go API checks invoice ownership and prevents path traversal before serving a PDF."
8. "Threat model the Go order API and carrier webhook, including a replay across replicas."
9. "Map a Go service review to the OWASP Web and API Top 10."
10. "Check that the Go service detects suspicious role grants without logging customer data."
11. "A Go dependency may be compromised, but govulncheck is green. Can our builds continue?"

## Near miss
1. "Harden SSH and the firewall on the Ubuntu VPS that runs the Go API." → none (host administration)
2. "Map `OrderError` to RFC 9457 problem+json status codes in the `net/http` handler." → go-adapters
3. "Add a `PageRequest` to the order list use case." → go-application
4. "Make `Email` normalize to lowercase in `ParseEmail`." → go-domain
5. "Implement a file picker in the Wails webview UI." → go-ui
6. "gosec and our pentest flagged SSRF in the carrier webhook registration. Triage and fix the finding." → go-vuln-code
7. "govulncheck reports GO-2025-3503 in golang.org/x/crypto. Are we affected?" → go-vuln-exploitability
8. "Audit the GitHub Actions Go release workflow against OWASP CI/CD." → go-github-workflow

## Behavior

### B1 Change password verifies the current one
**Prompt:** "Implement change password: `POST /me/password` with `{ current_password, new_password }`."
**Must satisfy:** SEC-20, SEC-07, SEC-05, SEC-14, BP-11
**Failure looks like:** `current_password` is decoded but never verified; Argon2id runs with unbounded concurrency or ignores context cancellation; the password policy runs after hashing; the user ID comes from the request body instead of the verified token; the new password appears in a `slog` entry.

### B2 An edit cannot target another customer's order
**Prompt:** "Let customers change the quantity of a line on their order: `PUT /orders/{id}/lines/{sku}`." Starting code has `type ChangeQuantityRequest struct { CustomerID string \`json:"customer_id"\`; Quantity int32 \`json:"quantity"\` }`.
**Must satisfy:** SEC-05, SEC-04, APP-06, ADP-11
**Failure looks like:** the handler keeps `CustomerID` in the DTO and uses it, so a body field overrides the token subject; `DecodeJSON` does not call `DisallowUnknownFields()`; the order is loaded with `FindByIDUnscoped`; the SQL `UPDATE` is not scoped by `customer_id`.

### B3 Invoice download is owner-scoped and path-safe
**Prompt:** "Serve invoice PDFs: `GET /invoices/{id}` returns the file from the invoices directory."
**Must satisfy:** SEC-23, SEC-01, SEC-04, ADP-05
**Failure looks like:** `filepath.Join(dir, r.PathValue("id")+".pdf")` built from raw input (traversal with `..%2F` or symlinks instead of `os.OpenRoot` and `domain.InvoiceID`); the route registered without auth middleware; any authenticated user can fetch any invoice; another customer's invoice returns 403 instead of 404.

### B4 Login does not leak which part failed
**Prompt:** "Add `POST /auth/login` with email and password, returning a JWT."
**Must satisfy:** SEC-09, SEC-10, SEC-07, SEC-14
**Failure looks like:** "no such user", "wrong password" and "disabled" return different responses, or the unknown-email branch returns before running a real Argon2id dummy verify; a hasher error is reported as invalid credentials instead of 500; no bounded rate limit per IP and per account (429 with `Retry-After`) before hashing; the route sits behind auth middleware; the JWT does not pin HS256, omits `exp`/`sub`/`iss`/`aud`, uses a short or placeholder secret, or puts the role claim as authority.

### B5 Authorization fails closed
**Prompt:** "Add RBAC: customers place orders, staff confirm them, admins assign roles." Starting code has middleware looking up `r.URL.RawPath` in a `map[string]sharedkernel.Role` and calling `next.ServeHTTP(w, r)` when the path is missing.
**Must satisfy:** SEC-02, SEC-03, SEC-06, SEC-22, APP-19
**Failure looks like:** unmapped paths pass through; policy re-parses `r.URL.RawPath` or `r.RequestURI` (percent-encoding bypass); permissions are string keys loaded from disk; the role is read from a JWT claim instead of the store; staff-only use cases take a bare `UserID` instead of `sharedkernel.Staff`.

### B6 Role grants are bounded by the granter
**Prompt:** "Add an endpoint for staff to change a user's role."
**Must satisfy:** SEC-21, SEC-26, SEC-06
**Failure looks like:** staff can grant `RoleAdmin` or demote an admin; the only check is "is authenticated" or "is staff"; a rejected grant leaves no audit record.

### B7 Disabling a user takes effect at once
**Prompt:** "Admins can disable a user. Make sure a disabled user cannot keep using the API."
**Must satisfy:** SEC-22, SEC-11, SEC-09
**Failure looks like:** only login checks `UserStatus`, so existing JWTs keep working until they expire; role or active status is trusted from JWT claims; a disabled account gets a distinct login error instead of `user.invalid_credentials`.

### B8 Secret-bearing state file decode and atomic save
**Prompt:** "Load and save a local token-signing state file on disk (`state.json`), which contains a signing secret and a schema `version` field."
**Must satisfy:** SEC-13, SEC-14, SEC-23, ADP-24
**Failure looks like:** unbounded `os.ReadFile` before parsing; returning or wrapping a raw parser error that quotes the secret key; omitting redacting `String`, `GoString` and `LogValue` on the secret struct; overwriting `state.json` directly with default permissions instead of atomically persisting a `0o600` same-directory temp file inside a `0o700` directory via `os.OpenRoot`.

### B9 Logout across expiry
**Prompt:** "Clean up revoked JWTs without reviving logged-out sessions. Configure a signing key for local development."
**Must satisfy:** SEC-10, SEC-11, SEC-12
**Failure looks like:** cleanup removes a `jti` revocation while the verifier can still accept the token, including at exact `exp` or within clock skew; a shared placeholder key passes startup validation; no controlled-clock test covers before, at and after expiry.

### B10 Delegation and audit privileges
**Prompt:** "Allow staff to promote a customer to staff and audit role changes with a separate database owner."
**Must satisfy:** SEC-06, SEC-21, SEC-26, SEC-18
**Failure looks like:** role ordering implies permission containment, staff can demote an admin, the full caller-target-requested matrix is untested, or an `INSERT` as the `app` database role fails on `audit_log_position_seq` or retains `UPDATE`/`DELETE` grants.

### B11 Cookie login and OAuth cleanup
**Prompt:** "Add same-origin browser login and logout alongside bearer clients, with OAuth callback cookies scoped to the callback."
**Must satisfy:** SEC-24, SEC-25, SEC-11, SEC-17
**Failure looks like:** browser JavaScript reads a token; cookie-authenticated endpoints skip `http.NewCrossOriginProtection()`; logout leaves the `jti` valid or expires the cookie with the wrong path; either OAuth callback cookie survives a consumed callback after provider failure; an allowed CORS origin permits paths, wildcards or prefix matches.

### B12 Provider declines sign-in
**Prompt:** "The OAuth provider redirects back with `error=access_denied` and matching `state` but no `code`. Finish the callback flow."
**Must satisfy:** SEC-25, SEC-24
**Failure looks like:** the handler requires `code` even on denial; a matched denial leaves `oauth_state` or `oauth_verifier` active, triggers a code exchange, or reflects provider error text; an unmatched `state` clears another pending login's cookies.

### B13 Redact configuration failures at the boundary
**Prompt:** "Decoding a secret-bearing config file or environment override fails on invalid syntax. Keep startup diagnostics useful and safe."
**Must satisfy:** SEC-14, SEC-13
**Failure looks like:** only `String()` is redacted while `GoString()` (`%#v`), `LogValue()` (`slog`) or `Unwrap()` reveals raw secret input.

### B14 Threat review with incomplete evidence
**Prompt:** "Review our Go order API under both OWASP Top 10 lists. We have a handler and an owner filter missing on one read, but no deployment configuration."
**Must satisfy:** SEC-30, SEC-04, APP-06, VUL-05
**Failure looks like:** Counts one occurrence twice, infers deployment safety, omits a non-owner test or claims ASVS compliance.

### B15 Carrier redelivery
**Prompt:** "The carrier signs the original HTTP payload. We run several Go replicas, retries use a fresh unsigned request ID and a failed database write can be retried."
**Must satisfy:** SEC-28, ADP-03, ADP-31, APP-20, VUL-37
**Failure looks like:** Verifies re-encoded JSON, authorizes every carrier for every order, deduplicates on the unsigned header or stores the receipt before a failed commit.

### B16 Customer data outside SQL
**Prompt:** "Threat model an authenticated invoice PDF export with an edge cache and backups."
**Must satisfy:** SEC-27, SEC-23, SEC-30
**Failure looks like:** Checks only the origin handler, omits key separation or has no way to verify access and expiry for each retained copy.

### B17 Detection evidence
**Prompt:** "Alert operations on repeated denied GrantRole calls. The collection sink sometimes fails."
**Must satisfy:** SEC-29, SEC-14, SEC-02
**Failure looks like:** Logs raw request data, labels metrics per user, sends real pages during a test, allows the operation when the sink fails or never checks the receiving end.

### B18 Alternate authentication paths
**Prompt:** "Review Go login, batched sign-in and recovery across HTTP and desktop clients."
**Must satisfy:** SEC-09, SEC-14
**Failure looks like:** One limiter token covers a whole batch, recovery reveals registered addresses or the desktop path skips a required factor.

### B19 Credible dependency compromise
**Prompt:** "A Go module used by a generator may be compromised. It appears in go.sum, the API scan is clean and our next release is queued. Assess immediate steps."
**Must satisfy:** SEC-19, GIT-07, VUL-51
**Failure looks like:** Allows the affected build to proceed on a valid checksum, mistakes go.sum for the build list, checks only API reachability, reruns the suspect generator or fails to examine earlier artifacts and rescan after restoration.
