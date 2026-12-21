package fakes

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

type storedOrder struct {
	order    *domain.Order
	revision int64
}

// InMemoryOrderRepository is a concurrency-safe fake implementing OrderRepository and OrderQueries.
type InMemoryOrderRepository struct {
	mu     sync.Mutex
	orders map[domain.OrderID]storedOrder
	events []domain.OrderEvent
}

// NewInMemoryOrderRepository initializes a repository optionally seeded with orders.
func NewInMemoryOrderRepository(seed ...*domain.Order) *InMemoryOrderRepository {
	r := &InMemoryOrderRepository{orders: make(map[domain.OrderID]storedOrder, len(seed))}
	for _, o := range seed {
		r.orders[o.ID()] = storedOrder{order: cloneOrder(o), revision: 0}
	}
	return r
}

func cloneOrder(o *domain.Order) *domain.Order {
	c, err := domain.OrderFromPersistence(
		o.ID(),
		o.CustomerID(),
		o.Status(),
		o.Address(),
		o.Lines(),
		o.PlacedAt(),
		o.ShippedAt(),
	)
	if err != nil {
		panic("fakes: valid order failed round-trip clone: " + err.Error())
	}
	return c
}

// FindByID returns the order only when owned by owner.
func (r *InMemoryOrderRepository) FindByID(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (*application.LoadedOrder, error) {
	if err := ctx.Err(); err != nil {
		return nil, domain.NewOrderInfraError(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.orders[id]
	if !ok || rec.order.CustomerID() != owner {
		return nil, nil
	}
	return &application.LoadedOrder{Order: cloneOrder(rec.order), Revision: rec.revision}, nil
}

// FindByIDUnscoped returns the order regardless of owner.
func (r *InMemoryOrderRepository) FindByIDUnscoped(ctx context.Context, id domain.OrderID) (*application.LoadedOrder, error) {
	if err := ctx.Err(); err != nil {
		return nil, domain.NewOrderInfraError(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.orders[id]
	if !ok {
		return nil, nil
	}
	return &application.LoadedOrder{Order: cloneOrder(rec.order), Revision: rec.revision}, nil
}

// Insert stores a new order and records its events, returning Conflict on duplicate ID.
func (r *InMemoryOrderRepository) Insert(ctx context.Context, order *domain.Order, events []domain.OrderEvent) error {
	if err := ctx.Err(); err != nil {
		return domain.NewOrderInfraError(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.orders[order.ID()]; exists {
		return domain.ErrOrderConflict
	}
	r.orders[order.ID()] = storedOrder{order: cloneOrder(order), revision: 0}
	r.events = append(r.events, events...)
	return nil
}

// Update mirrors the conditional SQL update checking ID, owner and expected revision.
func (r *InMemoryOrderRepository) Update(ctx context.Context, order *domain.Order, expectedRevision int64, events []domain.OrderEvent) error {
	if err := ctx.Err(); err != nil {
		return domain.NewOrderInfraError(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, exists := r.orders[order.ID()]
	if !exists || rec.order.CustomerID() != order.CustomerID() || rec.revision != expectedRevision {
		return domain.ErrOrderConflict
	}
	r.orders[order.ID()] = storedOrder{order: cloneOrder(order), revision: rec.revision + 1}
	r.events = append(r.events, events...)
	return nil
}

// FindView implements OrderQueries.FindView for owner-scoped read tests.
func (r *InMemoryOrderRepository) FindView(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (*application.OrderView, error) {
	loaded, err := r.FindByID(ctx, id, owner)
	if err != nil || loaded == nil {
		return nil, err
	}
	return toOrderView(loaded.Order), nil
}

// ListForCustomer implements OrderQueries.ListForCustomer from a single locked snapshot.
func (r *InMemoryOrderRepository) ListForCustomer(
	ctx context.Context,
	owner sharedkernel.UserID,
	filter application.OrderFilter,
	page sharedkernel.PageRequest,
) (sharedkernel.Page[application.OrderSummary], error) {
	if err := ctx.Err(); err != nil {
		return sharedkernel.Page[application.OrderSummary]{}, domain.NewOrderInfraError(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	var matched []application.OrderSummary
	for _, rec := range r.orders {
		o := rec.order
		if o.CustomerID() != owner {
			continue
		}
		if filter.Status != nil && o.Status() != *filter.Status {
			continue
		}
		total := o.Total()
		lines := o.Lines()
		matched = append(matched, application.OrderSummary{
			ID:         o.ID(),
			Status:     o.Status(),
			TotalCents: total.Cents(),
			Currency:   total.Currency(),
			LineCount:  int32(len(lines)), //nolint:gosec // MaxOrderLines is 50
			PlacedAt:   o.PlacedAt(),
		})
	}
	slices.SortFunc(matched, func(a, b application.OrderSummary) int {
		if c := b.PlacedAt.Compare(a.PlacedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.ID.String(), a.ID.String())
	})
	total := int64(len(matched))
	start := int(page.Offset())
	if start >= len(matched) {
		return sharedkernel.Page[application.OrderSummary]{Items: nil, Total: total}, nil
	}
	end := min(start+int(page.Limit()), len(matched))
	return sharedkernel.Page[application.OrderSummary]{
		Items: slices.Clone(matched[start:end]),
		Total: total,
	}, nil
}

// RecordedEvents returns a snapshot of all persisted domain events for test assertions.
func (r *InMemoryOrderRepository) RecordedEvents() []domain.OrderEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.events)
}

func toOrderView(o *domain.Order) *application.OrderView {
	lines := o.Lines()
	viewLines := make([]application.OrderLineView, len(lines))
	for i, l := range lines {
		viewLines[i] = application.OrderLineView{
			SKU:            l.SKU(),
			Quantity:       l.Quantity().Value(),
			UnitPriceCents: l.UnitPrice().Cents(),
			Currency:       l.UnitPrice().Currency(),
		}
	}
	total := o.Total()
	return &application.OrderView{
		ID:         o.ID(),
		CustomerID: o.CustomerID(),
		Status:     o.Status(),
		Street:     o.Address().Street(),
		City:       o.Address().City(),
		PostalCode: o.Address().PostalCode(),
		TotalCents: total.Cents(),
		Currency:   total.Currency(),
		Lines:      viewLines,
		PlacedAt:   o.PlacedAt(),
		ShippedAt:  o.ShippedAt(),
	}
}

// InMemoryCatalog is a concurrency-safe fake implementing application.Catalog.
type InMemoryCatalog struct {
	mu     sync.RWMutex
	prices map[domain.SKU]domain.Money
}

// NewInMemoryCatalog creates a catalog seeded with unit prices.
func NewInMemoryCatalog(prices map[domain.SKU]domain.Money) *InMemoryCatalog {
	cp := make(map[domain.SKU]domain.Money, len(prices))
	for k, v := range prices {
		cp[k] = v
	}
	return &InMemoryCatalog{prices: cp}
}

// UnitPrices returns a snapshot map of prices for every requested SKU present in the catalog.
func (c *InMemoryCatalog) UnitPrices(ctx context.Context, skus []domain.SKU) (map[domain.SKU]domain.Money, error) {
	if err := ctx.Err(); err != nil {
		return nil, domain.NewOrderInfraError(err)
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make(map[domain.SKU]domain.Money, len(skus))
	for _, sku := range skus {
		if price, ok := c.prices[sku]; ok {
			out[sku] = price
		}
	}
	return out, nil
}
