package auth_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"example.com/model/internal/api/auth"
	"example.com/model/internal/sharedkernel"
)

func TestTokenKeysRejectWeakAndExpiredTokens(t *testing.T) {
	if _, err := auth.NewTokenKeys([]byte("short"), "iss", "aud"); !errors.Is(err, auth.ErrWeakSigningKey) {
		t.Errorf("short key err = %v, want ErrWeakSigningKey", err)
	}
	if _, err := auth.NewTokenKeys([]byte("changeme-placeholder-secret-32-bytes"), "iss", "aud"); !errors.Is(err, auth.ErrWeakSigningKey) {
		t.Errorf("placeholder key err = %v, want ErrWeakSigningKey", err)
	}

	keys, err := auth.NewTokenKeys([]byte("0123456789abcdef0123456789abcdef"), "orders-api", "orders-ui")
	if err != nil {
		t.Fatalf("NewTokenKeys() err = %v", err)
	}
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	exp := now.Add(time.Minute)
	sub := sharedkernel.NewUserID()
	jti := sharedkernel.NewUUIDv7()

	tok, err := keys.Issue(sub, jti, exp)
	if err != nil {
		t.Fatalf("Issue() err = %v", err)
	}
	if strings.Contains(fmt.Sprintf("%s %#v %s", tok, tok, tok.LogValue().String()), tok.Expose()) {
		t.Error("IssuedToken leaked raw JWT in formatting/log output")
	}

	claims, err := keys.Verify(tok.Expose(), now)
	if err != nil || claims.Subject != sub || claims.JTI != jti {
		t.Fatalf("Verify(valid) = (%+v, %v)", claims, err)
	}
	if _, err := keys.Verify(tok.Expose(), exp); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Errorf("Verify(at expiry instant) err = %v, want ErrUnauthenticated", err)
	}
}

func TestLoginLimiterEnforcesHardKeyCapWithoutEvictingLive(t *testing.T) {
	limiter := auth.NewLoginLimiter(2, 2, time.Minute)
	if ok, _ := limiter.Allow("ip-1"); !ok {
		t.Fatal("first ip-1 rejected")
	}
	if ok, _ := limiter.Allow("ip-2"); !ok {
		t.Fatal("first ip-2 rejected")
	}
	if ok, _ := limiter.Allow("ip-3"); ok {
		t.Error("third distinct key exceeded maxKeys cap")
	}
	if ok, _ := limiter.Allow("ip-1"); !ok {
		t.Error("existing live key ip-1 was evicted")
	}
	if ok, _ := limiter.Allow("ip-1"); ok {
		t.Error("ip-1 exceeded per-key limit")
	}
}
