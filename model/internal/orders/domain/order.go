package domain

import (
	"slices"
	"time"

	"example.com/model/internal/sharedkernel"
)

// OrderLine is a child entity keyed by SKU within its Order.
type OrderLine struct {
	sku       SKU
	quantity  Quantity
	unitPrice Money
}

// NewOrderLine constructs a validated OrderLine.
func NewOrderLine(sku SKU, quantity Quantity, unitPrice Money) (OrderLine, error) {
	if sku.IsZero() {
		return OrderLine{}, sharedkernel.ValidationError{Field: "sku", Reason: "required"}
	}
	if quantity.IsZero() {
		return OrderLine{}, sharedkernel.ValidationError{Field: "quantity", Reason: "required"}
	}
	if unitPrice.IsZero() {
		return OrderLine{}, sharedkernel.ValidationError{Field: "unit_price", Reason: "required"}
	}
	if _, err := unitPrice.MulQuantity(quantity); err != nil {
		return OrderLine{}, err
	}
	return OrderLine{sku: sku, quantity: quantity, unitPrice: unitPrice}, nil
}

// SKU returns the line's normalized SKU.
func (l OrderLine) SKU() SKU { return l.sku }

// Quantity returns the line quantity.
func (l OrderLine) Quantity() Quantity { return l.quantity }

// UnitPrice returns the unit price captured at placement.
func (l OrderLine) UnitPrice() Money { return l.unitPrice }

// Subtotal returns unitPrice * quantity using overflow-checked arithmetic.
func (l OrderLine) Subtotal() (Money, error) {
	return l.unitPrice.MulQuantity(l.quantity)
}

// Order is the aggregate root for customer orders.
type Order struct {
	id         OrderID
	customerID sharedkernel.UserID
	status     OrderStatus
	address    DeliveryAddress
	lines      []OrderLine
	placedAt   time.Time
	shippedAt  *time.Time
	events     []OrderEvent
}

// PlaceOrder creates a new placed Order, enforcing all line, currency and total invariants.
func PlaceOrder(
	id OrderID,
	customerID sharedkernel.UserID,
	address DeliveryAddress,
	lines []OrderLine,
	now time.Time,
) (*Order, error) {
	if id.IsZero() {
		return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "order_id", Reason: "required"})
	}
	if customerID.IsZero() {
		return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "customer_id", Reason: "required"})
	}
	if address.IsZero() {
		return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "address", Reason: "required"})
	}
	if now.IsZero() {
		return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "placed_at", Reason: "required"})
	}
	cloned, err := validateLines(lines)
	if err != nil {
		return nil, err
	}
	utcNow := now.UTC()
	o := &Order{
		id:         id,
		customerID: customerID,
		status:     StatusPlaced,
		address:    address,
		lines:      cloned,
		placedAt:   utcNow,
		events: []OrderEvent{
			OrderPlaced{OrderID: id, CustomerID: customerID, OccurredAt: utcNow},
		},
	}
	return o, nil
}

// OrderFromPersistence rehydrates an Order from validated values without recording events.
func OrderFromPersistence(
	id OrderID,
	customerID sharedkernel.UserID,
	status OrderStatus,
	address DeliveryAddress,
	lines []OrderLine,
	placedAt time.Time,
	shippedAt *time.Time,
) (*Order, error) {
	if id.IsZero() || customerID.IsZero() || !status.IsValid() || address.IsZero() || placedAt.IsZero() {
		return nil, NewOrderCorruptError("missing required order field")
	}
	if status == StatusShipped && shippedAt == nil {
		return nil, NewOrderCorruptError("shipped order missing shipped_at")
	}
	if status != StatusShipped && shippedAt != nil {
		return nil, NewOrderCorruptError("non-shipped order has shipped_at")
	}
	cloned, err := validateLines(lines)
	if err != nil {
		return nil, NewOrderCorruptError(err.Error())
	}
	var shipCopy *time.Time
	if shippedAt != nil {
		t := shippedAt.UTC()
		shipCopy = &t
	}
	return &Order{
		id:         id,
		customerID: customerID,
		status:     status,
		address:    address,
		lines:      cloned,
		placedAt:   placedAt.UTC(),
		shippedAt:  shipCopy,
	}, nil
}

func validateLines(lines []OrderLine) ([]OrderLine, error) {
	if len(lines) == 0 {
		return nil, ErrOrderEmpty
	}
	if len(lines) > MaxOrderLines {
		return nil, ErrOrderTooManyLines
	}
	seen := make(map[SKU]struct{}, len(lines))
	currency := lines[0].unitPrice.Currency()
	total, err := NewMoney(0, currency)
	if err != nil {
		return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "currency", Reason: "invalid_value"})
	}
	for _, line := range lines {
		if line.sku.IsZero() || line.quantity.IsZero() || line.unitPrice.IsZero() {
			return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "lines", Reason: "invalid_line"})
		}
		if _, dup := seen[line.sku]; dup {
			return nil, ErrOrderDuplicateLine
		}
		seen[line.sku] = struct{}{}
		sub, err := line.Subtotal()
		if err != nil {
			return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "amount", Reason: "overflow"})
		}
		total, err = total.Add(sub)
		if err != nil {
			return nil, NewOrderValidationError(sharedkernel.ValidationError{Field: "amount", Reason: "invalid_total"})
		}
	}
	_ = total
	return slices.Clone(lines), nil
}

