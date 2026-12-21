# Boundaries

What `internal/<bc>/domain` and `internal/sharedkernel` may depend on, and how an aggregate models ownership, derived data, snapshots and foreign concepts.

Contents:

- [DOM-01 Domain depends only on pure packages](#dom-01-domain-depends-only-on-pure-packages)
- [DOM-24 A bounded context never imports another bounded context](#dom-24-a-bounded-context-never-imports-another-bounded-context)
- [DOM-13 Reference other aggregates by ID](#dom-13-reference-other-aggregates-by-id)
- [DOM-14 Compute derived values on read](#dom-14-compute-derived-values-on-read)
- [DOM-17 Snapshot data when it becomes immutable](#dom-17-snapshot-data-when-it-becomes-immutable)
- [DOM-18 Name types for what they hold](#dom-18-name-types-for-what-they-hold)
- [Pitfalls](#pitfalls)

## DOM-01 Domain depends only on pure packages

`internal/<bc>/domain` and `internal/sharedkernel` import only pure stdlib packages (`errors`, `fmt`, `math`, `math/big`, `slices`, `strings`, `time`, `unicode`, `unicode/utf8`) and allowed pure domain packages (`github.com/google/uuid`). Never import `net/http`, `encoding/json`, `database/sql`, `pgx`, `os`, `unsafe`, `internal/<bc>/application` or any app package (`depguard`, `tools/checkrules`). Never put `json:` or `db:` struct tags on domain types: wire and storage shapes live in app DTOs (ADP-02). The only narrow exception for `log/slog` in a domain package is implementing `slog.LogValuer` (`LogValue() slog.Value`) on secret wrapper types (`PlainPassword`, `PasswordHash`, SEC-13) so structured logs can never leak them.

**Bad**: couples the aggregate to HTTP wire JSON and Postgres column names.

```go
type Order struct {
	ID     string `json:"id" db:"id"`
	Status string `json:"status" db:"status"`
}
```

**Good**: pure Go struct in `internal/orders/domain/order.go` with zero serialization tags.

```go
type Order struct {
	id         OrderID
	customerID sharedkernel.UserID
	status     OrderStatus
	address    DeliveryAddress
	lines      []OrderLine
	placedAt   time.Time
	shippedAt  *time.Time
	events     []OrderEvent
}
```

## DOM-24 A bounded context never imports another bounded context

Each bounded context evolves independently (`depguard`, `tools/checkrules`). Model foreign concepts locally using shared IDs (`sharedkernel.UserID`) and local VOs (`DeliveryAddress`), never by importing `internal/accounts/domain`. Data needed from another bounded context enters through a consumer-owned port in `internal/<bc>/application/ports.go` (APP-17, in the `go-application` skill).

**Bad**: `internal/orders/domain` imports `internal/accounts/domain` directly.

```go
import accountsdomain "example.com/model/internal/accounts/domain"

type Order struct {
	customer *accountsdomain.User // breaks orders whenever accounts changes
}
```

**Good**: `orders` holds `sharedkernel.UserID` and its own `DeliveryAddress`; prices enter via `application.Catalog`.

```go
import "example.com/model/internal/sharedkernel"

type Order struct {
	id         OrderID
	customerID sharedkernel.UserID
	address    DeliveryAddress
	// ...
}
```

## DOM-13 Reference other aggregates by ID

One aggregate is one transactional consistency boundary. Hold another aggregate's ID or VO key (`SKU`, `sharedkernel.UserID`), never an embedded pointer to another aggregate root—even inside the same bounded context.

**Bad**: saving an `Order` drags in a full `Product` aggregate and duplicates mutable product state.

```go
type OrderLine struct {
	product  *Product
	quantity Quantity
}
```

**Good**: references the product by `SKU` and snapshots the agreed unit price.

```go
type OrderLine struct {
	sku       SKU
	quantity  Quantity
	unitPrice Money
}
```

## DOM-14 Compute derived values on read

Values that follow deterministically from an aggregate's fields belong in a method (`o.Total()`), not a stored field that can drift whenever a line changes. Store a derived value only after a benchmark or profile proves computing on read misses a budget (`go-performance`), and then update it in every mutating method.

**Bad**: `ChangeQuantity` or `RemoveLine` can forget to recompute `total`.

```go
type Order struct {
	lines []OrderLine
	total Money // drifts whenever lines mutate
}
```

**Good**: computed from validated lines on read (`internal/orders/domain/order.go`).

```go
// Total computes the order total on read (DOM-14).
func (o *Order) Total() Money {
	total := Money{cents: 0, currency: o.lines[0].unitPrice.Currency()}
	for _, line := range o.lines {
		sub, err := line.Subtotal()
		if err != nil {
			panic("orders: invariant violated on stored order total")
		}
		total, err = total.Add(sub)
		if err != nil {
			panic("orders: invariant violated on stored order total")
		}
	}
	return total
}
```

## DOM-17 Snapshot data when it becomes immutable

When historical data freezes (a placed order's unit price or delivery address), copy the snapshot into the aggregate at that moment and block edits once the order leaves its editable state (`StatusPlaced`). One field never holds two different shapes before and after freezing.

**Bad**: re-reading today's catalog price changes historical order totals whenever prices change.

```go
type OrderLine struct {
	sku      SKU
	quantity Quantity
	// Missing unitPrice snapshot: total depends on live catalog lookup.
}
```

**Good**: `PlaceOrder` captures `unitPrice` on each `OrderLine`, and line edits fail once confirmed.

```go
func (o *Order) ChangeQuantity(sku SKU, qty Quantity) error {
	if o.status != StatusPlaced {
		return ErrOrderNotEditable
	}
	// ... validates total and replaces lines atomically ...
	return nil
}
```

## DOM-18 Name types for what they hold

Distinct concepts get distinct defined types so accidental swaps fail to compile: `PlainPassword` vs `PasswordHash`, `Money` instead of loose `(cents int64, currency string)` pairs, and `OrderID` vs `sharedkernel.UserID`. Encode each shared concept once.

**Bad**: swapping plaintext and hash compiles without complaint.

```go
type User struct {
	email    string
	password string // plaintext or hash?
}

func HashPassword(raw string) (string, error) { return raw, nil }
```

**Good**: compiler enforces the distinction (`internal/accounts/domain/user.go`).

```go
type User struct {
	id           sharedkernel.UserID
	email        Email
	passwordHash PasswordHash
	role         sharedkernel.Role
	status       UserStatus
	registeredAt time.Time
}
```

## Pitfalls

- Adding `json:"..."` tags to `Order` "temporarily for debugging" fails `tools/checkrules` and leaks internal field structure to HTTP clients (DOM-01, ADP-02).
- Importing `internal/accounts/domain` inside `internal/orders/application` is still a cross-BC import violation (`depguard`, DOM-24, APP-17).
- Copying a `User` struct into `Order` instead of holding `sharedkernel.UserID` forces two aggregates into one transaction (DOM-13).
- Caching `total` in a field without a benchmark invites silent drift between `o.Total()` and `o.Lines()` (DOM-14).
