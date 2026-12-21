package domain

import (
	"math/big"

	"example.com/model/internal/sharedkernel"
)

// LineDiscount applies a percentage discount (0..=100) to one SKU.
type LineDiscount struct {
	SKU     SKU
	Percent uint8
}

// NetCents applies a percentage discount (0..=100) using widened integer math, rounding down per line.
func NetCents(grossCents int64, percent uint8) (int64, error) {
	if grossCents < 0 || percent > 100 {
		return 0, sharedkernel.ValidationError{Field: "discount", Reason: "out_of_range"}
	}
	keep := int64(100 - percent)
	wide := new(big.Int).Mul(big.NewInt(grossCents), big.NewInt(keep))
	wide.Quo(wide, big.NewInt(100))
	if !wide.IsInt64() {
		return 0, sharedkernel.ValidationError{Field: "amount", Reason: "overflow"}
	}
	return wide.Int64(), nil
}

// DiscountedTotal is a pure domain service computing the total after per-line discounts.
// It rejects duplicate discount SKUs and SKUs not present on the order (DOM-16).
func DiscountedTotal(order *Order, discounts []LineDiscount) (Money, error) {
	if order == nil {
		return Money{}, NewOrderValidationError(sharedkernel.ValidationError{Field: "order", Reason: "required"})
	}
	lines := order.Lines()
	bySKU := make(map[SKU]OrderLine, len(lines))
	for _, line := range lines {
		bySKU[line.SKU()] = line
	}
	pctBySKU := make(map[SKU]uint8, len(discounts))
	for _, d := range discounts {
		if d.SKU.IsZero() || d.Percent > 100 {
			return Money{}, NewOrderValidationError(sharedkernel.ValidationError{Field: "discount", Reason: "invalid_value"})
		}
		if _, dup := pctBySKU[d.SKU]; dup {
			return Money{}, ErrOrderDuplicateLine
		}
		if _, exists := bySKU[d.SKU]; !exists {
			return Money{}, ErrOrderLineNotFound
		}
		pctBySKU[d.SKU] = d.Percent
	}
	total, err := NewMoney(0, lines[0].UnitPrice().Currency())
	if err != nil {
		return Money{}, NewOrderValidationError(sharedkernel.ValidationError{Field: "currency", Reason: "invalid_value"})
	}
	for _, line := range lines {
		sub, err := line.Subtotal()
		if err != nil {
			return Money{}, NewOrderValidationError(sharedkernel.ValidationError{Field: "amount", Reason: "overflow"})
		}
		net, err := NetCents(sub.Cents(), pctBySKU[line.SKU()])
		if err != nil {
			return Money{}, NewOrderValidationError(sharedkernel.ValidationError{Field: "amount", Reason: "overflow"})
		}
		lineMoney, err := NewMoney(net, sub.Currency())
		if err != nil {
			return Money{}, NewOrderValidationError(sharedkernel.ValidationError{Field: "amount", Reason: "invalid_value"})
		}
		total, err = total.Add(lineMoney)
		if err != nil {
			return Money{}, NewOrderValidationError(sharedkernel.ValidationError{Field: "amount", Reason: "overflow"})
		}
	}
	return total, nil
}
