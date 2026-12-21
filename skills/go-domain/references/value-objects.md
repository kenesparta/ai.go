# Value objects, IDs and closed sets

Value objects (VOs), typed IDs and closed-set enums in `internal/<bc>/domain` and `internal/sharedkernel`.

Contents:

- [DOM-02 Value objects validate in constructors and reject zero values](#dom-02-value-objects-validate-in-constructors-and-reject-zero-values)
- [DOM-03 Constructors normalize to canonical form](#dom-03-constructors-normalize-to-canonical-form)
- [DOM-04 Constructors enforce structural invariants only](#dom-04-constructors-enforce-structural-invariants-only)
- [DOM-05 Character rules validate UTF-8 and reject control and bidi runes](#dom-05-character-rules-validate-utf-8-and-reject-control-and-bidi-runes)
- [DOM-06 Amounts and counts use integer types with overflow checks](#dom-06-amounts-and-counts-use-integer-types-with-overflow-checks)
- [DOM-07 One named ID struct per aggregate](#dom-07-one-named-id-struct-per-aggregate)
- [DOM-08 Closed sets are typed constants switched exhaustively](#dom-08-closed-sets-are-typed-constants-switched-exhaustively)
- [Pitfalls](#pitfalls)

## DOM-02 Value objects validate in constructors and reject zero values

A VO is a struct with unexported field(s) so external packages cannot construct invalid values via struct literals. Provide `Parse<VO>(raw string)` for string parsing or `New<VO>(...)` for typed/multi-field VOs, both returning `sharedkernel.ValidationError` on failure, with no exported constructor that skips validation. Because Go always permits the zero struct (`SKU{}`), every VO provides `IsZero() bool`, and every aggregate constructor, command and method rejects zero VOs where a value is required.

**Bad**: exported field bypasses validation and moves validity to an optional check.

```go
type Email struct {
	Value string // any package can write Email{Value: "not-an-email"}
}

func (e Email) IsValid() bool {
	return strings.Contains(e.Value, "@")
}
```

**Good**: unexported field, validating constructor, and `IsZero()`.

```go
type Quantity struct {
	value int32
}

func NewQuantity(n int32) (Quantity, error) {
	if n < 1 || n > MaxQuantity {
		return Quantity{}, sharedkernel.ValidationError{Field: "quantity", Reason: "out_of_range"}
	}
	return Quantity{value: n}, nil
}

func (q Quantity) Value() int32 { return q.value }
func (q Quantity) IsZero() bool { return q.value == 0 }
```

## DOM-03 Constructors normalize to canonical form

Normalize input inside the VO constructor (trim whitespace, canonicalize case) so equal values compare equal with `==` and lookups or unique constraints always see one spelling. Never normalize a secret: `PlainPassword` preserves leading and trailing spaces verbatim.

**Bad**: `" book-1 "` and `"BOOK-1"` produce unequal `SKU` values that miss catalog lookups.

```go
func ParseSKU(raw string) (SKU, error) {
	if raw == "" {
		return SKU{}, sharedkernel.ValidationError{Field: "sku", Reason: "required"}
	}
	return SKU{value: raw}, nil
}
```

**Good**: trims, uppercases and checks allowed characters (`internal/orders/domain/values.go`).

```go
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
		if (b < 'A' || b > 'Z') && (b < '0' || b > '9') && b != '-' {
			return SKU{}, sharedkernel.ValidationError{Field: "sku", Reason: "invalid_format"}
		}
	}
	return SKU{value: normalized}, nil
}
```

## DOM-04 Constructors enforce structural invariants only

A VO constructor checks only structural invariants that every stored value satisfies (valid UTF-8, non-empty, bounded length, format). Policy rules that may tighten over time (new-password length minimums, account age rules) belong on the creation or change path (`CheckNewPassword`), so existing users can still log in and historical rows keep loading. Tightening a structural invariant requires migrating stored data first.

**Bad**: enforcing the new-password minimum inside `ParsePlainPassword` locks out existing users at login.

```go
func ParsePlainPassword(raw string) (PlainPassword, error) {
	if utf8.RuneCountInString(raw) < 12 {
		return PlainPassword{}, sharedkernel.ValidationError{Field: "password", Reason: "too_short"}
	}
	return PlainPassword{value: raw}, nil
}
```

**Good**: structural check in `ParsePlainPassword`; policy check in `CheckNewPassword` (`internal/accounts/domain/values.go`).

```go
func ParsePlainPassword(raw string) (PlainPassword, error) {
	if !utf8.ValidString(raw) {
		return PlainPassword{}, sharedkernel.ValidationError{Field: "password", Reason: "invalid_utf8"}
	}
	n := utf8.RuneCountInString(raw)
	if n == 0 {
		return PlainPassword{}, sharedkernel.ValidationError{Field: "password", Reason: "required"}
	}
	if n > MaxNewPasswordRunes {
		return PlainPassword{}, sharedkernel.ValidationError{Field: "password", Reason: "too_long"}
	}
	return PlainPassword{value: raw}, nil
}

func CheckNewPassword(p PlainPassword) error {
	if utf8.RuneCountInString(p.value) < MinNewPasswordRunes {
		return sharedkernel.ValidationError{Field: "password", Reason: "too_short"}
	}
	return nil
}
```

## DOM-05 Character rules validate UTF-8 and reject control and bidi runes

Allow Unicode letters (`unicode.IsLetter`, `\p{L}`) for real names and addresses—ASCII-only rules reject `"São Paulo"` and `"Zürich"`. Always verify `utf8.ValidString`, count runes, and reject control runes (`unicode.IsControl`) and bidirectional formatting overrides (`U+202A..U+202E`, `U+2066..U+2069`, `U+200E`, `U+200F`, `U+061C`) that spoof displayed text or corrupt logs.

**Bad**: rejects accented city names while ignoring bidi overrides in other fields.

```go
func checkCity(raw string) error {
	for i := range len(raw) {
		b := raw[i]
		if (b < 'a' || b > 'z') && (b < 'A' || b > 'Z') && b != ' ' {
			return sharedkernel.ValidationError{Field: "city", Reason: "invalid_characters"}
		}
	}
	return nil
}
```

**Good**: `sharedkernel.BoundedText` enforces UTF-8, rune bounds, control and bidi rejection once.

```go
func BoundedText(field, raw string, maxRunes int) (string, error) {
	if !utf8.ValidString(raw) {
		return "", sharedkernel.ValidationError{Field: field, Reason: "invalid_utf8"}
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", sharedkernel.ValidationError{Field: field, Reason: "required"}
	}
	count := 0
	for _, r := range trimmed {
		if unicode.IsControl(r) || isBidiFormat(r) {
			return "", sharedkernel.ValidationError{Field: field, Reason: "invalid_characters"}
		}
		count++
		if count > maxRunes {
			return "", sharedkernel.ValidationError{Field: field, Reason: "too_long"}
		}
	}
	return trimmed, nil
}
```

## DOM-06 Amounts and counts use integer types with overflow checks

Money, points, counters, quantities and capacities are integer value structs (`int64` minor units for `Money`, `int32` for order `Quantity`). Arithmetic uses `sharedkernel.CheckedAddInt64`, `CheckedSubInt64` and `CheckedMulInt64`, returning an error on overflow or currency mismatch; plain Go `+` and `*` wrap silently on `int64` overflow. If a `float64` is genuinely unavoidable (for example a geographic coordinate), reject `math.IsNaN` and `math.IsInf` via `ValidateFiniteFloat`.

**Bad**: floating-point rounding bugs and silent cross-currency addition.

```go
type Money struct {
	Amount float64
}

func (m Money) Add(other Money) Money {
	return Money{Amount: m.Amount + other.Amount} // 0.1 + 0.2 != 0.3; mixes currencies
}
```

**Good**: integer minor units, currency equality check, and overflow-checked math (`internal/orders/domain/values.go`).

```go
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
```

## DOM-07 One named ID struct per aggregate

Give each aggregate its own struct (`type OrderID struct { value sharedkernel.UUID }` or `uuid.UUID` from `github.com/google/uuid`) with `NewOrderID()` (UUIDv7), `ParseOrderID(raw string)`, `OrderIDFromUUID(u)`, `UUID()`, `String()` and `IsZero()`. Do not use a generic `ID[T]` or a type alias. The zero value `OrderID{}` is invalid and must never auto-generate a fresh ID.

**Bad**: exported field and silent random fallback on zero value.

```go
type OrderID struct {
	Value sharedkernel.UUID
}

func EnsureOrderID(id OrderID) OrderID {
	if id.Value.IsZero() {
		return OrderID{Value: sharedkernel.NewUUIDv7()} // hides missing foreign keys
	}
	return id
}
```

**Good**: unexported UUIDv7 wrapper rejecting zero IDs (`internal/orders/domain/order_id.go`).

```go
type OrderID struct {
	value sharedkernel.UUID
}

func NewOrderID() OrderID { return OrderID{value: sharedkernel.NewUUIDv7()} }

func OrderIDFromUUID(u sharedkernel.UUID) (OrderID, error) {
	if u.IsZero() {
		return OrderID{}, sharedkernel.ValidationError{Field: "order_id", Reason: "required"}
	}
	return OrderID{value: u}, nil
}

func (id OrderID) IsZero() bool { return id.value.IsZero() }
```

## DOM-08 Closed sets are typed constants switched exhaustively

Define closed sets as typed string constants (`type OrderStatus string`) with one canonical snake_case spelling (`"placed"`, `"confirmed"`, `"shipped"`, `"cancelled"`), `ParseOrderStatus`, `IsValid()` and `String()`. Always switch exhaustively (`exhaustive` linter with `default-signifies-exhaustive: false`) and never compare raw string literals. Keep status types flat; store state-specific fields (`shippedAt *time.Time`) on the aggregate and validate them against the status in `OrderFromPersistence`.

**Bad**: untyped string status accepts typos and skips exhaustive checking.

```go
type Order struct {
	status string // "Shipped", "shipped", "SHIPPED"?
}

func (o *Order) IsDone() bool {
	return o.status == "shipped" || o.status == "cancelled"
}
```

**Good**: typed constants with `ParseOrderStatus`, `IsValid()` and `FromPersistence` cross-check.

```go
type OrderStatus string

const (
	StatusPlaced    OrderStatus = "placed"
	StatusConfirmed OrderStatus = "confirmed"
	StatusShipped   OrderStatus = "shipped"
	StatusCancelled OrderStatus = "cancelled"
)

func (s OrderStatus) IsValid() bool {
	switch s {
	case StatusPlaced, StatusConfirmed, StatusShipped, StatusCancelled:
		return true
	}
	return false
}
```

## Pitfalls

- Accepting `Money{}` (zero currency) in `OrderLine` or `Add` lets an uninitialized struct silently bypass currency validation (DOM-02).
- Adding an exported `MustParseSKU` or `UnsafeEmail` helper for tests lets production code bypass validation (DOM-02).
- Rejecting nil `UUID` in `ParseOrderID` but forgetting to check `u.IsZero()` in `OrderIDFromUUID` allows zero UUIDs from database scans (DOM-07).
- Writing a `default:` branch in a `switch` over `OrderStatus` hides newly added states from the `exhaustive` linter (DOM-08).
