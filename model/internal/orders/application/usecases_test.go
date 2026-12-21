package application_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/application/fakes"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

var fixedNow = time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

func TestPlaceConfirmShipIdempotentAndOwnerScoping(t *testing.T) {
	ctx := context.Background()
	sku, _ := domain.ParseSKU("BOOK-1")
	qty, _ := domain.NewQuantity(2)
	price, _ := domain.NewMoney(1200, domain.CurrencyEUR)
	addr, _ := domain.NewDeliveryAddress("123 Main St", "Lima", "15001")

	repo := fakes.NewInMemoryOrderRepository()
	cat := fakes.NewInMemoryCatalog(map[domain.SKU]domain.Money{sku: price})

	owner := sharedkernel.NewUserID()
	other := sharedkernel.NewUserID()
	staffActor, err := sharedkernel.NewStaff(sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleStaff})
	if err != nil {
		t.Fatalf("NewStaff() err = %v", err)
	}

	place := application.NewPlaceOrder(repo, cat).WithClock(func() time.Time { return fixedNow })
	orderID, err := place.Execute(ctx, application.PlaceOrderCommand{
		Actor:   owner,
		Address: addr,
		Lines:   []application.RequestedLine{{SKU: sku, Quantity: qty}},
	})
	if err != nil {
		t.Fatalf("PlaceOrder() err = %v", err)
	}

	// Non-owner cancellation must appear as NotFound.
	cancel := application.NewCancelOrder(repo)
	if err := cancel.Execute(ctx, application.CancelOrderCommand{Actor: other, OrderID: orderID}); !errors.Is(err, domain.ErrOrderNotFound) {
		t.Errorf("CancelOrder(other) err = %v, want ErrOrderNotFound", err)
	}

	// Zero Staff capability is rejected.
	confirm := application.NewConfirmOrder(repo)
	if err := confirm.Execute(ctx, application.ConfirmOrderCommand{OrderID: orderID}); !errors.Is(err, domain.ErrOrderValidation) {
		t.Errorf("ConfirmOrder(zero staff) err = %v, want ErrOrderValidation", err)
	}
	if err := confirm.Execute(ctx, application.ConfirmOrderCommand{Actor: staffActor, OrderID: orderID}); err != nil {
		t.Fatalf("ConfirmOrder() err = %v", err)
	}

	// Message-driven ShipOrder is idempotent and preserves first shippedAt.
	ship := application.NewShipOrder(repo)
	firstShip := fixedNow.Add(time.Hour)
	out1, err := ship.Execute(ctx, application.ShipOrderCommand{OrderID: orderID, ShippedAt: firstShip})
	if err != nil || out1 != application.ShipOutcomeApplied {
		t.Fatalf("first ShipOrder = (%q, %v), want (shipped, nil)", out1, err)
	}
	out2, err := ship.Execute(ctx, application.ShipOrderCommand{OrderID: orderID, ShippedAt: firstShip.Add(time.Hour)})
	if err != nil || out2 != application.ShipOutcomeAlreadyShipped {
		t.Fatalf("second ShipOrder = (%q, %v), want (already_shipped, nil)", out2, err)
	}
	loaded, err := repo.FindByIDUnscoped(ctx, orderID)
	if err != nil || loaded == nil || loaded.Order.ShippedAt() == nil || !loaded.Order.ShippedAt().Equal(firstShip) {
		t.Fatalf("ShippedAt after retry = %v, want %v", loaded.Order.ShippedAt(), firstShip)
	}
}

func TestOrderSummarySizeLock(t *testing.T) {
	if sz := reflect.TypeOf(application.OrderSummary{}).Size(); sz > 88 {
		t.Errorf("OrderSummary size = %d bytes, want <= 88 (PRF-04)", sz)
	}
}
