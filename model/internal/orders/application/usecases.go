package application

import (
	"context"
	"time"

	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

// RequestedLine captures a customer's requested SKU and quantity; prices always come from Catalog.
type RequestedLine struct {
	SKU      domain.SKU
	Quantity domain.Quantity
}

// PlaceOrderCommand carries the caller and validated inputs to place an order.
type PlaceOrderCommand struct {
	Actor   sharedkernel.UserID
	Address domain.DeliveryAddress
	Lines   []RequestedLine
}

// PlaceOrder creates a new customer order using authoritative catalog prices.
type PlaceOrder struct {
	orders  OrderRepository
	catalog Catalog
	now     func() time.Time
}

// NewPlaceOrder constructs a PlaceOrder use case.
func NewPlaceOrder(orders OrderRepository, catalog Catalog) *PlaceOrder {
	return &PlaceOrder{
		orders:  orders,
		catalog: catalog,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

// WithClock pins the clock for deterministic tests.
func (uc *PlaceOrder) WithClock(now func() time.Time) *PlaceOrder {
	uc.now = now
	return uc
}

// Execute validates line count and uniqueness before I/O, quotes prices, builds the Order and persists it.
func (uc *PlaceOrder) Execute(ctx context.Context, cmd PlaceOrderCommand) (domain.OrderID, error) {
	if cmd.Actor.IsZero() {
		return domain.OrderID{}, domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "actor", Reason: "required"})
	}
	if cmd.Address.IsZero() {
		return domain.OrderID{}, domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "address", Reason: "required"})
	}
	if len(cmd.Lines) == 0 {
		return domain.OrderID{}, domain.ErrOrderEmpty
	}
	if len(cmd.Lines) > domain.MaxOrderLines {
		return domain.OrderID{}, domain.ErrOrderTooManyLines
	}

	seen := make(map[domain.SKU]struct{}, len(cmd.Lines))
	skus := make([]domain.SKU, 0, len(cmd.Lines))
	for _, req := range cmd.Lines {
		if req.SKU.IsZero() || req.Quantity.IsZero() {
			return domain.OrderID{}, domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "lines", Reason: "invalid_line"})
		}
		if _, dup := seen[req.SKU]; dup {
			return domain.OrderID{}, domain.ErrOrderDuplicateLine
		}
		seen[req.SKU] = struct{}{}
		skus = append(skus, req.SKU)
	}

	prices, err := uc.catalog.UnitPrices(ctx, skus)
	if err != nil {
		return domain.OrderID{}, err
	}

	orderLines := make([]domain.OrderLine, 0, len(cmd.Lines))
	for _, req := range cmd.Lines {
		unitPrice, ok := prices[req.SKU]
		if !ok {
			return domain.OrderID{}, domain.ErrOrderUnknownSKU
		}
		line, err := domain.NewOrderLine(req.SKU, req.Quantity, unitPrice)
		if err != nil {
			return domain.OrderID{}, domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "lines", Reason: "invalid_line"})
		}
		orderLines = append(orderLines, line)
	}

	id := domain.NewOrderID()
	order, err := domain.PlaceOrder(id, cmd.Actor, cmd.Address, orderLines, uc.now())
	if err != nil {
		return domain.OrderID{}, err
	}
	events := order.TakeEvents()
	if err := uc.orders.Insert(ctx, order, events); err != nil {
		return domain.OrderID{}, err
	}
	return id, nil
}

// CancelOrderCommand carries the owning customer and target order ID.
type CancelOrderCommand struct {
	Actor   sharedkernel.UserID
	OrderID domain.OrderID
}

// CancelOrder cancels an order belonging to the caller.
type CancelOrder struct {
	orders OrderRepository
	now    func() time.Time
}

// NewCancelOrder constructs a CancelOrder use case.
func NewCancelOrder(orders OrderRepository) *CancelOrder {
	return &CancelOrder{
		orders: orders,
		now:    func() time.Time { return time.Now().UTC() },
	}
}

// Execute loads the owner-scoped order, cancels it and runs a revision-guarded update.
func (uc *CancelOrder) Execute(ctx context.Context, cmd CancelOrderCommand) error {
	if cmd.Actor.IsZero() || cmd.OrderID.IsZero() {
		return domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "order_id", Reason: "required"})
	}
	loaded, err := uc.orders.FindByID(ctx, cmd.OrderID, cmd.Actor)
	if err != nil {
		return err
	}
	if loaded == nil {
		return domain.ErrOrderNotFound
	}
	if err := loaded.Order.Cancel(uc.now()); err != nil {
		return err
	}
	return uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents())
}

// ConfirmOrderCommand requires a verified Staff capability (APP-19).
type ConfirmOrderCommand struct {
	Actor   sharedkernel.Staff
	OrderID domain.OrderID
}

// ConfirmOrder confirms a placed order on behalf of a staff member.
type ConfirmOrder struct {
	orders OrderRepository
	now    func() time.Time
}

// NewConfirmOrder constructs a ConfirmOrder use case.
func NewConfirmOrder(orders OrderRepository) *ConfirmOrder {
	return &ConfirmOrder{
		orders: orders,
		now:    func() time.Time { return time.Now().UTC() },
	}
}

// Execute verifies the Staff capability is non-zero, loads unscoped, confirms and persists.
func (uc *ConfirmOrder) Execute(ctx context.Context, cmd ConfirmOrderCommand) error {
	if cmd.Actor.IsZero() {
		return domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "actor", Reason: "staff_required"})
	}
	if cmd.OrderID.IsZero() {
		return domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "order_id", Reason: "required"})
	}
	loaded, err := uc.orders.FindByIDUnscoped(ctx, cmd.OrderID)
	if err != nil {
		return err
	}
	if loaded == nil {
		return domain.ErrOrderNotFound
	}
	if err := loaded.Order.Confirm(uc.now()); err != nil {
		return err
	}
	return uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents())
}

// ShipOutcome distinguishes a newly applied shipment from an idempotent redelivery (APP-20).
type ShipOutcome string

const (
	ShipOutcomeApplied        ShipOutcome = "shipped"
	ShipOutcomeAlreadyShipped ShipOutcome = "already_shipped"
)

// ShipOrderCommand represents a message-driven warehouse dispatch notice.
type ShipOrderCommand struct {
	OrderID   domain.OrderID
	ShippedAt time.Time
}

// ShipOrder marks a confirmed order as shipped idempotently (APP-20).
type ShipOrder struct {
	orders OrderRepository
}

// NewShipOrder constructs a ShipOrder use case.
func NewShipOrder(orders OrderRepository) *ShipOrder {
	return &ShipOrder{orders: orders}
}

// Execute applies shipment once; redelivery on an already-shipped order performs no write.
func (uc *ShipOrder) Execute(ctx context.Context, cmd ShipOrderCommand) (ShipOutcome, error) {
	if cmd.OrderID.IsZero() || cmd.ShippedAt.IsZero() {
		return "", domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "shipped_at", Reason: "required"})
	}
	loaded, err := uc.orders.FindByIDUnscoped(ctx, cmd.OrderID)
	if err != nil {
		return "", err
	}
	if loaded == nil {
		return "", domain.ErrOrderNotFound
	}
	if loaded.Order.Status() == domain.StatusShipped {
		return ShipOutcomeAlreadyShipped, nil
	}
	if err := loaded.Order.Ship(cmd.ShippedAt); err != nil {
		return "", err
	}
	if err := uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents()); err != nil {
		return "", err
	}
	return ShipOutcomeApplied, nil
}
