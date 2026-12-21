package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"example.com/model/internal/sharedkernel"
)

const MinSigningKeyBytes = 32

var (
	ErrWeakSigningKey    = errors.New("signing key must be at least 32 non-placeholder bytes")
	ErrUnauthenticated   = errors.New("unauthenticated")
	ErrForbidden         = errors.New("forbidden")
	ErrInvalidOrigin     = errors.New("invalid configured origin")
	ErrRateLimitExceeded = errors.New("rate limit exceeded")
)

// Permission is the closed set of route-level RBAC actions (SEC-04, SEC-06).
type Permission string

const (
	PermOrderPlace   Permission = "order:place"
	PermOrderReadOwn Permission = "order:read_own"
	PermOrderCancel  Permission = "order:cancel"
	PermOrderConfirm Permission = "order:confirm"
	PermRoleGrant    Permission = "role:grant"
)

// Allowed checks role permissions exhaustively and fails closed on unknown inputs (SEC-02, SEC-06).
func Allowed(role sharedkernel.Role, perm Permission) bool {
	switch perm {
	case PermOrderPlace, PermOrderReadOwn, PermOrderCancel:
		switch role {
		case sharedkernel.RoleCustomer, sharedkernel.RoleStaff, sharedkernel.RoleAdmin:
			return true
		default:
			return false
		}
	case PermOrderConfirm, PermRoleGrant:
		switch role {
		case sharedkernel.RoleStaff, sharedkernel.RoleAdmin:
			return true
		case sharedkernel.RoleCustomer:
			return false
		default:
			return false
		}
	default:
		return false
	}
}

// IssuedToken wraps a signed bearer token and redacts itself in logs and formatting (SEC-13).
type IssuedToken struct {
	value string
}

// Expose returns the raw JWT string solely for writing the auth response/cookie.
func (t IssuedToken) Expose() string { return t.value }

// String redacts the token (SEC-13).
func (IssuedToken) String() string { return "IssuedToken(<redacted>)" }

// GoString redacts the token (SEC-13).
func (IssuedToken) GoString() string { return "IssuedToken(<redacted>)" }

// LogValue redacts the token for log/slog (SEC-13).
func (IssuedToken) LogValue() slog.Value { return slog.StringValue("IssuedToken(<redacted>)") }

// TokenClaims holds the verified claims of an HS256 JWT.
type TokenClaims struct {
	Subject   sharedkernel.UserID
	JTI       sharedkernel.UUID
	ExpiresAt time.Time
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type jwtPayload struct {
	Sub string `json:"sub"`
	JTI string `json:"jti"`
	Iss string `json:"iss"`
	Aud string `json:"aud"`
	Exp int64  `json:"exp"`
}

// TokenKeys signs and verifies HS256 JWTs with algorithm pinning and startup key validation (SEC-10).
type TokenKeys struct {
	secret []byte
	issuer string
	aud    string
}

// String redacts the signing key (SEC-13).
func (*TokenKeys) String() string { return "TokenKeys(<redacted>)" }

// GoString redacts the signing key for %#v (SEC-13).
func (*TokenKeys) GoString() string { return "TokenKeys(<redacted>)" }

// LogValue redacts the signing key for log/slog (SEC-13).
func (*TokenKeys) LogValue() slog.Value { return slog.StringValue("TokenKeys(<redacted>)") }

// NewTokenKeys validates key strength and rejects common placeholder values (SEC-10).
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

// Issue signs a compact HS256 token requiring sub, jti, iss, aud and exp.
func (k *TokenKeys) Issue(sub sharedkernel.UserID, jti sharedkernel.UUID, exp time.Time) (IssuedToken, error) {
	if sub.IsZero() || jti.IsZero() || exp.IsZero() {
		return IssuedToken{}, ErrUnauthenticated
	}
	hdrBytes, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return IssuedToken{}, err
	}
	payBytes, err := json.Marshal(jwtPayload{
		Sub: sub.String(),
		JTI: jti.String(),
		Iss: k.issuer,
		Aud: k.aud,
		Exp: exp.UTC().Unix(),
	})
	if err != nil {
		return IssuedToken{}, err
	}
	signingInput := base64.RawURLEncoding.EncodeToString(hdrBytes) + "." + base64.RawURLEncoding.EncodeToString(payBytes)
	sig := k.sign(signingInput)
	return IssuedToken{value: signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)}, nil
}

