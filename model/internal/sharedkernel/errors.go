package sharedkernel

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidationError carries a field name and a stable machine-readable reason code.
// It never embeds the rejected input value so secrets or PII cannot leak into responses.
type ValidationError struct {
	Field  string
	Reason string
}

// Error returns a lowercase, punctuation-free summary using codes only.
func (e ValidationError) Error() string {
	return e.Field + ": " + e.Reason
}

// InfraError wraps an infrastructure failure while keeping its cause in Unwrap.
type InfraError struct {
	cause error
}

// NewInfraError constructs an InfraError preserving cause for logging and errors.As/Is.
func NewInfraError(cause error) *InfraError {
	if cause == nil {
		cause = errors.New("unspecified infrastructure error")
	}
	return &InfraError{cause: cause}
}

// Error returns a generic lowercase message without leaking internal driver text.
func (e *InfraError) Error() string {
	return "infrastructure failure"
}

// Unwrap exposes the underlying infrastructure cause.
func (e *InfraError) Unwrap() error {
	return e.cause
}

// BoundedText trims surrounding whitespace, validates UTF-8, rejects control and bidi
// format runes, and verifies that rune length is within 1..=maxRunes.
func BoundedText(field, raw string, maxRunes int) (string, error) {
	if !utf8.ValidString(raw) {
		return "", ValidationError{Field: field, Reason: "invalid_utf8"}
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ValidationError{Field: field, Reason: "required"}
	}
	count := 0
	for _, r := range trimmed {
		if unicode.IsControl(r) || isBidiFormat(r) {
			return "", ValidationError{Field: field, Reason: "invalid_characters"}
		}
		count++
		if count > maxRunes {
			return "", ValidationError{Field: field, Reason: "too_long"}
		}
	}
	return trimmed, nil
}

func isBidiFormat(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F || r == 0x061C
}
