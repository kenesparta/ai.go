package domain

import (
	"strings"

	"example.com/model/internal/sharedkernel"
)

// OrderID identifies an Order aggregate. Its zero value is invalid.
type OrderID struct {
	value sharedkernel.UUID
}

// NewOrderID generates a time-ordered UUIDv7 OrderID.
func NewOrderID() OrderID {
	return OrderID{value: sharedkernel.NewUUIDv7()}
}

// OrderIDFromUUID wraps a non-nil UUID as an OrderID.
func OrderIDFromUUID(u sharedkernel.UUID) (OrderID, error) {
	if u.IsZero() {
		return OrderID{}, sharedkernel.ValidationError{Field: "order_id", Reason: "required"}
	}
	return OrderID{value: u}, nil
}

// ParseOrderID parses a canonical UUID string into an OrderID.
func ParseOrderID(raw string) (OrderID, error) {
	u, err := sharedkernel.ParseUUID(strings.TrimSpace(raw))
	if err != nil {
		return OrderID{}, sharedkernel.ValidationError{Field: "order_id", Reason: "invalid_format"}
	}
	return OrderIDFromUUID(u)
}

// UUID returns the underlying UUID value.
func (id OrderID) UUID() sharedkernel.UUID { return id.value }

// String returns the canonical UUID string.
func (id OrderID) String() string { return id.value.String() }

// IsZero reports whether id is unset.
func (id OrderID) IsZero() bool { return id.value.IsZero() }

// InvoiceID identifies a stored invoice PDF file (SEC-23).
type InvoiceID struct {
	value sharedkernel.UUID
}

// NewInvoiceID generates a new UUIDv7 InvoiceID.
func NewInvoiceID() InvoiceID {
	return InvoiceID{value: sharedkernel.NewUUIDv7()}
}

// ParseInvoiceID parses a canonical UUID string into an InvoiceID.
func ParseInvoiceID(raw string) (InvoiceID, error) {
	u, err := sharedkernel.ParseUUID(strings.TrimSpace(raw))
	if err != nil {
		return InvoiceID{}, sharedkernel.ValidationError{Field: "invoice_id", Reason: "invalid_format"}
	}
	if u.IsZero() {
		return InvoiceID{}, sharedkernel.ValidationError{Field: "invoice_id", Reason: "required"}
	}
	return InvoiceID{value: u}, nil
}

// String returns the canonical UUID string.
func (id InvoiceID) String() string { return id.value.String() }

// IsZero reports whether id is unset.
func (id InvoiceID) IsZero() bool { return id.value.IsZero() }
