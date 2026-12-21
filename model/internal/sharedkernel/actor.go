package sharedkernel

import (
	"errors"
	"strings"
)

// ErrNotStaff indicates an actor lacks staff or admin privileges.
var ErrNotStaff = errors.New("actor is not staff")

// UserID identifies a user across bounded contexts without importing accounts.
type UserID struct {
	value UUID
}

// NewUserID generates a new UUIDv7-backed UserID.
func NewUserID() UserID {
	return UserID{value: NewUUIDv7()}
}

// UserIDFromUUID wraps a non-nil UUID as a UserID.
func UserIDFromUUID(u UUID) (UserID, error) {
	if u.IsZero() {
		return UserID{}, ValidationError{Field: "user_id", Reason: "required"}
	}
	return UserID{value: u}, nil
}

// ParseUserID parses a canonical UUID string into a UserID.
func ParseUserID(raw string) (UserID, error) {
	u, err := ParseUUID(strings.TrimSpace(raw))
	if err != nil {
		return UserID{}, ValidationError{Field: "user_id", Reason: "invalid_format"}
	}
	return UserIDFromUUID(u)
}

// UUID returns the underlying UUID value.
func (id UserID) UUID() UUID { return id.value }

// String returns the canonical UUID string.
func (id UserID) String() string { return id.value.String() }

// IsZero reports whether id is unset.
func (id UserID) IsZero() bool { return id.value.IsZero() }

// Role is the closed set of authorization roles.
type Role string

const (
	RoleCustomer Role = "customer"
	RoleStaff    Role = "staff"
	RoleAdmin    Role = "admin"
)

// ParseRole parses a canonical role spelling.
func ParseRole(raw string) (Role, error) {
	switch Role(strings.ToLower(strings.TrimSpace(raw))) {
	case RoleCustomer:
		return RoleCustomer, nil
	case RoleStaff:
		return RoleStaff, nil
	case RoleAdmin:
		return RoleAdmin, nil
	default:
		return "", ValidationError{Field: "role", Reason: "invalid_value"}
	}
}

// IsValid reports whether r is one of the known roles.
func (r Role) IsValid() bool {
	switch r {
	case RoleCustomer, RoleStaff, RoleAdmin:
		return true
	default:
		return false
	}
}

// String returns the canonical snake_case spelling.
func (r Role) String() string { return string(r) }

// Actor represents the authenticated caller passed from adapters to use cases.
type Actor struct {
	ID   UserID
	Role Role
}

// IsZero reports whether the actor lacks an identity or valid role.
func (a Actor) IsZero() bool {
	return a.ID.IsZero() || !a.Role.IsValid()
}

// Staff is a capability token proving the actor holds RoleStaff or RoleAdmin.
// Its unexported field ensures callers must construct it via NewStaff.
type Staff struct {
	actor Actor
}

// NewStaff verifies that actor holds RoleStaff or RoleAdmin before granting Staff capability.
func NewStaff(actor Actor) (Staff, error) {
	if actor.IsZero() {
		return Staff{}, ErrNotStaff
	}
	switch actor.Role {
	case RoleStaff, RoleAdmin:
		return Staff{actor: actor}, nil
	case RoleCustomer:
		return Staff{}, ErrNotStaff
	default:
		return Staff{}, ErrNotStaff
	}
}

// Actor returns the underlying verified Actor.
func (s Staff) Actor() Actor { return s.actor }

// ID returns the verified staff member's UserID.
func (s Staff) ID() UserID { return s.actor.ID }

// IsZero reports whether the Staff capability is uninitialized.
func (s Staff) IsZero() bool { return s.actor.IsZero() }
