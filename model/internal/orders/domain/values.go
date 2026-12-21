package domain

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"example.com/model/internal/sharedkernel"
)

const (
	MaxQuantity    int32 = 1000
	MaxSKURunes    int   = 32
	MaxStreetRunes int   = 120
	MaxCityRunes   int   = 80
	MaxPostalRunes int   = 20
	MaxOrderLines  int   = 50
)

// SKU is a normalized, canonical product stock-keeping unit.
type SKU struct {
	value string
}

// ParseSKU validates and normalizes a SKU (trimmed, uppercased ASCII alphanumeric + hyphen).
func ParseSKU(raw string) (SKU, error) {
	if !utf8.ValidString(raw) {
		return SKU{}, sharedkernel.ValidationError{Field: "sku", Reason: "invalid_utf8"}
	}
	normalized := strings.ToUpper(strings.TrimSpace(raw))
	if normalized == "" {
		return SKU{}, sharedkernel.ValidationError{Field: "sku", Reason: "required"}
	}
	if utf8.RuneCountInString(normalized) > MaxSKURunes {
		return SKU{}, sharedkernel.ValidationError{Field: "sku", Reason: "too_long"}
	}
	for i := range len(normalized) {
		b := normalized[i]
		isAlpha := b >= 'A' && b <= 'Z'
		isDigit := b >= '0' && b <= '9'
		if !isAlpha && !isDigit && b != '-' {
			return SKU{}, sharedkernel.ValidationError{Field: "sku", Reason: "invalid_format"}
		}
	}
	return SKU{value: normalized}, nil
}

// String returns the canonical uppercase SKU.
func (s SKU) String() string { return s.value }

// IsZero reports whether s is unset.
func (s SKU) IsZero() bool { return s.value == "" }

// Quantity represents an order line quantity in 1..=1000.
type Quantity struct {
	value int32
}

// NewQuantity validates a positive bounded line quantity.
func NewQuantity(n int32) (Quantity, error) {
	if n < 1 || n > MaxQuantity {
		return Quantity{}, sharedkernel.ValidationError{Field: "quantity", Reason: "out_of_range"}
	}
	return Quantity{value: n}, nil
}

// Value returns the integer quantity.
func (q Quantity) Value() int32 { return q.value }

// IsZero reports whether q is unset.
func (q Quantity) IsZero() bool { return q.value == 0 }

// Currency is the closed set of supported ISO currencies.
type Currency string

const (
	CurrencyEUR Currency = "eur"
	CurrencyUSD Currency = "usd"
)

// ParseCurrency parses a canonical currency code.
func ParseCurrency(raw string) (Currency, error) {
	switch Currency(strings.ToLower(strings.TrimSpace(raw))) {
	case CurrencyEUR:
		return CurrencyEUR, nil
	case CurrencyUSD:
		return CurrencyUSD, nil
	default:
		return "", sharedkernel.ValidationError{Field: "currency", Reason: "invalid_value"}
	}
}

// IsValid reports whether c is a supported currency.
func (c Currency) IsValid() bool {
	switch c {
	case CurrencyEUR, CurrencyUSD:
		return true
	default:
		return false
	}
}

// String returns the canonical lowercase currency spelling.
func (c Currency) String() string { return string(c) }

// Money represents a non-negative integer minor-unit amount paired with a Currency.
type Money struct {
	cents    int64
	currency Currency
}

// NewMoney constructs Money with non-negative cents and a valid currency.
func NewMoney(cents int64, currency Currency) (Money, error) {
	if cents < 0 {
		return Money{}, sharedkernel.ValidationError{Field: "amount", Reason: "must_be_non_negative"}
	}
	if !currency.IsValid() {
		return Money{}, sharedkernel.ValidationError{Field: "currency", Reason: "invalid_value"}
	}
	return Money{cents: cents, currency: currency}, nil
}

// Cents returns the integer minor-unit amount.
func (m Money) Cents() int64 { return m.cents }

// Currency returns the currency code.
func (m Money) Currency() Currency { return m.currency }

// IsZero reports whether m lacks a valid currency.
func (m Money) IsZero() bool { return !m.currency.IsValid() }

