package domain_test

import (
	"errors"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

var fixedNow = time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)

func validAddress(t *testing.T) domain.DeliveryAddress {
	t.Helper()
	addr, err := domain.NewDeliveryAddress("123 Main St", "Lima", "15001")
	if err != nil {
		t.Fatalf("NewDeliveryAddress() err = %v", err)
	}
	return addr
}

func validLine(t *testing.T, skuRaw string, qty int32, cents int64) domain.OrderLine {
	t.Helper()
	sku, err := domain.ParseSKU(skuRaw)
	if err != nil {
		t.Fatalf("ParseSKU(%q) err = %v", skuRaw, err)
	}
	q, err := domain.NewQuantity(qty)
	if err != nil {
		t.Fatalf("NewQuantity(%d) err = %v", qty, err)
	}
	price, err := domain.NewMoney(cents, domain.CurrencyEUR)
	if err != nil {
		t.Fatalf("NewMoney(%d) err = %v", cents, err)
	}
	line, err := domain.NewOrderLine(sku, q, price)
	if err != nil {
		t.Fatalf("NewOrderLine() err = %v", err)
	}
	return line
}

func orderIn(t *testing.T, status domain.OrderStatus) *domain.Order {
	t.Helper()
	o, err := domain.PlaceOrder(
		domain.NewOrderID(),
		sharedkernel.NewUserID(),
		validAddress(t),
		[]domain.OrderLine{validLine(t, "BOOK-1", 2, 1500)},
		fixedNow,
	)
	if err != nil {
		t.Fatalf("PlaceOrder() err = %v", err)
	}
	switch status {
	case domain.StatusPlaced:
	case domain.StatusConfirmed:
		if err := o.Confirm(fixedNow.Add(time.Minute)); err != nil {
			t.Fatalf("Confirm() err = %v", err)
		}
	case domain.StatusShipped:
		if err := o.Confirm(fixedNow.Add(time.Minute)); err != nil {
			t.Fatalf("Confirm() err = %v", err)
		}
		if err := o.Ship(fixedNow.Add(2 * time.Minute)); err != nil {
			t.Fatalf("Ship() err = %v", err)
		}
	case domain.StatusCancelled:
		if err := o.Cancel(fixedNow.Add(time.Minute)); err != nil {
			t.Fatalf("Cancel() err = %v", err)
		}
	}
	_ = o.TakeEvents()
	return o
}

func TestOrderStateTransitionMatrix(t *testing.T) {
	type step string
	const (
		stepConfirm step = "confirm"
		stepShip    step = "ship"
		stepCancel  step = "cancel"
	)

	expectedNext := func(from domain.OrderStatus, s step) (domain.OrderStatus, bool) {
		switch from {
		case domain.StatusPlaced:
			switch s {
			case stepConfirm:
				return domain.StatusConfirmed, true
			case stepCancel:
				return domain.StatusCancelled, true
			case stepShip:
				return "", false
			}
		case domain.StatusConfirmed:
			switch s {
			case stepShip:
				return domain.StatusShipped, true
			case stepCancel:
				return domain.StatusCancelled, true
			case stepConfirm:
				return "", false
			}
		case domain.StatusShipped, domain.StatusCancelled:
			return "", false
		}
		return "", false
	}

	statuses := []domain.OrderStatus{
		domain.StatusPlaced,
		domain.StatusConfirmed,
		domain.StatusShipped,
		domain.StatusCancelled,
	}
	steps := []step{stepConfirm, stepShip, stepCancel}

	for _, from := range statuses {
		for _, s := range steps {
			t.Run(string(from)+"_"+string(s), func(t *testing.T) {
				o := orderIn(t, from)
				beforeShipped := o.ShippedAt()

				var err error
				switch s {
				case stepConfirm:
					err = o.Confirm(fixedNow.Add(5 * time.Minute))
				case stepShip:
					err = o.Ship(fixedNow.Add(5 * time.Minute))
				case stepCancel:
					err = o.Cancel(fixedNow.Add(5 * time.Minute))
				}

				wantStatus, ok := expectedNext(from, s)
				if ok {
					if err != nil {
						t.Fatalf("step %s from %s err = %v, want nil", s, from, err)
					}
					if o.Status() != wantStatus {
						t.Errorf("Status() = %s, want %s", o.Status(), wantStatus)
					}
					if got := len(o.TakeEvents()); got != 1 {
						t.Errorf("len(TakeEvents()) = %d, want 1", got)
					}
					return
				}

				if !errors.Is(err, domain.ErrOrderInvalidTransition) {
					t.Fatalf("step %s from %s err = %v, want ErrOrderInvalidTransition", s, from, err)
				}
				if o.Status() != from {
					t.Errorf("rejected transition changed status to %s, want %s", o.Status(), from)
				}
				if (beforeShipped == nil) != (o.ShippedAt() == nil) {
					t.Errorf("rejected transition mutated shippedAt")
				}
				if got := len(o.TakeEvents()); got != 0 {
					t.Errorf("rejected transition emitted %d events, want 0", got)
				}
			})
		}
	}
}

func TestOrderLifecycleReferenceModel(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 99))
	for range 200 {
		o := orderIn(t, domain.StatusPlaced)
		modelStatus := domain.StatusPlaced
		for stepIdx := range 8 {
			at := fixedNow.Add(time.Duration(stepIdx+1) * time.Minute)
			choice := rng.IntN(3)
			var err error
			var wantOK bool
			var next domain.OrderStatus
			switch choice {
			case 0:
				err = o.Confirm(at)
				wantOK = modelStatus == domain.StatusPlaced
				next = domain.StatusConfirmed
			case 1:
				err = o.Ship(at)
				wantOK = modelStatus == domain.StatusConfirmed
				next = domain.StatusShipped
			case 2:
				err = o.Cancel(at)
				wantOK = modelStatus == domain.StatusPlaced || modelStatus == domain.StatusConfirmed
				next = domain.StatusCancelled
			}
			if wantOK {
				if err != nil {
					t.Fatalf("expected valid transition from %s, got %v", modelStatus, err)
				}
				modelStatus = next
			} else if !errors.Is(err, domain.ErrOrderInvalidTransition) {
				t.Fatalf("expected ErrOrderInvalidTransition from %s, got %v", modelStatus, err)
			}
			if o.Status() != modelStatus {
				t.Fatalf("status = %s, want %s", o.Status(), modelStatus)
			}
		}
	}
}

func TestNetCentsLargePriceAndStructSize(t *testing.T) {
	got, err := domain.NetCents(math.MaxInt64, 0)
	if err != nil || got != math.MaxInt64 {
		t.Fatalf("NetCents(MaxInt64, 0) = (%d, %v), want (%d, nil)", got, err, int64(math.MaxInt64))
	}
	if size := reflect.TypeOf(domain.Money{}).Size(); size > 24 {
		t.Errorf("Money size = %d bytes, want <= 24 (PRF-04)", size)
	}
}

func FuzzParseSKU(f *testing.F) {
	f.Add("BOOK-1")
	f.Add("  abc-123  ")
	f.Add("")
	f.Add("invalid sku!")
	f.Fuzz(func(t *testing.T, raw string) {
		sku, err := domain.ParseSKU(raw)
		if err == nil {
			if sku.IsZero() {
				t.Fatalf("ParseSKU(%q) returned zero SKU without error", raw)
			}
			again, err2 := domain.ParseSKU(sku.String())
			if err2 != nil || again != sku {
				t.Fatalf("ParseSKU not idempotent for %q", raw)
			}
		}
	})
}
