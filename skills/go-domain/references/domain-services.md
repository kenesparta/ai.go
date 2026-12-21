# Domain services

A business rule that spans multiple entities or requires calculations no single entity owns.

Contents:

- [DOM-16 Cross-entity rules are pure deterministic functions](#dom-16-cross-entity-rules-are-pure-deterministic-functions)
- [Pitfalls](#pitfalls)

## DOM-16 Cross-entity rules are pure deterministic functions

Write a cross-entity rule as a pure, synchronous, deterministic function in `internal/<bc>/domain` (or a stateless struct holding immutable configuration) returning `(T, error)`. Pass every required input as a parameter—including `now time.Time` if date-sensitive—with no repository ports, no `context.Context`, no `time.Now()`, no `rand.*`, and no mutable fields on the service.

Validate input cardinality, duplicates and unknown keys strictly: reject duplicate discount SKUs (`ErrOrderDuplicateLine`) and SKUs not present on the order (`ErrOrderLineNotFound`) rather than silently skipping them. When scaling money or percentages, widen with `math/big` so even `math.MaxInt64` cents at 0% discount never overflows, and specify rounding explicitly (round down to whole cents per line).

The boundary with `go-application`: when a rule needs stored records, the use case loads them through ports and passes the domain objects into the domain service.

**Bad**: reaches into `OrderRepository` and `time.Now()`, mutates internal state, and silently skips unknown SKUs.

```go
type DiscountService struct {
	orders  application.OrderRepository // domain must not import application (DOM-01)
	applied []domain.OrderID            // stateful across calls
}

func (s *DiscountService) Total(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (domain.Money, error) {
	loaded, err := s.orders.FindByID(ctx, id, owner)
	if err != nil {
		return domain.Money{}, err
	}
	if time.Now().Weekday() == time.Friday { // wall-clock dependency
		s.applied = append(s.applied, id)
	}
	return loaded.Order.Total(), nil
}
```

**Good**: pure function with widened `math/big` math and strict key validation (`internal/orders/domain/discount.go`).

```go
type LineDiscount struct {
	SKU     SKU
	Percent uint8
}

// NetCents applies a 0..=100 percentage discount using widened math, rounding down per line.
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
	total, _ := NewMoney(0, lines[0].UnitPrice().Currency())
	for _, line := range lines {
		sub, err := line.Subtotal()
		if err != nil {
			return Money{}, NewOrderValidationError(sharedkernel.ValidationError{Field: "amount", Reason: "overflow"})
		}
		net, err := NetCents(sub.Cents(), pctBySKU[line.SKU()])
		if err != nil {
			return Money{}, NewOrderValidationError(sharedkernel.ValidationError{Field: "amount", Reason: "overflow"})
		}
		lineMoney, _ := NewMoney(net, sub.Currency())
		total, err = total.Add(lineMoney)
		if err != nil {
			return Money{}, NewOrderValidationError(sharedkernel.ValidationError{Field: "amount", Reason: "overflow"})
		}
	}
	return total, nil
}
```

When a policy needs configuration, use a small stateless struct holding only immutable values:

```go
type FreeShippingPolicy struct {
	threshold Money
}

func NewFreeShippingPolicy(threshold Money) (FreeShippingPolicy, error) {
	if threshold.IsZero() {
		return FreeShippingPolicy{}, sharedkernel.ValidationError{Field: "threshold", Reason: "required"}
	}
	return FreeShippingPolicy{threshold: threshold}, nil
}

func (p FreeShippingPolicy) AppliesTo(order *Order) bool {
	total := order.Total()
	return total.Currency() == p.threshold.Currency() && total.Cents() >= p.threshold.Cents()
}
```

## Pitfalls

- Computing `grossCents * int64(100-percent) / 100` in plain `int64` overflows for large valid totals even when `percent == 0` (DOM-06, DOM-16).
- Calling `float64(grossCents) * 0.9` introduces binary floating-point rounding drift on exact cent totals (DOM-06, DOM-16).
- Putting password hashing inside a domain service pulls `golang.org/x/crypto` into `domain/`; password policy (`CheckNewPassword`) is pure domain, while hashing is an application port (DOM-01, DOM-16).
