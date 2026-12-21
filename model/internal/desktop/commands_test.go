package desktop_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"example.com/model/internal/desktop"
	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/application/fakes"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

func TestDesktopCommandsWorkWithoutWindowAndExportAtomically(t *testing.T) {
	ctx := context.Background()
	customer := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleCustomer}
	sku, _ := domain.ParseSKU("BOOK-1")
	price, _ := domain.NewMoney(1200, domain.CurrencyUSD)
	repo := fakes.NewInMemoryOrderRepository()
	cat := fakes.NewInMemoryCatalog(map[domain.SKU]domain.Money{sku: price})

	state := desktop.NewState(desktop.StateDeps{
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		CurrentActor: func() sharedkernel.Actor { return customer },
		PlaceOrder:   application.NewPlaceOrder(repo, cat),
		CancelOrder:  application.NewCancelOrder(repo),
		ConfirmOrder: application.NewConfirmOrder(repo),
		OrderQueries: repo,
	})

	created, err := state.PlaceOrder(ctx, desktop.PlaceOrderRequest{
		Address: desktop.AddressRequest{Street: "123 Main St", City: "Lima", PostalCode: "15001"},
		Lines:   []desktop.LineRequest{{SKU: "BOOK-1", Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("PlaceOrder() err = %v", err)
	}

	// Customer cannot confirm orders.
	err = state.ConfirmOrder(ctx, created.ID)
	var cmdErr *desktop.CommandError
	if !errors.As(err, &cmdErr) || cmdErr.Kind != desktop.ErrKindForbidden {
		t.Errorf("ConfirmOrder(customer) err = %v, want CommandError(forbidden)", err)
	}

	// Atomic export leaves previous contents intact on canceled context.
	dst := filepath.Join(t.TempDir(), "orders.csv")
	if err := os.WriteFile(dst, []byte("previous\n"), 0o600); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	row := application.OrderSummary{
		ID: domain.NewOrderID(), Status: domain.StatusPlaced, TotalCents: 2400,
		Currency: domain.CurrencyUSD, LineCount: 1, PlacedAt: time.Now().UTC(),
	}
	if _, err := desktop.SaveExport(canceledCtx, dst, []application.OrderSummary{row}, nil); err == nil {
		t.Fatal("SaveExport(canceled) unexpectedly succeeded")
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "previous\n" {
		t.Fatalf("canceled export corrupted destination: got %q (%v)", string(data), err)
	}

	var updates int
	resp, err := desktop.SaveExport(ctx, dst, []application.OrderSummary{row}, func(desktop.ExportProgress) {
		updates++
	})
	if err != nil || resp.Written != 1 || updates != 1 {
		t.Fatalf("SaveExport() = (%+v, %v, updates=%d)", resp, err, updates)
	}
}
