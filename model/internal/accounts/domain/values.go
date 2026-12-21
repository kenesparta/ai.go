package domain

import (
	"log/slog"
	"strings"
	"unicode/utf8"

	"example.com/model/internal/sharedkernel"
)

const (
	MaxEmailRunes        = 254
	MinNewPasswordRunes  = 12
	MaxNewPasswordRunes  = 128
	MaxPasswordHashRunes = 512
)

// Email is a normalized lowercase email address.
type Email struct {
	value string
}

// ParseEmail validates structural email invariants and normalizes case and surrounding spaces.
func ParseEmail(raw string) (Email, error) {
	cleaned, err := sharedkernel.BoundedText("email", raw, MaxEmailRunes)
	if err != nil {
		return Email{}, err
	}
	normalized := strings.ToLower(cleaned)
	at := strings.IndexByte(normalized, '@')
	if at <= 0 || at != strings.LastIndexByte(normalized, '@') {
		return Email{}, sharedkernel.ValidationError{Field: "email", Reason: "invalid_format"}
	}
	domainPart := normalized[at+1:]
	if len(domainPart) < 3 || !strings.Contains(domainPart, ".") || strings.HasPrefix(domainPart, ".") || strings.HasSuffix(domainPart, ".") {
		return Email{}, sharedkernel.ValidationError{Field: "email", Reason: "invalid_format"}
	}
	return Email{value: normalized}, nil
}

// String returns the canonical lowercase email.
func (e Email) String() string { return e.value }

// IsZero reports whether e is unset.
func (e Email) IsZero() bool { return e.value == "" }

// PlainPassword holds a raw password and redacts itself in all formatting and slog output (SEC-13).
type PlainPassword struct {
	value string
}

// ParsePlainPassword enforces structural invariants only (non-empty UTF-8, bounded length).
// Policy rules for new passwords live in CheckNewPassword (DOM-04, SEC-07).
func ParsePlainPassword(raw string) (PlainPassword, error) {
	if !utf8.ValidString(raw) {
		return PlainPassword{}, sharedkernel.ValidationError{Field: "password", Reason: "invalid_utf8"}
	}
	n := utf8.RuneCountInString(raw)
	if n == 0 {
		return PlainPassword{}, sharedkernel.ValidationError{Field: "password", Reason: "required"}
	}
	if n > MaxNewPasswordRunes {
		return PlainPassword{}, sharedkernel.ValidationError{Field: "password", Reason: "too_long"}
	}
	return PlainPassword{value: raw}, nil
}

// Expose returns the underlying secret exclusively for password hashing/verification.
func (p PlainPassword) Expose() string { return p.value }

// IsZero reports whether p is unset.
func (p PlainPassword) IsZero() bool { return p.value == "" }

// String redacts the password for fmt.Stringer (SEC-13).
func (PlainPassword) String() string { return "PlainPassword(<redacted>)" }

// GoString redacts the password for %#v formatting (SEC-13).
func (PlainPassword) GoString() string { return "PlainPassword(<redacted>)" }

// LogValue redacts the password for log/slog (SEC-13).
func (PlainPassword) LogValue() slog.Value { return slog.StringValue("PlainPassword(<redacted>)") }

// CheckNewPassword enforces NIST SP 800-63B length-based policy on creation/change paths only (SEC-07, DOM-04).
func CheckNewPassword(p PlainPassword) error {
	n := utf8.RuneCountInString(p.value)
	if n < MinNewPasswordRunes {
		return sharedkernel.ValidationError{Field: "password", Reason: "too_short"}
	}
	if n > MaxNewPasswordRunes {
		return sharedkernel.ValidationError{Field: "password", Reason: "too_long"}
	}
	return nil
}

// PasswordHash holds a stored password hash and redacts itself everywhere (SEC-13).
type PasswordHash struct {
	value string
}

// ParsePasswordHash validates a non-empty stored password hash string.
func ParsePasswordHash(raw string) (PasswordHash, error) {
	cleaned, err := sharedkernel.BoundedText("password_hash", raw, MaxPasswordHashRunes)
	if err != nil {
		return PasswordHash{}, err
	}
	return PasswordHash{value: cleaned}, nil
}

// Expose returns the raw encoded hash for persistence or verification only.
func (h PasswordHash) Expose() string { return h.value }

// IsZero reports whether h is unset.
func (h PasswordHash) IsZero() bool { return h.value == "" }

// String redacts the hash for fmt.Stringer (SEC-13).
func (PasswordHash) String() string { return "PasswordHash(<redacted>)" }

// GoString redacts the hash for %#v formatting (SEC-13).
func (PasswordHash) GoString() string { return "PasswordHash(<redacted>)" }

// LogValue redacts the hash for log/slog (SEC-13).
func (PasswordHash) LogValue() slog.Value { return slog.StringValue("PasswordHash(<redacted>)") }

// UserStatus is the closed lifecycle state enum for User.
type UserStatus string

const (
	UserActive   UserStatus = "active"
	UserDisabled UserStatus = "disabled"
)

// ParseUserStatus parses a canonical UserStatus spelling.
func ParseUserStatus(raw string) (UserStatus, error) {
	switch UserStatus(strings.ToLower(strings.TrimSpace(raw))) {
	case UserActive:
		return UserActive, nil
	case UserDisabled:
		return UserDisabled, nil
	default:
		return "", sharedkernel.ValidationError{Field: "status", Reason: "invalid_value"}
	}
}

// IsValid reports whether s is a known UserStatus.
func (s UserStatus) IsValid() bool {
	switch s {
	case UserActive, UserDisabled:
		return true
	default:
		return false
	}
}

// String returns the canonical snake_case spelling.
func (s UserStatus) String() string { return string(s) }