// Add performs overflow-checked, same-currency addition.
func (m Money) Add(other Money) (Money, error) {
	if m.IsZero() || other.IsZero() {
		return Money{}, sharedkernel.ValidationError{Field: "amount", Reason: "required"}
	}
	if m.currency != other.currency {
		return Money{}, sharedkernel.ValidationError{Field: "currency", Reason: "mismatch"}
	}
	sum, err := sharedkernel.CheckedAddInt64(m.cents, other.cents)
	if err != nil {
		return Money{}, sharedkernel.ValidationError{Field: "amount", Reason: "overflow"}
	}
	return Money{cents: sum, currency: m.currency}, nil
}

// MulQuantity multiplies a unit price by a line quantity using overflow-checked math.
func (m Money) MulQuantity(q Quantity) (Money, error) {
	if m.IsZero() || q.IsZero() {
		return Money{}, sharedkernel.ValidationError{Field: "amount", Reason: "required"}
	}
	prod, err := sharedkernel.CheckedMulInt64(m.cents, int64(q.value))
	if err != nil {
		return Money{}, sharedkernel.ValidationError{Field: "amount", Reason: "overflow"}
	}
	return Money{cents: prod, currency: m.currency}, nil
}

// DeliveryAddress is orders' own address value object (never imported from accounts).
type DeliveryAddress struct {
	street     string
	city       string
	postalCode string
}

// NewDeliveryAddress validates and normalizes a delivery address.
func NewDeliveryAddress(street, city, postalCode string) (DeliveryAddress, error) {
	s, err := sharedkernel.BoundedText("street", street, MaxStreetRunes)
	if err != nil {
		return DeliveryAddress{}, err
	}
	c, err := sharedkernel.BoundedText("city", city, MaxCityRunes)
	if err != nil {
		return DeliveryAddress{}, err
	}
	p, err := sharedkernel.BoundedText("postal_code", postalCode, MaxPostalRunes)
	if err != nil {
		return DeliveryAddress{}, err
	}
	return DeliveryAddress{street: s, city: c, postalCode: p}, nil
}

// Street returns the normalized street line.
func (a DeliveryAddress) Street() string { return a.street }

// City returns the normalized city.
func (a DeliveryAddress) City() string { return a.city }

// PostalCode returns the normalized postal code.
func (a DeliveryAddress) PostalCode() string { return a.postalCode }

// IsZero reports whether the address is uninitialized.
func (a DeliveryAddress) IsZero() bool {
	return a.street == "" || a.city == "" || a.postalCode == ""
}

// OrderStatus is the closed lifecycle state enum for Order.
type OrderStatus string

const (
	StatusPlaced    OrderStatus = "placed"
	StatusConfirmed OrderStatus = "confirmed"
	StatusShipped   OrderStatus = "shipped"
	StatusCancelled OrderStatus = "cancelled"
)

// ParseOrderStatus parses a canonical status spelling.
func ParseOrderStatus(raw string) (OrderStatus, error) {
	switch OrderStatus(strings.ToLower(strings.TrimSpace(raw))) {
	case StatusPlaced:
		return StatusPlaced, nil
	case StatusConfirmed:
		return StatusConfirmed, nil
	case StatusShipped:
		return StatusShipped, nil
	case StatusCancelled:
		return StatusCancelled, nil
	default:
		return "", sharedkernel.ValidationError{Field: "status", Reason: "invalid_value"}
	}
}

// IsValid reports whether s is a valid status.
func (s OrderStatus) IsValid() bool {
	switch s {
	case StatusPlaced, StatusConfirmed, StatusShipped, StatusCancelled:
		return true
	default:
		return false
	}
}

// String returns the canonical snake_case spelling.
func (s OrderStatus) String() string { return string(s) }

// ValidateFiniteFloat rejects NaN and Inf for rare cases where float64 is unavoidable (DOM-06).
func ValidateFiniteFloat(field string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return sharedkernel.ValidationError{Field: field, Reason: "not_finite"}
	}
	return nil
}

// FormatCents formats non-negative integer cents as a decimal string of minor units.
func FormatCents(cents int64) string {
	return fmt.Sprintf("%d", cents)
}
