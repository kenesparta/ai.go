package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	accountsdomain "example.com/model/internal/accounts/domain"
	"example.com/model/internal/api/auth"
	ordersdomain "example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

const BodyLimit int64 = 64 << 10

// FieldError represents one field-level validation failure in RFC 9457 responses (ADP-28, ADP-29).
type FieldError struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

// Problem is the RFC 9457 problem+json error envelope (ADP-28).
type Problem struct {
	Type   string       `json:"type"`
	Title  string       `json:"title"`
	Status int          `json:"status"`
	Code   string       `json:"code"`
	Fields []FieldError `json:"fields,omitempty"`
}

// APIError is the single HTTP error shape mapped into Problem responses (ADP-04, ADP-05).
type APIError struct {
	Status     int
	Code       string
	Title      string
	Fields     []FieldError
	RetryAfter int
	cause      error
}

// Error implements error without exposing causes.
func (e *APIError) Error() string { return e.Code }

// Unwrap returns any internal cause for structured logging.
func (e *APIError) Unwrap() error { return e.cause }

// ValidationAPIError builds a 422 problem carrying every collected field failure (ADP-29).
func ValidationAPIError(errs []sharedkernel.ValidationError) *APIError {
	fields := make([]FieldError, len(errs))
	for i, ve := range errs {
		fields[i] = FieldError{Field: ve.Field, Reason: ve.Reason}
	}
	return &APIError{
		Status: http.StatusUnprocessableEntity,
		Code:   "validation",
		Title:  "Unprocessable Entity",
		Fields: fields,
	}
}

// FromOrderError maps OrderError exhaustively without a silent domain catch-all (ADP-04).
func FromOrderError(err error) *APIError {
	var oe *ordersdomain.OrderError
	if !errors.As(err, &oe) {
		return &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: err}
	}
	switch oe.Kind {
	case ordersdomain.OrderErrValidation:
		return ValidationAPIError([]sharedkernel.ValidationError{oe.Validation})
	case ordersdomain.OrderErrEmptyOrder, ordersdomain.OrderErrTooManyLines,
		ordersdomain.OrderErrDuplicateLine, ordersdomain.OrderErrUnknownSKU:
		return &APIError{Status: http.StatusUnprocessableEntity, Code: oe.Code(), Title: "Unprocessable Entity"}
	case ordersdomain.OrderErrNotFound, ordersdomain.OrderErrLineNotFound:
		return &APIError{Status: http.StatusNotFound, Code: oe.Code(), Title: "Not Found"}
	case ordersdomain.OrderErrConflict, ordersdomain.OrderErrNotEditable, ordersdomain.OrderErrInvalidTransition:
		return &APIError{Status: http.StatusConflict, Code: oe.Code(), Title: "Conflict"}
	case ordersdomain.OrderErrCorrupt, ordersdomain.OrderErrInfrastructure:
		return &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: oe}
	}
	return &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: oe}
}

// FromUserError maps UserError exhaustively (ADP-04).
func FromUserError(err error) *APIError {
	var ue *accountsdomain.UserError
	if !errors.As(err, &ue) {
		return &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: err}
	}
	switch ue.Kind {
	case accountsdomain.UserErrValidation:
		return ValidationAPIError([]sharedkernel.ValidationError{ue.Validation})
	case accountsdomain.UserErrInvalidCredentials:
		return &APIError{Status: http.StatusUnauthorized, Code: ue.Code(), Title: "Unauthorized"}
	case accountsdomain.UserErrRoleNotHeld:
		return &APIError{Status: http.StatusForbidden, Code: ue.Code(), Title: "Forbidden"}
	case accountsdomain.UserErrNotFound:
		return &APIError{Status: http.StatusNotFound, Code: ue.Code(), Title: "Not Found"}
	case accountsdomain.UserErrEmailTaken, accountsdomain.UserErrConflict,
		accountsdomain.UserErrInvalidTransition, accountsdomain.UserErrRoleUnchanged:
		return &APIError{Status: http.StatusConflict, Code: ue.Code(), Title: "Conflict"}
	case accountsdomain.UserErrCorrupt, accountsdomain.UserErrInfrastructure:
		return &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: ue}
	}
	return &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: ue}
}

// WriteProblem writes an RFC 9457 application/problem+json response and logs 5xx causes once (ADP-05, ADP-28, BP-04).
func WriteProblem(w http.ResponseWriter, r *http.Request, logger *slog.Logger, apiErr *APIError) {
	if apiErr == nil {
		apiErr = &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error"}
	}
	if apiErr.Status >= http.StatusInternalServerError && logger != nil {
		logger.ErrorContext(r.Context(), "request failed",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", apiErr.Status),
			slog.Any("err", apiErr.cause),
		)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(Problem{
		Type:   "about:blank",
		Title:  apiErr.Title,
		Status: apiErr.Status,
		Code:   apiErr.Code,
		Fields: apiErr.Fields,
	})
}

// DecodeJSON enforces Content-Type, http.MaxBytesReader, DisallowUnknownFields and single-object payloads (ADP-03, ADP-06).
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) *APIError {
	if maxBytes <= 0 {
		maxBytes = BodyLimit
	}
	if ct := r.Header.Get("Content-Type"); ct != "" && ct != "application/json" && ct != "application/json; charset=utf-8" {
		return &APIError{Status: http.StatusUnsupportedMediaType, Code: "http.unsupported_media_type", Title: "Unsupported Media Type"}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return &APIError{Status: http.StatusRequestEntityTooLarge, Code: "http.payload_too_large", Title: "Payload Too Large"}
		}
		return &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"}
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"}
	}
	return nil
}

// AuthError maps auth sentinel failures to HTTP status codes.
func AuthError(err error) *APIError {
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		return &APIError{Status: http.StatusUnauthorized, Code: "auth.unauthenticated", Title: "Unauthorized"}
	case errors.Is(err, auth.ErrForbidden):
		return &APIError{Status: http.StatusForbidden, Code: "auth.forbidden", Title: "Forbidden"}
	case errors.Is(err, auth.ErrRateLimitExceeded):
		return &APIError{Status: http.StatusTooManyRequests, Code: "auth.rate_limited", Title: "Too Many Requests"}
	default:
		return &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: err}
	}
}
