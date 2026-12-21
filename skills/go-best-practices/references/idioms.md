# Idioms

Contents:

- [BP-16 Focused package names and minimal exports](#bp-16-focused-package-names-and-minimal-exports)
- [BP-17 Receiver consistency and defensive copies](#bp-17-receiver-consistency-and-defensive-copies)
- [BP-18 Guard clauses and flat control flow](#bp-18-guard-clauses-and-flat-control-flow)
- [BP-19 Idiomatic getters and method names](#bp-19-idiomatic-getters-and-method-names)
- [BP-20 Specific nolint directives with reasons](#bp-20-specific-nolint-directives-with-reasons)
- [BP-21 No shallow abstractions](#bp-21-no-shallow-abstractions)
- [BP-22 Accept small interfaces and return concrete structs](#bp-22-accept-small-interfaces-and-return-concrete-structs)
- [BP-32 Explicit imports only](#bp-32-explicit-imports-only)
- [BP-33 Plain loops over callback-heavy chains](#bp-33-plain-loops-over-callback-heavy-chains)
- [BP-30 Domain words local and Go idioms English](#bp-30-domain-words-local-and-go-idioms-english)
- [Pitfalls](#pitfalls)

## BP-16 Focused package names and minimal exports

Package names are short, lowercase single words (`orders`, `domain`, `httpapi`, `pgstore`). Never create grab-bag packages (`internal/utils`, `internal/helpers`, `internal/common`, `internal/types`, `internal/misc`) or a top-level `pkg/` directory (`tools/checkrules`). Name files after their primary type or role (`order.go`, `order_id.go`, `errors.go`) and keep helpers unexported unless external packages genuinely need them.

**Bad**

```go
// internal/utils/helpers.go
package utils

func ValidateOrderLines(lines []domain.OrderLine) error { /* exported grab-bag helper */ return nil }
```

**Good**

```go
// internal/orders/domain/order.go
package domain

func validateLines(lines []OrderLine) ([]OrderLine, error) { /* unexported next to Order */ return nil, nil }
```

## BP-17 Receiver consistency and defensive copies

Choose pointer receivers when any method mutates the receiver, holds a `sync` primitive, or is a large entity (`*Order`, `*User`), and keep all methods on that type consistent. Use value receivers for small immutable VOs (`SKU`, `Money`, `OrderID`). Prefer `var s []T` for empty slices (except JSON DTO slices that must encode `[]` instead of `null`). Copy slices and maps (`slices.Clone`, `maps.Clone`) whenever exposing internal state across a package boundary.

**Bad**: mixes receivers and exposes the internal map for callers to mutate.

```go
type PriceList struct {
	prices map[domain.SKU]domain.Money
}

func (p PriceList) Lookup(sku domain.SKU) (domain.Money, bool) { return p.prices[sku], false }
func (p *PriceList) Prices() map[domain.SKU]domain.Money       { return p.prices } // leaks mutable map
```

**Good**: consistent pointer receivers and defensive clone.

```go
type PriceList struct {
	prices map[domain.SKU]domain.Money
}

func NewPriceList(prices map[domain.SKU]domain.Money) *PriceList {
	return &PriceList{prices: maps.Clone(prices)}
}
func (p *PriceList) Lookup(sku domain.SKU) (domain.Money, bool) { m, ok := p.prices[sku]; return m, ok }
func (p *PriceList) Prices() map[domain.SKU]domain.Money        { return maps.Clone(p.prices) }
```

## BP-18 Guard clauses and flat control flow

Keep the happy path flush left with early returns. Drop `else` immediately after a `return`, `continue` or `break`, and avoid naked returns in non-trivial functions (`revive` bare-return).

**Bad**

```go
func parseOrderArg(args []string) (id domain.OrderID, err error) {
	if len(args) > 1 {
		if args[1] != "" {
			id, err = domain.ParseOrderID(args[1])
			return
		} else {
			err = sharedkernel.ValidationError{Field: "order_id", Reason: "required"}
			return
		}
	} else {
		err = sharedkernel.ValidationError{Field: "order_id", Reason: "required"}
		return
	}
}
```

**Good**

```go
func parseOrderArg(args []string) (domain.OrderID, error) {
	if len(args) < 2 || args[1] == "" {
		return domain.OrderID{}, sharedkernel.ValidationError{Field: "order_id", Reason: "required"}
	}
	return domain.ParseOrderID(args[1])
}
```

## BP-19 Idiomatic getters and method names

Name getters after the field without `Get` (`o.Status()`, `o.CustomerID()`, `o.ID()`). Follow Go and project conventions: `Parse*` for string parsing, `New*` for typed constructors, `IsZero()` for unset checks, `String()` for canonical text, `TakeEvents()` for draining. Avoid package-name stutter (`domain.Order`, never `domain.DomainOrder`).

**Bad**

```go
func (o *Order) GetStatus() OrderStatus { return o.status }
func (o *Order) GetOrderID() OrderID    { return o.id }
```

**Good**

```go
func (o *Order) Status() OrderStatus { return o.status }
func (o *Order) ID() OrderID         { return o.id }
```

## BP-20 Specific nolint directives with reasons

Every lint suppression names the exact linter and explains why the exception is sound: `//nolint:<linter> // <reason>`. Both `nolintlint` and `tools/checkrules` reject bare `//nolint` directives.

**Bad**

```go
const UserErrInvalidCredentials UserErrorKind = "user.invalid_credentials" //nolint
```

**Good**

```go
const UserErrInvalidCredentials UserErrorKind = "user.invalid_credentials" //nolint:gosec // error code constant, not a credential
```

## BP-21 No shallow abstractions

Every interface, generic or builder must earn its indirection. Define an interface only at the consumer when a second implementation (such as an `InMemory*` fake) exists. Do not add a builder for three fields or fewer, do not use `any` or reflection where concrete types or generics work, and model closed-set behavior with typed constants plus an exhaustive `switch`.

**Bad**: single-implementation interface and dynamic dispatch for a closed two-value set.

```go
type PriceFormatter interface{ Format(m domain.Money) string }
type DefaultPriceFormatter struct{}

type ShippingRule interface{ CostCents() int64 }
```

**Good**: plain function and closed constant set.

```go
func FormatPrice(m domain.Money) string {
	return fmt.Sprintf("%d.%02d %s", m.Cents()/100, m.Cents()%100, m.Currency())
}

type ShippingMethod string

const (
	ShippingStandard ShippingMethod = "standard"
	ShippingExpress  ShippingMethod = "express"
)

func (m ShippingMethod) Cost(c domain.Currency) (domain.Money, error) {
	switch m {
	case ShippingStandard:
		return domain.NewMoney(500, c)
	case ShippingExpress:
		return domain.NewMoney(1500, c)
	}
	return domain.Money{}, sharedkernel.ValidationError{Field: "shipping", Reason: "invalid_value"}
}
```

## BP-22 Accept small interfaces and return concrete structs

Accept small consumer-defined interfaces (`io.Reader`, `OrderRepository`) so callers can pass fakes or adapters; return concrete structs (`*PlaceOrder`, `*Order`, `*InMemoryOrderRepository`) so callers retain full access to methods without type assertions. Use generics for containers (`sharedkernel.Page[T]`), not to wrap trivial single-method interfaces.

**Bad**

```go
type UseCase[In, Out any] interface {
	Execute(ctx context.Context, in In) (Out, error)
}

func NewPlaceOrder(orders *PgOrderRepository, catalog *PgCatalog) UseCase[PlaceOrderCommand, domain.OrderID] {
	return &PlaceOrder{orders: orders, catalog: catalog}
}
```

**Good**

```go
func NewPlaceOrder(orders OrderRepository, catalog Catalog) *PlaceOrder {
	return &PlaceOrder{orders: orders, catalog: catalog}
}
```

## BP-32 Explicit imports only

Never use dot imports (`import . "pkg"`): they hide where every symbol comes from in grep and diffs (`revive` dot-imports, `tools/checkrules`). Alias an import only when two imported packages share the same package name (`accountsdomain` and `ordersdomain` in `internal/api/httpapi`).

**Bad**

```go
import (
	. "example.com/model/internal/orders/domain"
	sk "example.com/model/internal/sharedkernel" // unnecessary alias
)
```

**Good**

```go
import (
	accountsdomain "example.com/model/internal/accounts/domain"
	ordersdomain "example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)
```

## BP-33 Plain loops over callback-heavy chains

Go favors plain `for` and `for range` loops that show side effects, allocations and early returns in reading order. Avoid custom functional `Map`/`Filter`/`ForEach` helpers with nested closures that mutate outer slices.

**Bad**

```go
var errs []sharedkernel.ValidationError
lines := filterMap(req.Lines, func(l LineRequest) (application.RequestedLine, bool) {
	sku, err := domain.ParseSKU(l.SKU)
	if err != nil {
		errs = append(errs, asValidation(err)) // hidden side effect inside closure
		return application.RequestedLine{}, false
	}
	return application.RequestedLine{SKU: sku}, true
})
```

**Good**: flat `for` loop collecting every field failure in order (ADP-29).

```go
var errs []sharedkernel.ValidationError
lines := make([]application.RequestedLine, 0, len(req.Lines))
for _, l := range req.Lines {
	sku, skuErr := domain.ParseSKU(l.SKU)
	qty, qtyErr := domain.NewQuantity(l.Quantity)
	var ve sharedkernel.ValidationError
	if errors.As(skuErr, &ve) {
		errs = append(errs, ve)
	}
	if errors.As(qtyErr, &ve) {
		errs = append(errs, ve)
	}
	if skuErr == nil && qtyErr == nil {
		lines = append(lines, application.RequestedLine{SKU: sku, Quantity: qty})
	}
}
```

## BP-30 Domain words local and Go idioms English

When the ubiquitous language is not English, keep domain nouns, verbs, predicates and error names in that language while keeping Go idioms and architectural suffixes English:

| Project language | Always English |
|---|---|
| Aggregates, entities, VOs, enums, domain verbs, predicates, error codes | `New`, `Parse`, `FromPersistence`, `TakeEvents`, `String`, `IsZero`, `Code`, `Repository`, `Queries`, `FindByID`, `Insert`, `Update`, `Execute`, `Error`, `Event`, `Command`, `View`, `Summary`, `Row`, `Request`, `Response`, `InMemory`, `Pg` |

**Bad**: localizes Go idioms or translates domain nouns away.

```go
type ErrorGalpon struct{ /* should be GalponError */ }
func ReconstituirGalpon(id GalponID) (*Galpon, error) { /* should be GalponFromPersistence */ return nil, nil }
type RepositorioGalpon interface {
	BuscarPorID(ctx context.Context, id GalponID) (*Galpon, error)
}
```

**Good**

```go
var ErrGalponCapacidadExcedida = &GalponError{Kind: GalponErrCapacidadExcedida}

func HabilitarGalpon(id GalponID, capacidad Capacidad, now time.Time) (*Galpon, error) { /* ... */ return nil, nil }
func GalponFromPersistence(id GalponID, capacidad Capacidad, activo bool) (*Galpon, error) { /* ... */ return nil, nil }
func (g *Galpon) EstaActivo() bool { return g.activo }

type GalponRepository interface {
	FindByID(ctx context.Context, id GalponID) (*Galpon, error)
}
```

## Pitfalls

- Exporting a constructor returning an interface instead of `*Foo` blocks callers from using concrete methods without casts (BP-22).
- Naming a package `internal/helpers` or `internal/common` invites unrelated imports across bounded contexts (BP-16).
- Using `slices.Clone` only on output while storing the caller's input slice directly lets callers mutate internal state (BP-17, DOM-22).
- Leaving a stale `//nolint:errcheck // ...` after fixing the error check fails `nolintlint` in CI (BP-20).
