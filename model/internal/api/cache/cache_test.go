package cache_test

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"example.com/model/internal/api/cache"
	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/application/fakes"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

func placedOrder(t *testing.T) *domain.Order {
	t.Helper()
	owner := sharedkernel.NewUserID()
	sku, _ := domain.ParseSKU("BOOK-1")
	qty, _ := domain.NewQuantity(1)
	price, _ := domain.NewMoney(500, domain.CurrencyUSD)
	addr, _ := domain.NewDeliveryAddress("1 St", "Lima", "15001")
	line, _ := domain.NewOrderLine(sku, qty, price)
	o, err := domain.PlaceOrder(domain.NewOrderID(), owner, addr, []domain.OrderLine{line}, time.Unix(100, 0).UTC())
	if err != nil {
		t.Fatalf("PlaceOrder() err = %v", err)
	}
	return o
}

func TestCachedOrderQueriesScopesByOwner(t *testing.T) {
	ctx := context.Background()
	o := placedOrder(t)
	owner := o.CustomerID()
	other := sharedkernel.NewUserID()
	repo := fakes.NewInMemoryOrderRepository(o)
	cached := cache.NewCachedOrderQueries(repo, 16, time.Minute)

	got, err := cached.FindView(ctx, o.ID(), owner)
	if err != nil || got == nil {
		t.Fatalf("FindView(owner) = (%v, %v), want view", got, err)
	}
	gotOther, err := cached.FindView(ctx, o.ID(), other)
	if err != nil || gotOther != nil {
		t.Fatalf("FindView(other) = (%v, %v), want (nil, nil)", gotOther, err)
	}
}

type blockedQueries struct {
	application.OrderQueries
	release <-chan struct{}
	reads   atomic.Int32
}

func (q *blockedQueries) FindView(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (*application.OrderView, error) {
	q.reads.Add(1)
	<-q.release
	return q.OrderQueries.FindView(ctx, id, owner)
}

func TestCachedOrderQueriesIsolatesCoalescedReadsAndHits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o := placedOrder(t)
		if err := o.Confirm(o.PlacedAt().Add(time.Minute)); err != nil {
			t.Fatalf("Confirm() err = %v", err)
		}
		shippedAt := o.PlacedAt().Add(time.Hour)
		if err := o.Ship(shippedAt); err != nil {
			t.Fatalf("Ship() err = %v", err)
		}
		release := make(chan struct{})
		store := &blockedQueries{OrderQueries: fakes.NewInMemoryOrderRepository(o), release: release}
		cached := cache.NewCachedOrderQueries(store, 16, time.Minute)

		readAndMutate := func() {
			view, err := cached.FindView(context.Background(), o.ID(), o.CustomerID())
			if err != nil || view == nil || len(view.Lines) != 1 || view.ShippedAt == nil {
				t.Errorf("FindView() = (%v, %v), want one shipped line and nil error", view, err)
				return
			}
			if view.Status != domain.StatusShipped || view.Lines[0].Quantity != 1 || !view.ShippedAt.Equal(shippedAt) {
				t.Errorf("FindView() = (%v, %d, %v), want (shipped, 1, %v)", view.Status, view.Lines[0].Quantity, *view.ShippedAt, shippedAt)
			}
			view.Status = domain.StatusCancelled
			view.Lines[0].Quantity = 2
			*view.ShippedAt = time.Time{}
		}

		// Hold the first read until all other callers have joined the same miss.
		for range 3 {
			go readAndMutate()
		}
		synctest.Wait()
		close(release)
		synctest.Wait()
		readAndMutate()
		readAndMutate()
		if got := store.reads.Load(); got != 1 {
			t.Errorf("underlying reads = %d, want 1", got)
		}
	})
}