// Verify pins alg=HS256, checks HMAC in constant time, requires iss/aud/sub/jti/exp and rejects at expiry instant (SEC-10).
func (k *TokenKeys) Verify(raw string, now time.Time) (TokenClaims, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return TokenClaims{}, ErrUnauthenticated
	}
	hdrJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return TokenClaims{}, ErrUnauthenticated
	}
	var hdr jwtHeader
	if err := json.Unmarshal(hdrJSON, &hdr); err != nil || hdr.Alg != "HS256" {
		return TokenClaims{}, ErrUnauthenticated
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return TokenClaims{}, ErrUnauthenticated
	}
	expectedSig := k.sign(parts[0] + "." + parts[1])
	if !hmac.Equal(sig, expectedSig) {
		return TokenClaims{}, ErrUnauthenticated
	}
	payJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return TokenClaims{}, ErrUnauthenticated
	}
	var pay jwtPayload
	if err := json.Unmarshal(payJSON, &pay); err != nil {
		return TokenClaims{}, ErrUnauthenticated
	}
	if pay.Iss != k.issuer || pay.Aud != k.aud {
		return TokenClaims{}, ErrUnauthenticated
	}
	exp := time.Unix(pay.Exp, 0).UTC()
	if !now.UTC().Before(exp) {
		return TokenClaims{}, ErrUnauthenticated
	}
	sub, err := sharedkernel.ParseUserID(pay.Sub)
	if err != nil {
		return TokenClaims{}, ErrUnauthenticated
	}
	jti, err := sharedkernel.ParseUUID(pay.JTI)
	if err != nil || jti.IsZero() {
		return TokenClaims{}, ErrUnauthenticated
	}
	return TokenClaims{Subject: sub, JTI: jti, ExpiresAt: exp}, nil
}

func (k *TokenKeys) sign(input string) []byte {
	mac := hmac.New(sha256.New, k.secret)
	_, _ = mac.Write([]byte(input))
	return mac.Sum(nil)
}

// RevokedTokens tracks server-side logged-out token JTIs until expiry (SEC-11).
type RevokedTokens interface {
	IsRevoked(ctx context.Context, jti sharedkernel.UUID) (bool, error)
	Revoke(ctx context.Context, jti sharedkernel.UUID, expiresAt time.Time) error
}

// InMemoryRevokedTokens stores revoked JTIs in memory for tests and local runs.
type InMemoryRevokedTokens struct {
	mu      sync.RWMutex
	entries map[sharedkernel.UUID]time.Time
}

// NewInMemoryRevokedTokens creates an empty revocation store.
func NewInMemoryRevokedTokens() *InMemoryRevokedTokens {
	return &InMemoryRevokedTokens{entries: make(map[sharedkernel.UUID]time.Time)}
}

// IsRevoked reports whether jti has been revoked.
func (s *InMemoryRevokedTokens) IsRevoked(_ context.Context, jti sharedkernel.UUID) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.entries[jti]
	return ok, nil
}

// Revoke records jti until expiresAt.
func (s *InMemoryRevokedTokens) Revoke(_ context.Context, jti sharedkernel.UUID, expiresAt time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[jti] = expiresAt.UTC()
	return nil
}

type bucket struct {
	count   int
	resetAt time.Time
}

// LoginLimiter enforces per-key rate limits with a hard cap on active keys without evicting live counters (SEC-09, PRF-08).
type LoginLimiter struct {
	maxKeys  int
	limit    int
	window   time.Duration
	now      func() time.Time
	mu       sync.Mutex
	counters map[string]bucket
}

// NewLoginLimiter constructs a bounded LoginLimiter.
func NewLoginLimiter(maxKeys, limit int, window time.Duration) *LoginLimiter {
	return &LoginLimiter{
		maxKeys:  maxKeys,
		limit:    limit,
		window:   window,
		now:      func() time.Time { return time.Now().UTC() },
		counters: make(map[string]bucket),
	}
}

// Allow checks and increments the counter for key, returning (allowed, retryAfter).
func (l *LoginLimiter) Allow(key string) (bool, time.Duration) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if b, ok := l.counters[key]; ok {
		if !now.Before(b.resetAt) {
			l.counters[key] = bucket{count: 1, resetAt: now.Add(l.window)}
			return true, 0
		}
		if b.count >= l.limit {
			return false, b.resetAt.Sub(now)
		}
		b.count++
		l.counters[key] = b
		return true, 0
	}

	if len(l.counters) >= l.maxKeys {
		for k, b := range l.counters {
			if !now.Before(b.resetAt) {
				delete(l.counters, k)
			}
		}
		if len(l.counters) >= l.maxKeys {
			return false, l.window
		}
	}
	l.counters[key] = bucket{count: 1, resetAt: now.Add(l.window)}
	return true, 0
}

// ConfiguredOrigin parses and canonicalizes an exact CORS origin (scheme, host, effective port) (SEC-17).
func ConfiguredOrigin(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", ErrInvalidOrigin
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", ErrInvalidOrigin
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		return scheme + "://" + host + ":" + port, nil
	}
	return scheme + "://" + host, nil
}
