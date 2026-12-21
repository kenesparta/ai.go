package domain

import (
	"errors"
	"strings"
	"time"

	"example.com/model/internal/sharedkernel"
)

// StockItemID identifies a StockItem in inventory.
type StockItemID struct {
	value sharedkernel.UUID
}

// NewStockItemID generates a new UUIDv7 StockItemID.
func NewStockItemID() StockItemID {
	return StockItemID{value: sharedkernel.NewUUIDv7()}
}

// ParseStockItemID parses a canonical UUID string into a StockItemID.
func ParseStockItemID(raw string) (StockItemID, error) {
	u, err := sharedkernel.ParseUUID(strings.TrimSpace(raw))
	if err != nil || u.IsZero() {
		return StockItemID{}, sharedkernel.ValidationError{Field: "stock_item_id", Reason: "invalid_format"}
	}
	return StockItemID{value: u}, nil
}

// String returns the canonical UUID string.
func (id StockItemID) String() string { return id.value.String() }

// IsZero reports whether id is unset.
func (id StockItemID) IsZero() bool { return id.value.IsZero() }

// Quantity is inventory's own non-negative whole-unit count (zero allowed; never imports orders).
type Quantity struct {
	value int64
}

// NewQuantity constructs a non-negative inventory quantity.
func NewQuantity(n int64) (Quantity, error) {
	if n < 0 {
		return Quantity{}, sharedkernel.ValidationError{Field: "quantity", Reason: "must_be_non_negative"}
	}
	return Quantity{value: n}, nil
}

// Value returns the integer unit count.
func (q Quantity) Value() int64 { return q.value }

// MovementKind is the direction of an append-only stock movement.
type MovementKind string

const (
	MovementIn  MovementKind = "in"
	MovementOut MovementKind = "out"
)

// StockMovement is an immutable ledger entry with a monotonic append position.
type StockMovement struct {
	Position   int64
	Kind       MovementKind
	Delta      int64
	OccurredAt time.Time
}

// StockSnapshot stores a point-in-time balance and its last included append position.
type StockSnapshot struct {
	Balance      Quantity
	LastPosition int64
}

// StockItem represents an inventory item root.
type StockItem struct {
	id           StockItemID
	name         string
	registeredAt time.Time
}

// RegisterStockItem creates a new StockItem.
func RegisterStockItem(id StockItemID, rawName string, now time.Time) (*StockItem, error) {
	if id.IsZero() {
		return nil, &StockError{Kind: StockErrValidation, cause: sharedkernel.ValidationError{Field: "stock_item_id", Reason: "required"}}
	}
	name, err := sharedkernel.BoundedText("name", rawName, 100)
	if err != nil {
		return nil, &StockError{Kind: StockErrValidation, cause: err}
	}
	if now.IsZero() {
		return nil, &StockError{Kind: StockErrValidation, cause: sharedkernel.ValidationError{Field: "registered_at", Reason: "required"}}
	}
	return &StockItem{id: id, name: name, registeredAt: now.UTC()}, nil
}

// ID returns the StockItemID.
func (s *StockItem) ID() StockItemID { return s.id }

// Name returns the normalized item name.
func (s *StockItem) Name() string { return s.name }

// RegisteredAt returns the UTC registration instant.
func (s *StockItem) RegisteredAt() time.Time { return s.registeredAt }

// StockErrorKind is the closed set of inventory error categories.
type StockErrorKind string

const (
	StockErrValidation        StockErrorKind = "validation"
	StockErrInsufficientStock StockErrorKind = "stock.insufficient"
	StockErrInvalidMovement   StockErrorKind = "stock.invalid_movement"
	StockErrOutOfOrder        StockErrorKind = "stock.out_of_order"
	StockErrOverflow          StockErrorKind = "stock.overflow"
)

// StockError is the typed error for inventory ledger operations.
type StockError struct {
	Kind  StockErrorKind
	cause error
}

// Sentinels for matching with errors.Is.
var (
	ErrInsufficientStock = &StockError{Kind: StockErrInsufficientStock}
	ErrInvalidMovement   = &StockError{Kind: StockErrInvalidMovement}
	ErrOutOfOrder        = &StockError{Kind: StockErrOutOfOrder}
	ErrStockOverflow     = &StockError{Kind: StockErrOverflow}
)

// Code returns the stable error code.
func (e *StockError) Code() string { return string(e.Kind) }

// Error returns a lowercase summary.
func (e *StockError) Error() string { return string(e.Kind) }

// Unwrap returns the underlying cause when present.
func (e *StockError) Unwrap() error { return e.cause }

// Is matches by StockErrorKind.
func (e *StockError) Is(target error) bool {
	var other *StockError
	return errors.As(target, &other) && e.Kind == other.Kind
}

// Balance folds append-only movements strictly after snapshot.LastPosition in ascending position order (DOM-25).
func Balance(snapshot *StockSnapshot, movements []StockMovement) (Quantity, error) {
	var current int64
	var lastPos int64
	if snapshot != nil {
		current = snapshot.Balance.value
		lastPos = snapshot.LastPosition
	}
	for _, m := range movements {
		if m.Position <= lastPos {
			return Quantity{}, ErrOutOfOrder
		}
		if m.Delta <= 0 {
			return Quantity{}, ErrInvalidMovement
		}
		switch m.Kind {
		case MovementIn:
			next, err := sharedkernel.CheckedAddInt64(current, m.Delta)
			if err != nil {
				return Quantity{}, ErrStockOverflow
			}
			current = next
		case MovementOut:
			if m.Delta > current {
				return Quantity{}, ErrInsufficientStock
			}
			current -= m.Delta
		default:
			return Quantity{}, ErrInvalidMovement
		}
		lastPos = m.Position
	}
	return NewQuantity(current)
}
