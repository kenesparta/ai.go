package domain_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"example.com/model/internal/accounts/domain"
	"example.com/model/internal/sharedkernel"
)

func TestSecretsRedactInFormatAndSlog(t *testing.T) {
	plain, err := domain.ParsePlainPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("ParsePlainPassword() err = %v", err)
	}
	hash, err := domain.ParsePasswordHash("$argon2id$v=19$m=65536,t=3,p=4$salt$secret")
	if err != nil {
		t.Fatalf("ParsePasswordHash() err = %v", err)
	}
	for _, out := range []string{
		plain.String(),
		fmt.Sprintf("%#v", plain),
		plain.LogValue().String(),
		hash.String(),
		fmt.Sprintf("%#v", hash),
		hash.LogValue().String(),
	} {
		if strings.Contains(out, "battery") || strings.Contains(out, "argon2id") {
			t.Errorf("secret leaked in formatted output: %q", out)
		}
	}
}

func TestGrantRoleDelegationPolicy(t *testing.T) {
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	email, _ := domain.ParseEmail("Alice@Example.com")
	hash, _ := domain.ParsePasswordHash("hash-1")
	u, err := domain.RegisterUser(sharedkernel.NewUserID(), email, hash, now)
	if err != nil {
		t.Fatalf("RegisterUser() err = %v", err)
	}

	customer := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleCustomer}
	staff := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleStaff}
	admin := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleAdmin}

	if err := u.GrantRole(sharedkernel.RoleStaff, customer); !errors.Is(err, domain.ErrUserRoleNotHeld) {
		t.Errorf("customer promoting err = %v, want ErrUserRoleNotHeld", err)
	}
	if err := u.GrantRole(sharedkernel.RoleAdmin, staff); !errors.Is(err, domain.ErrUserRoleNotHeld) {
		t.Errorf("staff assigning admin err = %v, want ErrUserRoleNotHeld", err)
	}
	if err := u.GrantRole(sharedkernel.RoleStaff, staff); err != nil {
		t.Fatalf("staff promoting customer err = %v, want nil", err)
	}
	if err := u.GrantRole(sharedkernel.RoleAdmin, admin); err != nil {
		t.Fatalf("admin promoting to admin err = %v, want nil", err)
	}
	if err := u.GrantRole(sharedkernel.RoleCustomer, staff); !errors.Is(err, domain.ErrUserRoleNotHeld) {
		t.Errorf("staff demoting admin err = %v, want ErrUserRoleNotHeld", err)
	}
}
