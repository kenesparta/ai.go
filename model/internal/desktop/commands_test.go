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

	// A successful export replaces the previous file and reports progress.
	dst := filepath.Join(t.TempDir(), "orders.csv")
	if err := os.WriteFile(dst, []byte("previous\n"), 0o600); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	row := application.OrderSummary{
		ID: domain.NewOrderID(), Status: domain.StatusPlaced, TotalCents: 2400,
		Currency: domain.CurrencyUSD, LineCount: 1, PlacedAt: time.Unix(1, 0).UTC(),
	}
	var updates int
	resp, err := desktop.SaveExport(ctx, dst, []application.OrderSummary{row}, func(desktop.ExportProgress) {
		updates++
	})
	if err != nil || resp.Written != 1 || updates != 1 {
		t.Fatalf("SaveExport() = (%+v, %v, updates=%d)", resp, err, updates)
	}
	want := "id,status,total_cents,currency,line_count,placed_at\n" +
		row.ID.String() + ",placed,2400,usd,1,1970-01-01T00:00:01Z\n"
	if data, err := os.ReadFile(dst); err != nil || string(data) != want {
		t.Fatalf("destination = %q (%v), want %q", data, err, want)
	}
}

func TestSaveExportCancellationPreservesDestination(t *testing.T) {
	row := application.OrderSummary{
		ID: domain.NewOrderID(), Status: domain.StatusPlaced, Currency: domain.CurrencyUSD,
		TotalCents: 2400, LineCount: 1, PlacedAt: time.Unix(1, 0).UTC(),
	}
	for _, tc := range []struct {
		name        string
		rows        []application.OrderSummary
		cancelAfter int64
	}{
		{"before empty export", nil, 0},
		{"before first row", []application.OrderSummary{row}, 0},
		{"between rows", []application.OrderSummary{row, row}, 1},
		{"after last row", []application.OrderSummary{row}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dst := filepath.Join(dir, "orders.csv")
			const previous = "previous\n"
			if err := os.WriteFile(dst, []byte(previous), 0o600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.cancelAfter == 0 {
				cancel()
			}
			_, err := desktop.SaveExport(ctx, dst, tc.rows, func(p desktop.ExportProgress) {
				if p.Written == tc.cancelAfter {
					cancel()
				}
			})
			if !errors.Is(err, context.Canceled) {
				t.Errorf("SaveExport() error = %v, want context.Canceled", err)
			}
			if data, err := os.ReadFile(dst); err != nil || string(data) != previous {
				t.Errorf("destination = %q (%v), want %q", data, err, previous)
			}
			if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
				t.Errorf("export directory = %v (%v), want only orders.csv", files, err)
			}
		})
	}
}
