package application

import (
	"context"
	"errors"
	"time"

	"example.com/model/internal/accounts/domain"
	"example.com/model/internal/sharedkernel"
)

// RegisterUserCommand registers a new customer account.
type RegisterUserCommand struct {
	Email    domain.Email
	Password domain.PlainPassword
}

// RegisterUser validates password policy before expensive hashing and inserts the user.
type RegisterUser struct {
	users  UserRepository
	hasher PasswordHasher
	now    func() time.Time
}

// NewRegisterUser constructs a RegisterUser use case.
func NewRegisterUser(users UserRepository, hasher PasswordHasher) *RegisterUser {
	return &RegisterUser{users: users, hasher: hasher, now: func() time.Time { return time.Now().UTC() }}
}

// Execute checks policy first (APP-09), hashes password, and inserts the user.
func (uc *RegisterUser) Execute(ctx context.Context, cmd RegisterUserCommand) (sharedkernel.UserID, error) {
	if cmd.Email.IsZero() || cmd.Password.IsZero() {
		return sharedkernel.UserID{}, domain.NewUserValidationError(sharedkernel.ValidationError{Field: "credentials", Reason: "required"})
	}
	if err := domain.CheckNewPassword(cmd.Password); err != nil {
		var ve sharedkernel.ValidationError
		if errors.As(err, &ve) {
			return sharedkernel.UserID{}, domain.NewUserValidationError(ve)
		}
		return sharedkernel.UserID{}, err
	}
	hash, err := uc.hasher.Hash(ctx, cmd.Password)
	if err != nil {
		return sharedkernel.UserID{}, err
	}
	id := sharedkernel.NewUserID()
	user, err := domain.RegisterUser(id, cmd.Email, hash, uc.now())
	if err != nil {
		return sharedkernel.UserID{}, err
	}
	if err := uc.users.Insert(ctx, user); err != nil {
		return sharedkernel.UserID{}, err
	}
	return id, nil
}

// LogInCommand authenticates an account by normalized email and password.
type LogInCommand struct {
	Email    domain.Email
	Password domain.PlainPassword
}

// LogIn verifies credentials with uniform work for unknown, disabled and wrong-password cases (SEC-09).
type LogIn struct {
	users  UserRepository
	hasher PasswordHasher
}

// NewLogIn constructs a LogIn use case.
func NewLogIn(users UserRepository, hasher PasswordHasher) *LogIn {
	return &LogIn{users: users, hasher: hasher}
}

// Execute always runs Verify (using zero hash -> dummy verify when user is absent) and hides disabled accounts.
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
		return sharedkernel.UserID{}, err
	}
	if user == nil || !ok || user.Status() != domain.UserActive {
		return sharedkernel.UserID{}, domain.ErrUserInvalidCredentials
	}
	return user.ID(), nil
}

// ChangePasswordCommand re-verifies the current credential before updating (SEC-20).
type ChangePasswordCommand struct {
	Actor           sharedkernel.UserID
	CurrentPassword domain.PlainPassword
	NewPassword     domain.PlainPassword
}

// ChangePassword verifies current credentials, enforces policy on the new password, and conditionally updates.
type ChangePassword struct {
	users  UserRepository
	hasher PasswordHasher
}

// NewChangePassword constructs a ChangePassword use case.
func NewChangePassword(users UserRepository, hasher PasswordHasher) *ChangePassword {
	return &ChangePassword{users: users, hasher: hasher}
}

// Execute validates the new password before hashing, checks current credentials, and compares expected hash on update.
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

// GrantRoleCommand updates a target user's role under the domain delegation policy (SEC-21).
type GrantRoleCommand struct {
	Actor    sharedkernel.Actor
	TargetID sharedkernel.UserID
	Role     sharedkernel.Role
}

// GrantRole enforces caller/target/requested role rules and performs a conditional role update.
type GrantRole struct {
	users UserRepository
}

// NewGrantRole constructs a GrantRole use case.
func NewGrantRole(users UserRepository) *GrantRole {
	return &GrantRole{users: users}
}

// Execute loads the target, validates delegation in the domain, and updates conditionally on expectedRole.
func (uc *GrantRole) Execute(ctx context.Context, cmd GrantRoleCommand) error {
	if cmd.Actor.IsZero() || cmd.TargetID.IsZero() || !cmd.Role.IsValid() {
		return domain.NewUserValidationError(sharedkernel.ValidationError{Field: "role", Reason: "invalid_value"})
	}
	target, err := uc.users.FindByID(ctx, cmd.TargetID)
	if err != nil {
		return err
	}
	if target == nil {
		return domain.ErrUserNotFound
	}
	expectedRole := target.Role()
	if err := target.GrantRole(cmd.Role, cmd.Actor); err != nil {
		return err
	}
	return uc.users.UpdateRole(ctx, target.ID(), expectedRole, target.Role())
}
