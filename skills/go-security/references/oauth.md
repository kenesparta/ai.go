# OAuth login (only when needed)

Recipe for "sign in with provider" using the authorization-code flow with PKCE. Add it only when the product requires external sign-in. The OAuth client library handles token exchange and ID-token verification; this reference covers the state, cookie cleanup and account-linking invariants around it.

Contents:

- [The flow](#the-flow)
- [SEC-25 State in an HttpOnly cookie; link only after proof of control](#sec-25-state-in-an-httponly-cookie-link-only-after-proof-of-control)
- [Pitfalls](#pitfalls)

## The flow

1. **Start** (`GET /auth/{provider}`): generate random `state` and PKCE verifier bytes via `crypto/rand`, store each in an `HttpOnly; Secure; SameSite=Lax` cookie scoped to `Path: "/auth/callback"` with a short `MaxAge` (10 minutes), and redirect to the provider with `state` and the S256 PKCE challenge.
2. **Callback** (`GET /auth/callback`): compare the `state` query parameter against the `oauth_state` cookie in constant time (`crypto/subtle.ConstantTimeCompare`). Handle provider denials (`error=access_denied`) without requiring `code`. For any matched callback, expire both callback cookies with matching scope (`Path: "/auth/callback"`, `MaxAge: -1`) even when the provider denied sign-in or the exchange/lookup fails. Never clear cookies on an unmatched `state`.
3. **Resolve identity** by `(provider, subject)`—never by email:
   - known `(provider, subject)` → issue the app's own JWT or `__Host-session` cookie (SEC-10, SEC-24);
   - unknown → create a new account, or redirect the user to sign in locally and link from an authenticated session.
4. **Link** (`POST /me/identities/{provider}`, on the protected router with its own `Permission`): only an authenticated caller links a provider, after a fresh OAuth round initiated from that session.

## SEC-25 State in an HttpOnly cookie; link only after proof of control

`state` binds the callback to the browser that started the login; without it an attacker can log a victim into the attacker's account (login CSRF). An email returned by an external provider does not prove control of the local account holding that email; auto-linking by email is account takeover.

**Bad**: skips `state` check, demands `code` unconditionally, and auto-links by email.

```go
func (h *oauthHandler) callback(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code") // fails badly on error=access_denied; no state check
	identity, err := h.deps.OAuth.Exchange(r.Context(), code, "")
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	email, _ := domain.ParseEmail(identity.Email)
	user, _ := h.deps.Users.FindByEmail(r.Context(), email) // account takeover: links by email match
	_ = user
}
```

**Good**: constant-time state check, scoped cookie expiry on every consumed callback (including denial and exchange errors), no provider error reflection, and lookup solely by `(provider, subject)`.

```go
const (
	oauthStateCookieName    = "oauth_state"
	oauthVerifierCookieName = "oauth_verifier"
	oauthCallbackPath       = "/auth/callback"
)

func oauthCallbackCookie(name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     oauthCallbackPath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
}

func clearCallbackCookies(w http.ResponseWriter) {
	http.SetCookie(w, oauthCallbackCookie(oauthStateCookieName, "", -1))
	http.SetCookie(w, oauthCallbackCookie(oauthVerifierCookieName, "", -1))
}
```

```go
// FinishCallback validates state in constant time, clears callback cookies for any
// matched flow (including provider denials and errors) and never reflects provider text.
func (h *oauthHandler) FinishCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	queryState := q.Get("state")
	stateCookie, err := r.Cookie(oauthStateCookieName)
	if err != nil || queryState == "" || subtle.ConstantTimeCompare([]byte(stateCookie.Value), []byte(queryState)) != 1 {
		// Unmatched state: do NOT clear cookies so another pending flow is untouched.
		WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrUnauthenticated))
		return
	}

	// State matched this browser flow: always expire both cookies on exit.
	clearCallbackCookies(w)

	if q.Get("error") != "" {
		// Provider declined sign-in (e.g. error=access_denied): never exchange or reflect q.Get("error").
		WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrUnauthenticated))
		return
	}
	code := q.Get("code")
	verifierCookie, err := r.Cookie(oauthVerifierCookieName)
	if err != nil || code == "" || verifierCookie.Value == "" {
		WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrUnauthenticated))
		return
	}

	identity, err := h.deps.OAuth.Exchange(r.Context(), code, verifierCookie.Value)
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: err})
		return
	}
	userID, err := h.deps.Identities.FindUser(r.Context(), identity.Provider, identity.Subject)
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: err})
		return
	}
	if userID.IsZero() {
		http.Redirect(w, r, "/sign-in?link=pending", http.StatusSeeOther)
		return
	}
	// Issue the app's own session cookie here (SEC-10, SEC-24).
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
```

The ports belong to `internal/api`: `OAuthClient.Exchange(ctx, code, verifier)` returns a verified `ProviderIdentity { Provider, Subject }` (verifying `iss`, `aud`, `exp` and `nonce` on the ID token), and `LinkedIdentities` stores `(provider, subject) -> sharedkernel.UserID` with a `UNIQUE (provider, subject)` constraint in Postgres.

## Pitfalls

- Storing `state` in `localStorage` or checking it only when the query parameter is non-empty (SEC-25).
- Auto-linking an OAuth subject to a local user by matching email address (SEC-25).
- Clearing `oauth_state` on an unmatched callback, letting a cross-site request abort a legitimate pending login (SEC-25).
- Requiring `code` before checking `error=access_denied`, or reflecting provider `error_description` into the response (SEC-25, SEC-14).
- Reusing the OAuth provider's access token as the app's own session token (SEC-10).
