package application

import (
	"context"
	"time"

	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

// LoadedOrder pairs an Order aggregate with its optimistic-locking revision.
type LoadedOrder struct {
	Order    *domain.Order
	Revision int64
}

// OrderRepository is the write-side port for Order aggregates.
type OrderRepository interface {
	FindByID(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (*LoadedOrder, error)
	FindByIDUnscoped(ctx context.Context, id domain.OrderID) (*LoadedOrder, error)
	Insert(ctx context.Context, order *domain.Order, events []domain.OrderEvent) error
	Update(ctx context.Context, order *domain.Order, expectedRevision int64, events []domain.OrderEvent) error
}

// OrderLineView is a read-side projection of an order line.
type OrderLineView struct {
	SKU            domain.SKU
	Quantity       int32
	UnitPriceCents int64
	Currency       domain.Currency
}

// OrderView is the full read-side projection for a single order.
type OrderView struct {
	ID         domain.OrderID
	CustomerID sharedkernel.UserID
	Status     domain.OrderStatus
	Street     string
	City       string
	PostalCode string
	TotalCents int64
	Currency   domain.Currency
	Lines      []OrderLineView
	PlacedAt   time.Time
	ShippedAt  *time.Time
}

// OrderSummary is the compact read-side projection for lists and exports.
// Fields are ordered from largest alignment to smallest to avoid padding waste (PRF-04).
type OrderSummary struct {
	PlacedAt   time.Time
	Currency   domain.Currency
	Status     domain.OrderStatus
	ID         domain.OrderID
	TotalCents int64
	LineCount  int32
}

// OrderFilter filters customer order listings.
type OrderFilter struct {
	Status *domain.OrderStatus
}

// OrderQueries is the read-side port for Order projections.
type OrderQueries interface {
	FindView(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (*OrderView, error)
	ListForCustomer(ctx context.Context, owner sharedkernel.UserID, filter OrderFilter, page sharedkernel.PageRequest) (sharedkernel.Page[OrderSummary], error)
}

// Catalog provides authoritative unit prices at placement time (owned by orders, APP-17).
type Catalog interface {
	UnitPrices(ctx context.Context, skus []domain.SKU) (map[domain.SKU]domain.Money, error)
}
