# Credentials

Password hashing and policy, one-time credentials, login uniformity and rate limits, JWT verification, server-side logout revocation and credential changes. Ports (`PasswordHasher`, `UserRepository`) and use cases (`RegisterUser`, `LogIn`, `ChangePassword`) live in `internal/accounts/application`; JWT, Argon2id and rate-limiting adapters live in `internal/api/auth`.

Contents:

- [SEC-07 Argon2id with bounded concurrency and a length-based policy](#sec-07-argon2id-with-bounded-concurrency-and-a-length-based-policy)
- [SEC-08 Never derive a credential from personal data](#sec-08-never-derive-a-credential-from-personal-data)
- [SEC-09 Login fails the same way after the same work](#sec-09-login-fails-the-same-way-after-the-same-work)
- [SEC-10 Verify tokens strictly, with keys built once](#sec-10-verify-tokens-strictly-with-keys-built-once)
- [SEC-11 Logout revokes server-side](#sec-11-logout-revokes-server-side)
- [SEC-20 Changing a credential re-verifies the current one](#sec-20-changing-a-credential-re-verifies-the-current-one)
- [Pitfalls](#pitfalls)

## SEC-07 Argon2id with bounded concurrency and a length-based policy

Hash passwords with Argon2id (`golang.org/x/crypto/argon2`, `IDKey`) using a fresh 16-byte `crypto/rand` salt per password. Because each Argon2id call allocates tens of MiB (for example, 64 MiB with `time=3, memory=64*1024, threads=1`), guard hashing behind a bounded semaphore honoring `ctx.Done()` so concurrent login traffic cannot OOM the process (BP-11, BP-13). Use `golang.org/x/crypto/bcrypt` (cost ≥ 10) only when verifying an existing bcrypt store, migrating to Argon2id on login.

Enforce a NIST SP 800-63B length-based policy in runes (`utf8.RuneCountInString`) on `domain.PlainPassword` before hashing, only on creation and password-change paths (`domain.CheckNewPassword`), never on login (DOM-04):
- Minimum and maximum rune length (`MinNewPasswordRunes` = 12, `MaxNewPasswordRunes` = 128 to cap hashing work).
- No arbitrary composition rules ("one uppercase, one symbol").
- Optional breached-password check before hashing.

**Bad**: unbounded concurrent hashing with no context check, plus composition rules or policy run on login.

```go
func hashPassword(plain string) []byte {
	// Static salt, unbounded concurrency, ignores ctx, checks password policy on login.
	return argon2.IDKey([]byte(plain), []byte("fixed-salt"), 1, 64*1024, 4, 32)
}
```

**Good**: per-password `crypto/rand` salt, semaphore honoring `ctx`, and `domain.CheckNewPassword` run before hashing (`internal/accounts/application/usecases.go`).

```go
type Argon2Hasher struct {
	sem   chan struct{} // bounds concurrent 64 MiB hashes (BP-13)
	dummy domain.PasswordHash
}

func (h *Argon2Hasher) acquire(ctx context.Context) error {
	select {
	case h.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return domain.NewUserInfraError(ctx.Err())
	}
}

func (h *Argon2Hasher) Hash(ctx context.Context, plain domain.PlainPassword) (domain.PasswordHash, error) {
	if err := h.acquire(ctx); err != nil {
		return domain.PasswordHash{}, err
	}
	defer func() { <-h.sem }()

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return domain.PasswordHash{}, domain.NewUserInfraError(err)
	}
	key := argon2.IDKey([]byte(plain.Expose()), salt, 3, 64*1024, 1, 32)
	phc := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, 64*1024, 3, 1,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
	return domain.ParsePasswordHash(phc)
}
```

## SEC-08 Never derive a credential from personal data

An initial or reset credential derived from a national ID, birth date or email is guessable, and `math/rand` is predictable (`gosec` G404). Generate random bytes with `crypto/rand`, store only the hash, and require rotation at first use.

**Bad**

```go
func initialPassword(nationalID string) string {
	return nationalID[len(nationalID)-4:] // guessable and panics on short input (BP-02)
}
```

**Good**

```go
func OneTimePassword() (domain.PlainPassword, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return domain.PlainPassword{}, sharedkernel.NewInfraError(err)
	}
	return domain.ParsePlainPassword(hex.EncodeToString(raw[:]))
}
```

Prefer a short-lived, single-use reset link over emailing a password whenever the account has an email address.

## SEC-09 Login fails the same way after the same work

- Return the exact same error (`domain.ErrUserInvalidCredentials` → 401 `user.invalid_credentials`) for unknown email, wrong password and disabled user.
- Perform the same Argon2id work for unknown users by verifying against a startup-generated dummy hash when `hash.IsZero()`, comparing derived keys with `crypto/subtle.ConstantTimeCompare`.
- Propagate hasher errors as 500 (`ErrUserInfrastructure`), never as invalid credentials.
- Rate-limit per client IP and per account before hashing with a hard cap on active keys that refuses new keys at capacity without evicting live counters (429 with `Retry-After`; PRF-08).
- Charge each attempt separately, including each item in a batch. Resolve client IP from trusted infrastructure only. Require the same authentication factors across clients and older endpoints.
- A recovery request returns the same generic acknowledgment and does comparable work for registered and unknown accounts. Keep delivery off the response path, bound the queue and apply the same attempt limits before scheduling work.

**Bad**: fast return on unknown user and swallowing hasher errors.

```go
func (uc *LogIn) Execute(ctx context.Context, cmd LogInCommand) (sharedkernel.UserID, error) {
	user, err := uc.users.FindByEmail(ctx, cmd.Email)
	if err != nil || user == nil {
		return sharedkernel.UserID{}, domain.ErrUserNotFound // fast + distinct: enumerates accounts
	}
	ok, _ := uc.hasher.Verify(ctx, cmd.Password, user.PasswordHash()) // swallows 500 hasher failure
	if !ok {
		return sharedkernel.UserID{}, domain.ErrUserInvalidCredentials
	}
	return user.ID(), nil
}
```

**Good**: `application.LogIn.Execute` always runs `Verify`, and `Argon2Hasher.Verify` uses the dummy hash and `subtle.ConstantTimeCompare` (`internal/accounts/application/usecases.go`, `internal/api/auth/auth.go`).

```go
func (uc *LogIn) Execute(ctx context.Context, cmd LogInCommand) (sharedkernel.UserID, error) {
	if cmd.Email.IsZero() || cmd.Password.IsZero() {
		return sharedkernel.UserID{}, domain.ErrUserInvalidCredentials
	}
	user, err := uc.users.FindByEmail(ctx, cmd.Email)
	if err != nil {
		return sharedkernel.UserID{}, err
	}
	var storedHash domain.PasswordHash
	if user != nil {
		storedHash = user.PasswordHash()
	}
	ok, err := uc.hasher.Verify(ctx, cmd.Password, storedHash)
	if err != nil {
		return sharedkernel.UserID{}, err // 500 on hasher failure
	}
	if user == nil || !ok || user.Status() != domain.UserActive {
		return sharedkernel.UserID{}, domain.ErrUserInvalidCredentials
	}
	return user.ID(), nil
}
```

```go
func (h *Argon2Hasher) Verify(ctx context.Context, plain domain.PlainPassword, hash domain.PasswordHash) (bool, error) {
	if err := h.acquire(ctx); err != nil {
		return false, err
	}
	defer func() { <-h.sem }()

	known := !hash.IsZero()
	encoded := h.dummy.Expose()
	if known {
		encoded = hash.Expose()
	}
	params, salt, expected, err := parsePHC(encoded)
	if err != nil {
		return false, domain.NewUserInfraError(err)
	}
	actual := argon2.IDKey([]byte(plain.Expose()), salt, params.time, params.memory, params.threads, uint32(len(expected)))
	return known && subtle.ConstantTimeCompare(actual, expected) == 1, nil
}
```

Before calling `LogIn.Execute`, check `auth.LoginLimiter.Allow(ipKey)` and `Allow(accountKey)` and return 429 with `Retry-After` if either rejects (`internal/api/auth/auth.go`). At capacity (`maxKeys`), `LoginLimiter` sweeps expired windows first and refuses unseen keys without evicting live counters (PRF-08):

```go
func checkLoginRate(limiter *auth.LoginLimiter, ip string, email domain.Email) (bool, time.Duration) {
	if ok, retry := limiter.Allow("ip:" + ip); !ok {
		return false, retry
	}
	return limiter.Allow("acct:" + email.String())
}
```

In multi-replica deployments, back the bounded counters with a shared store.

## SEC-10 Verify tokens strictly, with keys built once

- Pin allowed signing algorithms explicitly (`jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()})` with `github.com/golang-jwt/jwt/v5`, or explicit `hdr.Alg != "HS256"` check in `auth.TokenKeys`). Never trust the header's `alg`.
- Require `exp`, `sub` and `jti` (plus `iss` and `aud` across services), and reject tokens at the exact expiry instant (`!now.UTC().Before(exp)`).
- Build signing/verification keys once at startup, rejecting secrets shorter than 32 bytes or containing sample placeholders (`changeme`, `change-me`, `example`, `secret-key`, `replace-me`).
- Carry identity only (`sub`, `jti`), never role or PII (SEC-22, SEC-14).

**Bad**: reads env per call, skips expiry/algorithm checks, and falls back to `"secret"`.

```go
func verifyLoose(raw string) (jwt.MapClaims, error) {
	secret := os.Getenv("APP_SIGNING_SECRET")
	if secret == "" {
		secret = "secret" // forgeable fallback
	}
	tok, err := jwt.Parse(raw, func(*jwt.Token) (any, error) { return []byte(secret), nil }, jwt.WithoutClaimsValidation())
	if err != nil {
		return nil, err
	}
	return tok.Claims.(jwt.MapClaims), nil
}
```

**Good**: validate signing key strength at startup and pin algorithm and claims (`internal/api/auth/auth.go`).

```go
func NewTokenKeys(secret []byte, issuer, audience string) (*TokenKeys, error) {
	if len(secret) < MinSigningKeyBytes {
		return nil, ErrWeakSigningKey
	}
	lower := strings.ToLower(string(secret))
	for _, placeholder := range []string{"changeme", "change-me", "example", "secret-key", "replace-me"} {
		if strings.Contains(lower, placeholder) {
			return nil, ErrWeakSigningKey
		}
	}
	cp := make([]byte, len(secret))
	copy(cp, secret)
	return &TokenKeys{secret: cp, issuer: issuer, aud: audience}, nil
}
```

When using `github.com/golang-jwt/jwt/v5`, configure strict parser options once:

```go
tok, err := jwt.ParseWithClaims(raw, &claims,
	func(*jwt.Token) (any, error) { return k.secret, nil },
	jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	jwt.WithIssuer(k.issuer),
	jwt.WithAudience(k.aud),
	jwt.WithExpirationRequired(),
	jwt.WithTimeFunc(k.now),
)
```

Test startup rejection of short and placeholder keys, plus verification failure for `alg: none`, wrong secret, wrong audience, missing `exp` and exact expiry instant.

## SEC-11 Logout revokes server-side

Write the token's `jti` and `expiresAt` to `auth.RevokedTokens`, checked by `Authenticate` on every request. Fail closed on store errors (return 500, never wave through). Keep revocations until verification can no longer accept the token (exact `exp` plus any configured skew). If no revocation store exists, document explicitly that logout is client-side only and keep token lifetimes short.

**Bad**: deletes a session row the verifier never reads, and ignores errors.

```go
func (h *accountsHandler) logOut(w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	_ = h.deps.Sessions.DeleteByUser(r.Context(), actor.ID) // verifier never checks Sessions
	w.WriteHeader(http.StatusNoContent)
}
```

**Good**: revoke `claims.JTI` until `claims.ExpiresAt`, clear any browser session cookie at its original path, and fail closed in `Authenticate`.

```go
func (h *accountsHandler) logOut(w http.ResponseWriter, r *http.Request) {
	claims, ok := TokenClaimsFromContext(r.Context())
	if !ok {
		WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrUnauthenticated))
		return
	}
	if err := h.deps.Revoked.Revoke(r.Context(), claims.JTI, claims.ExpiresAt); err != nil {
		WriteProblem(w, r, h.deps.Logger, &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: err})
		return
	}
	http.SetCookie(w, expiredSessionCookie())
	w.WriteHeader(http.StatusNoContent)
}
```

In `PgRevokedTokens.Revoke`, prune only rows with `expires_at <= $now` (after the token is strictly unaccepted) so cleanup never revives a logged-out token. Test revocation, cleanup and expiry boundary with a controlled clock.

## SEC-20 Changing a credential re-verifies the current one

A stolen token must not let an attacker replace the password. Check `domain.CheckNewPassword` first (cheap), verify `CurrentPassword` against `expectedHash`, hash `NewPassword`, and persist conditionally on `expectedHash`.

**Bad**: accepts `CurrentPassword` in the request and never verifies it.

```go
func (uc *ChangePassword) Execute(ctx context.Context, cmd ChangePasswordCommand) error {
	user, err := uc.users.FindByID(ctx, cmd.Actor)
	if err != nil || user == nil {
		return domain.ErrUserNotFound
	}
	nextHash, err := uc.hasher.Hash(ctx, cmd.NewPassword)
	if err != nil {
		return err
	}
	return uc.users.UpdatePassword(ctx, user.ID(), user.PasswordHash(), nextHash)
}
```

**Good**: validate policy first, verify current password, and conditionally update (`internal/accounts/application/usecases.go`).

```go
func (uc *ChangePassword) Execute(ctx context.Context, cmd ChangePasswordCommand) error {
	if cmd.Actor.IsZero() || cmd.CurrentPassword.IsZero() || cmd.NewPassword.IsZero() {
		return domain.NewUserValidationError(sharedkernel.ValidationError{Field: "password", Reason: "required"})
	}
	if err := domain.CheckNewPassword(cmd.NewPassword); err != nil {
		var ve sharedkernel.ValidationError
		if errors.As(err, &ve) {
			return domain.NewUserValidationError(ve)
		}
		return err
	}
	user, err := uc.users.FindByID(ctx, cmd.Actor)
	if err != nil {
		return err
	}
	if user == nil || user.Status() != domain.UserActive {
		return domain.ErrUserInvalidCredentials
	}
	expectedHash := user.PasswordHash()
	ok, err := uc.hasher.Verify(ctx, cmd.CurrentPassword, expectedHash)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrUserInvalidCredentials
	}
	nextHash, err := uc.hasher.Hash(ctx, cmd.NewPassword)
	if err != nil {
		return err
	}
	if err := user.ChangePassword(nextHash); err != nil {
		return err
	}
	return uc.users.UpdatePassword(ctx, user.ID(), expectedHash, nextHash)
}
```

`cmd.Actor` comes from the verified token (SEC-05). Rate-limit password changes like login and revoke other sessions when a revocation store is present.

## Pitfalls

- Running `CheckNewPassword` only in the frontend, or validating the stored hash instead of `PlainPassword` (SEC-07).
- Using `bcrypt` on passphrases longer than 72 bytes without realizing bcrypt silently truncates past 72 bytes (SEC-07).
- Returning before `hasher.Verify` on unknown emails, leaking valid accounts via response timing (SEC-09).
- Using `math/rand` instead of `crypto/rand` for salts or reset tokens (SEC-08).
- Falling back to a literal signing secret when `APP_SIGNING_SECRET` is unset (SEC-10, SEC-12).
- Pruning `revoked_tokens` before `exp` + clock skew has passed, reviving a logged-out JWT (SEC-11).
