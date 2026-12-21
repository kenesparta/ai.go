package domain

import (
	"errors"

	"example.com/model/internal/sharedkernel"
)

// UserErrorKind is the closed set of accounts error kinds.
type UserErrorKind string

const (
	UserErrValidation         UserErrorKind = "validation"
	UserErrEmailTaken         UserErrorKind = "user.email_taken"
	UserErrInvalidCredentials UserErrorKind = "user.invalid_credentials" //nolint:gosec // error code constant, not a credential
	UserErrInvalidTransition  UserErrorKind = "user.invalid_transition"
	UserErrRoleNotHeld        UserErrorKind = "user.role_not_held"
	UserErrRoleUnchanged      UserErrorKind = "user.role_unchanged"
	UserErrNotFound           UserErrorKind = "user.not_found"
	UserErrConflict           UserErrorKind = "user.conflict"
	UserErrCorrupt            UserErrorKind = "user.corrupt"
	UserErrInfrastructure     UserErrorKind = "user.infrastructure"
)

// UserError is the single typed error for accounts domain, ports and use cases.
type UserError struct {
	Kind       UserErrorKind
	Validation sharedkernel.ValidationError
	Detail     string
	cause      error
}

// Sentinels for matching with errors.Is.
var (
	ErrUserValidation         = &UserError{Kind: UserErrValidation}
	ErrUserEmailTaken         = &UserError{Kind: UserErrEmailTaken}
	ErrUserInvalidCredentials = &UserError{Kind: UserErrInvalidCredentials}
	ErrUserInvalidTransition  = &UserError{Kind: UserErrInvalidTransition}
	ErrUserRoleNotHeld        = &UserError{Kind: UserErrRoleNotHeld}
	ErrUserRoleUnchanged      = &UserError{Kind: UserErrRoleUnchanged}
	ErrUserNotFound           = &UserError{Kind: UserErrNotFound}
	ErrUserConflict           = &UserError{Kind: UserErrConflict}
	ErrUserCorrupt            = &UserError{Kind: UserErrCorrupt}
	ErrUserInfrastructure     = &UserError{Kind: UserErrInfrastructure}
)

// NewUserValidationError wraps a ValidationError as a UserError.
func NewUserValidationError(v sharedkernel.ValidationError) *UserError {
	return &UserError{Kind: UserErrValidation, Validation: v, cause: v}
}

// NewUserCorruptError reports an inconsistent persisted User row.
func NewUserCorruptError(detail string) *UserError {
	return &UserError{Kind: UserErrCorrupt, Detail: detail}
}

// NewUserInfraError wraps an infrastructure error in UserError.
func NewUserInfraError(cause error) *UserError {
	return &UserError{Kind: UserErrInfrastructure, cause: sharedkernel.NewInfraError(cause)}
}

// Code returns the stable machine-readable error code.
func (e *UserError) Code() string {
	switch e.Kind {
	case UserErrValidation:
		return "validation"
	case UserErrEmailTaken:
		return "user.email_taken"
	case UserErrInvalidCredentials:
		return "user.invalid_credentials"
	case UserErrInvalidTransition:
		return "user.invalid_transition"
	case UserErrRoleNotHeld:
		return "user.role_not_held"
	case UserErrRoleUnchanged:
		return "user.role_unchanged"
	case UserErrNotFound:
		return "user.not_found"
	case UserErrConflict:
		return "user.conflict"
	case UserErrCorrupt:
		return "user.corrupt"
	case UserErrInfrastructure:
		return "user.infrastructure"
	}
	return "user.infrastructure"
}

// Error returns a lowercase message without trailing punctuation.
func (e *UserError) Error() string {
	switch e.Kind {
	case UserErrValidation:
		return e.Validation.Error()
	case UserErrEmailTaken:
		return "email address is already registered"
	case UserErrInvalidCredentials:
		return "invalid credentials"
	case UserErrInvalidTransition:
		return "invalid user state transition"
	case UserErrRoleNotHeld:
		return "caller cannot grant requested role"
	case UserErrRoleUnchanged:
		return "user already holds requested role"
	case UserErrNotFound:
		return "user not found"
	case UserErrConflict:
		return "user was modified concurrently"
	case UserErrCorrupt:
		if e.Detail != "" {
			return "stored user is inconsistent: " + e.Detail
		}
		return "stored user is inconsistent"
	case UserErrInfrastructure:
		return "infrastructure failure"
	}
	return "infrastructure failure"
}

// Unwrap returns the underlying cause when present.
func (e *UserError) Unwrap() error { return e.cause }

// Is matches sentinel UserError values by Kind.
func (e *UserError) Is(target error) bool {
	var other *UserError
	return errors.As(target, &other) && e.Kind == other.Kind
}
