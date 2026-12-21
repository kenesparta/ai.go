package fakes

import (
	"context"
	"crypto/subtle"
	"sync"

	"example.com/model/internal/accounts/domain"
	"example.com/model/internal/sharedkernel"
)

// InMemoryUserRepository is a concurrency-safe fake implementing UserRepository.
type InMemoryUserRepository struct {
	mu    sync.Mutex
	users map[sharedkernel.UserID]*domain.User
	byEml map[domain.Email]sharedkernel.UserID
}

// NewInMemoryUserRepository creates an in-memory repository optionally seeded with users.
func NewInMemoryUserRepository(seed ...*domain.User) *InMemoryUserRepository {
	r := &InMemoryUserRepository{
		users: make(map[sharedkernel.UserID]*domain.User, len(seed)),
		byEml: make(map[domain.Email]sharedkernel.UserID, len(seed)),
	}
	for _, u := range seed {
		r.users[u.ID()] = cloneUser(u)
		r.byEml[u.Email()] = u.ID()
	}
	return r
}

func cloneUser(u *domain.User) *domain.User {
	c, err := domain.UserFromPersistence(u.ID(), u.Email(), u.PasswordHash(), u.Role(), u.Status(), u.RegisteredAt())
	if err != nil {
		panic("fakes: valid user failed clone: " + err.Error())
	}
	return c
}

// FindByEmail returns the matching user or nil when absent.
func (r *InMemoryUserRepository) FindByEmail(ctx context.Context, email domain.Email) (*domain.User, error) {
	if err := ctx.Err(); err != nil {
		return nil, domain.NewUserInfraError(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.byEml[email]
	if !ok {
		return nil, nil
	}
	return cloneUser(r.users[id]), nil
}

// FindByID returns the matching user or nil when absent.
func (r *InMemoryUserRepository) FindByID(ctx context.Context, id sharedkernel.UserID) (*domain.User, error) {
	if err := ctx.Err(); err != nil {
		return nil, domain.NewUserInfraError(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, nil
	}
	return cloneUser(u), nil
}

// Insert stores a new user, enforcing unique email.
func (r *InMemoryUserRepository) Insert(ctx context.Context, user *domain.User) error {
	if err := ctx.Err(); err != nil {
		return domain.NewUserInfraError(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, taken := r.byEml[user.Email()]; taken {
		return domain.ErrUserEmailTaken
	}
	if _, exists := r.users[user.ID()]; exists {
		return domain.ErrUserConflict
	}
	r.users[user.ID()] = cloneUser(user)
	r.byEml[user.Email()] = user.ID()
	return nil
}

// UpdateRole conditionally updates the role only when expectedRole still matches.
func (r *InMemoryUserRepository) UpdateRole(ctx context.Context, id sharedkernel.UserID, expectedRole, nextRole sharedkernel.Role) error {
	if err := ctx.Err(); err != nil {
		return domain.NewUserInfraError(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok || u.Role() != expectedRole {
		return domain.ErrUserConflict
	}
	updated, err := domain.UserFromPersistence(u.ID(), u.Email(), u.PasswordHash(), nextRole, u.Status(), u.RegisteredAt())
	if err != nil {
		return err
	}
	r.users[id] = updated
	return nil
}

// UpdatePassword conditionally updates the hash only when expectedHash still matches.
func (r *InMemoryUserRepository) UpdatePassword(ctx context.Context, id sharedkernel.UserID, expectedHash, nextHash domain.PasswordHash) error {
	if err := ctx.Err(); err != nil {
		return domain.NewUserInfraError(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok || u.PasswordHash() != expectedHash {
		return domain.ErrUserConflict
	}
	updated, err := domain.UserFromPersistence(u.ID(), u.Email(), nextHash, u.Role(), u.Status(), u.RegisteredAt())
	if err != nil {
		return err
	}
	r.users[id] = updated
	return nil
}

// FakePasswordHasher is a deterministic PasswordHasher fake that counts Verify calls (for SEC-09 timing tests).
type FakePasswordHasher struct {
	mu          sync.Mutex
	VerifyCalls int
}

// Hash produces a deterministic fake hash.
func (h *FakePasswordHasher) Hash(ctx context.Context, plain domain.PlainPassword) (domain.PasswordHash, error) {
	if err := ctx.Err(); err != nil {
		return domain.PasswordHash{}, domain.NewUserInfraError(err)
	}
	return domain.ParsePasswordHash("fake:" + plain.Expose())
}

// Verify always executes a constant-time comparison even when hash is zero.
func (h *FakePasswordHasher) Verify(ctx context.Context, plain domain.PlainPassword, hash domain.PasswordHash) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, domain.NewUserInfraError(err)
	}
	h.mu.Lock()
	h.VerifyCalls++
	h.mu.Unlock()
	expected := "fake:dummy-password-for-constant-work"
	if !hash.IsZero() {
		expected = hash.Expose()
	}
	candidate := "fake:" + plain.Expose()
	matched := subtle.ConstantTimeCompare([]byte(candidate), []byte(expected)) == 1
	return !hash.IsZero() && matched, nil
}
