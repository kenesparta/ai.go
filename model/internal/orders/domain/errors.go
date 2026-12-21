package domain

import (
	"errors"
	"fmt"

	"example.com/model/internal/sharedkernel"
)

// OrderErrorKind is the closed set of Order domain, repository and use-case errors.
type OrderErrorKind string

const (
	OrderErrValidation        OrderErrorKind = "validation"
	OrderErrEmptyOrder        OrderErrorKind = "order.empty"
	OrderErrTooManyLines      OrderErrorKind = "order.too_many_lines"
	OrderErrDuplicateLine     OrderErrorKind = "order.duplicate_line"
	OrderErrLineNotFound      OrderErrorKind = "order.line_not_found"
	OrderErrUnknownSKU        OrderErrorKind = "order.unknown_sku"
	OrderErrNotEditable       OrderErrorKind = "order.not_editable"
	OrderErrInvalidTransition OrderErrorKind = "order.invalid_transition"
	OrderErrNotFound          OrderErrorKind = "order.not_found"
	OrderErrConflict          OrderErrorKind = "order.conflict"
	OrderErrCorrupt           OrderErrorKind = "order.corrupt"
	OrderErrInfrastructure    OrderErrorKind = "order.infrastructure"
)

// OrderError is the single typed error shared by the orders domain, ports and use cases.
type OrderError struct {
	Kind       OrderErrorKind
	Validation sharedkernel.ValidationError
	From       OrderStatus
	To         OrderStatus
	Detail     string
	cause      error
}

// Sentinel errors for matching with errors.Is.
var (
	ErrOrderValidation        = &OrderError{Kind: OrderErrValidation}
	ErrOrderEmpty             = &OrderError{Kind: OrderErrEmptyOrder}
	ErrOrderTooManyLines      = &OrderError{Kind: OrderErrTooManyLines}
	ErrOrderDuplicateLine     = &OrderError{Kind: OrderErrDuplicateLine}
	ErrOrderLineNotFound      = &OrderError{Kind: OrderErrLineNotFound}
	ErrOrderUnknownSKU        = &OrderError{Kind: OrderErrUnknownSKU}
	ErrOrderNotEditable       = &OrderError{Kind: OrderErrNotEditable}
	ErrOrderInvalidTransition = &OrderError{Kind: OrderErrInvalidTransition}
	ErrOrderNotFound          = &OrderError{Kind: OrderErrNotFound}
	ErrOrderConflict          = &OrderError{Kind: OrderErrConflict}
	ErrOrderCorrupt           = &OrderError{Kind: OrderErrCorrupt}
	ErrOrderInfrastructure    = &OrderError{Kind: OrderErrInfrastructure}
)

// NewOrderValidationError wraps a ValidationError as an OrderError.
func NewOrderValidationError(v sharedkernel.ValidationError) *OrderError {
	return &OrderError{Kind: OrderErrValidation, Validation: v, cause: v}
}

// NewOrderTransitionError reports an invalid lifecycle transition.
func NewOrderTransitionError(from, to OrderStatus) *OrderError {
	return &OrderError{Kind: OrderErrInvalidTransition, From: from, To: to}
}

// NewOrderCorruptError reports a persisted row that violates a structural invariant.
func NewOrderCorruptError(detail string) *OrderError {
	return &OrderError{Kind: OrderErrCorrupt, Detail: detail}
}

// NewOrderInfraError wraps an infrastructure failure in OrderError.
func NewOrderInfraError(cause error) *OrderError {
	return &OrderError{Kind: OrderErrInfrastructure, cause: sharedkernel.NewInfraError(cause)}
}

// Code returns the stable machine-readable error code for wire responses.
func (e *OrderError) Code() string {
	switch e.Kind {
	case OrderErrValidation:
		return "validation"
	case OrderErrEmptyOrder:
		return "order.empty"
	case OrderErrTooManyLines:
		return "order.too_many_lines"
	case OrderErrDuplicateLine:
		return "order.duplicate_line"
	case OrderErrLineNotFound:
		return "order.line_not_found"
	case OrderErrUnknownSKU:
		return "order.unknown_sku"
	case OrderErrNotEditable:
		return "order.not_editable"
	case OrderErrInvalidTransition:
		return "order.invalid_transition"
	case OrderErrNotFound:
		return "order.not_found"
	case OrderErrConflict:
		return "order.conflict"
	case OrderErrCorrupt:
		return "order.corrupt"
	case OrderErrInfrastructure:
		return "order.infrastructure"
	}
	return "order.infrastructure"
}

// Error returns a lowercase message without trailing punctuation or wrapped cause text.
func (e *OrderError) Error() string {
	switch e.Kind {
	case OrderErrValidation:
		return e.Validation.Error()
	case OrderErrEmptyOrder:
		return "order must contain at least one line"
	case OrderErrTooManyLines:
		return "order exceeds maximum line count"
	case OrderErrDuplicateLine:
		return "order contains duplicate sku"
	case OrderErrLineNotFound:
		return "order line not found"
	case OrderErrUnknownSKU:
		return "unknown sku in catalog"
	case OrderErrNotEditable:
		return "order is no longer editable"
	case OrderErrInvalidTransition:
		return fmt.Sprintf("order cannot move from %s to %s", e.From, e.To)
	case OrderErrNotFound:
		return "order not found"
	case OrderErrConflict:
		return "order was modified concurrently or is in an unexpected state"
	case OrderErrCorrupt:
		if e.Detail != "" {
			return "stored order is inconsistent: " + e.Detail
		}
		return "stored order is inconsistent"
	case OrderErrInfrastructure:
		return "infrastructure failure"
	}
	return "infrastructure failure"
}

// Unwrap returns the underlying cause when present.
func (e *OrderError) Unwrap() error { return e.cause }

// Is matches sentinel OrderError values by Kind.
func (e *OrderError) Is(target error) bool {
	var other *OrderError
	if !errors.As(target, &other) {
		return false
	}
	return e.Kind == other.Kind
}
