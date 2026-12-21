package domain

import (
	"time"

	"example.com/model/internal/sharedkernel"
)

// User is the accounts aggregate root.
type User struct {
	id           sharedkernel.UserID
	email        Email
	passwordHash PasswordHash
	role         sharedkernel.Role
	status       UserStatus
	registeredAt time.Time
}

// RegisterUser creates an active customer user.
func RegisterUser(id sharedkernel.UserID, email Email, hash PasswordHash, now time.Time) (*User, error) {
	if id.IsZero() || email.IsZero() || hash.IsZero() || now.IsZero() {
		return nil, NewUserValidationError(sharedkernel.ValidationError{Field: "user", Reason: "required"})
	}
	return &User{
		id:           id,
		email:        email,
		passwordHash: hash,
		role:         sharedkernel.RoleCustomer,
		status:       UserActive,
		registeredAt: now.UTC(),
	}, nil
}

// UserFromPersistence rehydrates a User from validated values.
func UserFromPersistence(
	id sharedkernel.UserID,
	email Email,
	hash PasswordHash,
	role sharedkernel.Role,
	status UserStatus,
	registeredAt time.Time,
) (*User, error) {
	if id.IsZero() || email.IsZero() || hash.IsZero() || !role.IsValid() || !status.IsValid() || registeredAt.IsZero() {
		return nil, NewUserCorruptError("missing required user field")
	}
	return &User{
		id:           id,
		email:        email,
		passwordHash: hash,
		role:         role,
		status:       status,
		registeredAt: registeredAt.UTC(),
	}, nil
}

// ID returns the user's UserID.
func (u *User) ID() sharedkernel.UserID { return u.id }

// Email returns the user's normalized Email.
func (u *User) Email() Email { return u.email }

// PasswordHash returns the redacted PasswordHash wrapper.
func (u *User) PasswordHash() PasswordHash { return u.passwordHash }

// Role returns the user's current Role.
func (u *User) Role() sharedkernel.Role { return u.role }

// Status returns the user's current UserStatus.
func (u *User) Status() UserStatus { return u.status }

// RegisteredAt returns the UTC registration instant.
func (u *User) RegisteredAt() time.Time { return u.registeredAt }

// ChangePassword replaces the password hash for an active user.
func (u *User) ChangePassword(newHash PasswordHash) error {
	if u.status != UserActive {
		return ErrUserInvalidTransition
	}
	if newHash.IsZero() {
		return NewUserValidationError(sharedkernel.ValidationError{Field: "password_hash", Reason: "required"})
	}
	u.passwordHash = newHash
	return nil
}

// Disable transitions an active user to disabled; disabling twice fails (DOM-23).
func (u *User) Disable() error {
	if u.status != UserActive {
		return ErrUserInvalidTransition
	}
	u.status = UserDisabled
	return nil
}

// GrantRole enforces the delegation policy over caller, current target role and requested role (SEC-21).
func (u *User) GrantRole(next sharedkernel.Role, by sharedkernel.Actor) error {
	if !next.IsValid() || by.IsZero() {
		return NewUserValidationError(sharedkernel.ValidationError{Field: "role", Reason: "invalid_value"})
	}
	if u.role == next {
		return ErrUserRoleUnchanged
	}
	switch by.Role {
	case sharedkernel.RoleAdmin:
		u.role = next
		return nil
	case sharedkernel.RoleStaff:
		if u.role == sharedkernel.RoleAdmin || next == sharedkernel.RoleAdmin {
			return ErrUserRoleNotHeld
		}
		u.role = next
		return nil
	case sharedkernel.RoleCustomer:
		return ErrUserRoleNotHeld
	default:
		return ErrUserRoleNotHeld
	}
}
