package application

import (
	"context"

	"example.com/model/internal/accounts/domain"
	"example.com/model/internal/sharedkernel"
)

// UserRepository is the write/lookup port for User aggregates.
type UserRepository interface {
	FindByEmail(ctx context.Context, email domain.Email) (*domain.User, error)
	FindByID(ctx context.Context, id sharedkernel.UserID) (*domain.User, error)
	Insert(ctx context.Context, user *domain.User) error
	UpdateRole(ctx context.Context, id sharedkernel.UserID, expectedRole, nextRole sharedkernel.Role) error
	UpdatePassword(ctx context.Context, id sharedkernel.UserID, expectedHash, nextHash domain.PasswordHash) error
}

// PasswordHasher hashes and verifies passwords. When hash is zero, Verify still runs against a dummy hash (SEC-09).
type PasswordHasher interface {
	Hash(ctx context.Context, plain domain.PlainPassword) (domain.PasswordHash, error)
	Verify(ctx context.Context, plain domain.PlainPassword, hash domain.PasswordHash) (bool, error)
}
