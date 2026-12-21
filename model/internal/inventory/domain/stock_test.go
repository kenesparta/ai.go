package domain_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"example.com/model/internal/inventory/domain"
)

func TestBalanceReplaysStrictlyAfterSnapshotAndRejectsNegative(t *testing.T) {
	base, err := domain.NewQuantity(10)
	if err != nil {
		t.Fatalf("NewQuantity() err = %v", err)
	}
	snap := &domain.StockSnapshot{Balance: base, LastPosition: 5}
	now := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

	bal, err := domain.Balance(snap, []domain.StockMovement{
		{Position: 6, Kind: domain.MovementIn, Delta: 4, OccurredAt: now},
		{Position: 7, Kind: domain.MovementOut, Delta: 14, OccurredAt: now},
	})
	if err != nil || bal.Value() != 0 {
		t.Fatalf("Balance() = (%d, %v), want (0, nil)", bal.Value(), err)
	}

	if _, err := domain.Balance(snap, []domain.StockMovement{
		{Position: 5, Kind: domain.MovementIn, Delta: 1, OccurredAt: now},
	}); !errors.Is(err, domain.ErrOutOfOrder) {
		t.Errorf("replayed snapshot position err = %v, want ErrOutOfOrder", err)
	}

	if _, err := domain.Balance(snap, []domain.StockMovement{
		{Position: 6, Kind: domain.MovementOut, Delta: 11, OccurredAt: now},
	}); !errors.Is(err, domain.ErrInsufficientStock) {
		t.Errorf("overdraw err = %v, want ErrInsufficientStock", err)
	}

	if _, err := domain.Balance(snap, []domain.StockMovement{
		{Position: 6, Kind: domain.MovementIn, Delta: math.MaxInt64, OccurredAt: now},
	}); !errors.Is(err, domain.ErrStockOverflow) {
		t.Errorf("overflow err = %v, want ErrStockOverflow", err)
	}
}