// ID returns the OrderID.
func (o *Order) ID() OrderID { return o.id }

// CustomerID returns the owning customer's UserID.
func (o *Order) CustomerID() sharedkernel.UserID { return o.customerID }

// Status returns the current lifecycle status.
func (o *Order) Status() OrderStatus { return o.status }

// Address returns the delivery address.
func (o *Order) Address() DeliveryAddress { return o.address }

// Lines returns a defensive copy of the order's lines.
func (o *Order) Lines() []OrderLine { return slices.Clone(o.lines) }

// PlacedAt returns the UTC placement instant.
func (o *Order) PlacedAt() time.Time { return o.placedAt }

// ShippedAt returns a copy of the UTC shipment instant when shipped, or nil otherwise.
func (o *Order) ShippedAt() *time.Time {
	if o.shippedAt == nil {
		return nil
	}
	t := *o.shippedAt
	return &t
}

// Total computes the order total on read (DOM-14).
func (o *Order) Total() Money {
	total := Money{cents: 0, currency: o.lines[0].unitPrice.Currency()}
	for _, line := range o.lines {
		sub, err := line.Subtotal()
		if err != nil {
			panic("orders: invariant violated on stored order total")
		}
		total, err = total.Add(sub)
		if err != nil {
			panic("orders: invariant violated on stored order total")
		}
	}
	return total
}

// Confirm transitions a Placed order to Confirmed.
func (o *Order) Confirm(now time.Time) error {
	if now.IsZero() {
		return NewOrderValidationError(sharedkernel.ValidationError{Field: "occurred_at", Reason: "required"})
	}
	if err := o.advanceTo(StatusConfirmed); err != nil {
		return err
	}
	o.events = append(o.events, OrderConfirmed{OrderID: o.id, OccurredAt: now.UTC()})
	return nil
}

// Ship transitions a Confirmed order to Shipped and records shippedAt.
func (o *Order) Ship(now time.Time) error {
	if now.IsZero() {
		return NewOrderValidationError(sharedkernel.ValidationError{Field: "shipped_at", Reason: "required"})
	}
	if err := o.advanceTo(StatusShipped); err != nil {
		return err
	}
	utcNow := now.UTC()
	o.shippedAt = &utcNow
	o.events = append(o.events, OrderShipped{OrderID: o.id, OccurredAt: utcNow})
	return nil
}

// Cancel transitions a Placed or Confirmed order to Cancelled.
func (o *Order) Cancel(now time.Time) error {
	if now.IsZero() {
		return NewOrderValidationError(sharedkernel.ValidationError{Field: "occurred_at", Reason: "required"})
	}
	if err := o.advanceTo(StatusCancelled); err != nil {
		return err
	}
	o.events = append(o.events, OrderCancelled{OrderID: o.id, OccurredAt: now.UTC()})
	return nil
}

func (o *Order) advanceTo(next OrderStatus) error {
	valid := false
	switch o.status {
	case StatusPlaced:
		valid = next == StatusConfirmed || next == StatusCancelled
	case StatusConfirmed:
		valid = next == StatusShipped || next == StatusCancelled
	case StatusShipped, StatusCancelled:
		valid = false
	}
	if !valid {
		return NewOrderTransitionError(o.status, next)
	}
	o.status = next
	return nil
}

// ChangeQuantity updates one line's quantity while the order is Placed, leaving state unchanged on error.
func (o *Order) ChangeQuantity(sku SKU, qty Quantity) error {
	if o.status != StatusPlaced {
		return ErrOrderNotEditable
	}
	if sku.IsZero() || qty.IsZero() {
		return NewOrderValidationError(sharedkernel.ValidationError{Field: "line", Reason: "required"})
	}
	idx := -1
	for i, line := range o.lines {
		if line.sku == sku {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrOrderLineNotFound
	}
	candidate := slices.Clone(o.lines)
	updated, err := NewOrderLine(sku, qty, candidate[idx].unitPrice)
	if err != nil {
		return NewOrderValidationError(sharedkernel.ValidationError{Field: "quantity", Reason: "overflow"})
	}
	candidate[idx] = updated
	validated, err := validateLines(candidate)
	if err != nil {
		return err
	}
	o.lines = validated
	return nil
}

// RemoveLine removes a line by SKU while the order is Placed, rejecting removal of the last line.
func (o *Order) RemoveLine(sku SKU) error {
	if o.status != StatusPlaced {
		return ErrOrderNotEditable
	}
	idx := -1
	for i, line := range o.lines {
		if line.sku == sku {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrOrderLineNotFound
	}
	if len(o.lines) == 1 {
		return ErrOrderEmpty
	}
	o.lines = slices.Delete(slices.Clone(o.lines), idx, idx+1)
	return nil
}

// TakeEvents drains and returns recorded domain events.
func (o *Order) TakeEvents() []OrderEvent {
	if len(o.events) == 0 {
		return nil
	}
	drained := o.events
	o.events = nil
	return drained
}
