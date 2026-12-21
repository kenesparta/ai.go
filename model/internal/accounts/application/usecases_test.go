package application_test

import (
	"context"
	"errors"
	"testing"

	"example.com/model/internal/accounts/application"
	"example.com/model/internal/accounts/application/fakes"
	"example.com/model/internal/accounts/domain"
)

func TestLogInRunsDummyVerifyForUnknownUser(t *testing.T) {
	ctx := context.Background()
	repo := fakes.NewInMemoryUserRepository()
	hasher := &fakes.FakePasswordHasher{}

	register := application.NewRegisterUser(repo, hasher)
	email, _ := domain.ParseEmail("alice@example.com")
	pass, _ := domain.ParsePlainPassword("correct horse battery staple")
	uid, err := register.Execute(ctx, application.RegisterUserCommand{Email: email, Password: pass})
	if err != nil {
		t.Fatalf("RegisterUser() err = %v", err)
	}

	login := application.NewLogIn(repo, hasher)
	gotID, err := login.Execute(ctx, application.LogInCommand{Email: email, Password: pass})
	if err != nil || gotID != uid {
		t.Fatalf("LogIn(valid) = (%v, %v), want (%v, nil)", gotID, err, uid)
	}

	unknown, _ := domain.ParseEmail("nobody@example.com")
	before := hasher.VerifyCalls
	if _, err := login.Execute(ctx, application.LogInCommand{Email: unknown, Password: pass}); !errors.Is(err, domain.ErrUserInvalidCredentials) {
		t.Errorf("LogIn(unknown) err = %v, want ErrUserInvalidCredentials", err)
	}
	if hasher.VerifyCalls != before+1 {
		t.Errorf("VerifyCalls = %d, want %d (must run dummy verify for unknown user)", hasher.VerifyCalls, before+1)
	}
}
