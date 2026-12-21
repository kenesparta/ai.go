package cache_test

import (
	"context"
	"testing"
	"time"

	"example.com/model/internal/api/cache"
	"example.com/model/internal/orders/application/fakes"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

func TestCachedOrderQueriesScopesByOwner(t *testing.T) {
	ctx := context.Background()
	owner := sharedkernel.NewUserID()
	other := sharedkernel.NewUserID()
	sku, _ := domain.ParseSKU("BOOK-1")
	qty, _ := domain.NewQuantity(1)
	price, _ := domain.NewMoney(500, domain.CurrencyUSD)
	addr, _ := domain.NewDeliveryAddress("1 St", "Lima", "15001")
	line, _ := domain.NewOrderLine(sku, qty, price)
	o, err := domain.PlaceOrder(domain.NewOrderID(), owner, addr, []domain.OrderLine{line}, time.Now().UTC())
	if err != nil {
		t.Fatalf("PlaceOrder() err = %v", err)
	}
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
