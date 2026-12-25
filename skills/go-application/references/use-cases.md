# Use cases

How a Go use case is shaped and the order of its steps: reject zero values and cheap rule failures, load, call the domain method, persist conditionally, and return the ID or view. Before adding a read use case, verify it is not a pass-through over a query port (APP-07; see `queries.md` in this folder).

Contents:

1. [APP-01 A use case is a concrete struct holding port interfaces](#app-01-a-use-case-is-a-concrete-struct-holding-port-interfaces)
2. [APP-08 Business decisions stay out of adapters](#app-08-business-decisions-stay-out-of-adapters)
3. [APP-09 Cheap checks before expensive work](#app-09-cheap-checks-before-expensive-work)
4. [APP-10 The use case supplies now and new IDs](#app-10-the-use-case-supplies-now-and-new-ids)
5. [APP-11 A create use case returns the new ID](#app-11-a-create-use-case-returns-the-new-id)
6. [APP-12 Validate the whole batch, then persist once](#app-12-validate-the-whole-batch-then-persist-once)
7. [APP-13 Check references at write time](#app-13-check-references-at-write-time)
8. [APP-14 One port call per atomic write](#app-14-one-port-call-per-atomic-write)
9. [APP-17 Another context is a port this context owns](#app-17-another-context-is-a-port-this-context-owns)
10. [APP-20 Message-driven steps are idempotent](#app-20-message-driven-steps-are-idempotent)
11. [APP-21 Reserve scarce work](#app-21-reserve-scarce-work)
12. [Pitfalls](#pitfalls)

---

## APP-01 A use case is a concrete struct holding port interfaces

One business intent, one concrete struct (`ConfirmOrder`, `PlaceOrder`, no `UseCase` suffix), one constructor (`NewConfirmOrder`), and one `Execute(ctx context.Context, cmd ConfirmOrderCommand) (..., error)` method. The app package builds it once at startup with concrete Postgres adapters (see the `go-adapters` skill).

**Bad**: a generic `UseCase` interface wrapper or a multi-method `OrderService` god struct.

```go
type UseCase[I, O any] interface {
	Execute(ctx context.Context, input I) (O, error)
}

type OrderService struct {
	orders  OrderRepository
	catalog Catalog
	queries OrderQueries // unrelated read and write concerns lumped together
}
```

Wrapping use cases behind a generic interface hides concrete parameter names and adds indirection with no second implementation (BP-21).

**Good**

```go
type ConfirmOrder struct {
	orders OrderRepository
	now    func() time.Time
}

func NewConfirmOrder(orders OrderRepository) *ConfirmOrder {
	return &ConfirmOrder{
		orders: orders,
		now:    func() time.Time { return time.Now().UTC() },
	}
}

func (uc *ConfirmOrder) Execute(ctx context.Context, cmd ConfirmOrderCommand) error {
	if cmd.Actor.IsZero() {
		return domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "actor", Reason: "staff_required"})
	}
	if cmd.OrderID.IsZero() {
		return domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "order_id", Reason: "required"})
	}
	loaded, err := uc.orders.FindByIDUnscoped(ctx, cmd.OrderID)
	if err != nil {
		return err
	}
	if loaded == nil {
		return domain.ErrOrderNotFound
	}
	if err := loaded.Order.Confirm(uc.now()); err != nil {
		return err
	}
	return uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents())
}
```

## APP-08 Business decisions stay out of adapters

Existence checks, lifecycle transitions and their preconditions belong in the use case and aggregate. Adapters translate; they never decide.

**Bad**: the port encodes the transition, so SQL owns the lifecycle.

```go
type OrderRepository interface {
	// UPDATE orders SET status = 'confirmed' WHERE id = $1 AND status = 'placed'
	Confirm(ctx context.Context, id domain.OrderID) (bool, error)
}
```

`Order.Confirm` and its unexported `advanceTo` are bypassed, no `OrderConfirmed` event is recorded, and `false` cannot tell whether the order was missing or already cancelled.

**Good**: load, ask the aggregate, and persist conditionally using the loaded revision.

```go
func (uc *CancelOrder) Execute(ctx context.Context, cmd CancelOrderCommand) error {
	if cmd.Actor.IsZero() || cmd.OrderID.IsZero() {
		return domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "order_id", Reason: "required"})
	}
	loaded, err := uc.orders.FindByID(ctx, cmd.OrderID, cmd.Actor)
	if err != nil {
		return err
	}
	if loaded == nil {
		return domain.ErrOrderNotFound // the use case decides "missing"
	}
	if err := loaded.Order.Cancel(uc.now()); err != nil {
		return err // the aggregate decides "allowed"
	}
	return uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents())
}
```

## APP-09 Cheap checks before expensive work

Run zero-value and pure policy checks first, then cheap lookups, then CPU-heavy work such as Argon2id hashing, and finally the write.

**Bad**: Argon2id hashing runs before policy checks or a duplicate-email lookup.

```go
func (uc *RegisterUser) Execute(ctx context.Context, cmd RegisterUserCommand) (sharedkernel.UserID, error) {
	hash, err := uc.hasher.Hash(ctx, cmd.Password) // tens of milliseconds, before checking anything
	if err != nil {
		return sharedkernel.UserID{}, err
	}
	existing, err := uc.users.FindByEmail(ctx, cmd.Email)
	if err != nil {
		return sharedkernel.UserID{}, err
	}
	if existing != nil {
		return sharedkernel.UserID{}, domain.ErrUserEmailTaken
	}
	id := sharedkernel.NewUserID()
	user, err := domain.RegisterUser(id, cmd.Email, hash, uc.now())
	if err != nil {
		return sharedkernel.UserID{}, err
	}
	return id, uc.users.Insert(ctx, user)
}
```

**Good**

```go
func (uc *RegisterUser) Execute(ctx context.Context, cmd RegisterUserCommand) (sharedkernel.UserID, error) {
	if cmd.Email.IsZero() || cmd.Password.IsZero() {
		return sharedkernel.UserID{}, domain.NewUserValidationError(sharedkernel.ValidationError{Field: "credentials", Reason: "required"})
	}
	if err := domain.CheckNewPassword(cmd.Password); err != nil { // pure, no I/O
		var ve sharedkernel.ValidationError
		if errors.As(err, &ve) {
			return sharedkernel.UserID{}, domain.NewUserValidationError(ve)
		}
		return sharedkernel.UserID{}, err
	}
	// Fast path only: the unique constraint behind Insert is the authority (ADP-12).
	existing, err := uc.users.FindByEmail(ctx, cmd.Email)
	if err != nil {
		return sharedkernel.UserID{}, err
	}
	if existing != nil {
		return sharedkernel.UserID{}, domain.ErrUserEmailTaken
	}
	hash, err := uc.hasher.Hash(ctx, cmd.Password) // expensive work last before write
	if err != nil {
		return sharedkernel.UserID{}, err
	}
	id := sharedkernel.NewUserID()
	user, err := domain.RegisterUser(id, cmd.Email, hash, uc.now())
	if err != nil {
		return sharedkernel.UserID{}, err
	}
	if err := uc.users.Insert(ctx, user); err != nil {
		return sharedkernel.UserID{}, err
	}
	return id, nil
}
```

## APP-10 The use case supplies now and new IDs

The use case obtains `time.Now().UTC()` and `domain.NewOrderID()` and passes them into domain constructors and transitions. Domain timestamps that belong to an external fact come from the command instead (`ShipOrderCommand.ShippedAt`).

**Bad**: forcing a `Clock` and `IDGenerator` interface into every constructor when no test needs them.

```go
type Clock interface {
	Now() time.Time
}

type IDGenerator interface {
	NewOrderID() domain.OrderID
}

func NewPlaceOrder(orders OrderRepository, catalog Catalog, clock Clock, ids IDGenerator) *PlaceOrder {
	return &PlaceOrder{orders: orders, catalog: catalog, clock: clock, ids: ids}
}
```

**Good**: default to `time.Now().UTC()` internally, and add an optional `WithClock` only when a test must pin the instant.

```go
type PlaceOrder struct {
	orders  OrderRepository
	catalog Catalog
	now     func() time.Time
}

func NewPlaceOrder(orders OrderRepository, catalog Catalog) *PlaceOrder {
	return &PlaceOrder{
		orders:  orders,
		catalog: catalog,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

func (uc *PlaceOrder) WithClock(now func() time.Time) *PlaceOrder {
	uc.now = now
	return uc
}
```

## APP-11 A create use case returns the new ID

Generate IDs in the application layer before calling the aggregate constructor. Return `(domain.OrderID, error)` (or a view if callers need computed fields) so the HTTP adapter can return 201 with a `Location` header (ADP-07).

**Bad**: letting the database generate the primary key with `INSERT ... RETURNING id`.

```go
type UserRepository interface {
	// INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id
	Insert(ctx context.Context, email domain.Email, hash domain.PasswordHash) (sharedkernel.UserID, error)
}
```

Events cannot carry the aggregate ID before persistence, retries insert duplicates, and the port takes loose columns instead of `*domain.User`.

**Good**

```go
id := domain.NewOrderID()
order, err := domain.PlaceOrder(id, cmd.Actor, cmd.Address, orderLines, uc.now())
if err != nil {
	return domain.OrderID{}, err
}
if err := uc.orders.Insert(ctx, order, order.TakeEvents()); err != nil {
	return domain.OrderID{}, err
}
return id, nil
```

## APP-12 Validate the whole batch, then persist once

Check batch bounds, zero VOs and duplicate keys before making any external call, fetch all catalog prices in one batch call, construct every line, and persist the aggregate in one port call.

**Bad**: one catalog round trip per line, so an error on line 40 surfaces after 39 lookups.

```go
orderLines := make([]domain.OrderLine, 0, len(cmd.Lines))
for _, req := range cmd.Lines {
	prices, err := uc.catalog.UnitPrices(ctx, []domain.SKU{req.SKU}) // N round trips
	if err != nil {
		return domain.OrderID{}, err
	}
	line, err := domain.NewOrderLine(req.SKU, req.Quantity, prices[req.SKU])
	if err != nil {
		return domain.OrderID{}, err
	}
	orderLines = append(orderLines, line)
}
```

**Good**: validate bounds, zero values and duplicates before I/O, then quote and persist once.

```go
if len(cmd.Lines) == 0 {
	return domain.OrderID{}, domain.ErrOrderEmpty
}
if len(cmd.Lines) > domain.MaxOrderLines {
	return domain.OrderID{}, domain.ErrOrderTooManyLines
}
seen := make(map[domain.SKU]struct{}, len(cmd.Lines))
skus := make([]domain.SKU, 0, len(cmd.Lines))
for _, req := range cmd.Lines {
	if req.SKU.IsZero() || req.Quantity.IsZero() {
		return domain.OrderID{}, domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "lines", Reason: "invalid_line"})
	}
	if _, dup := seen[req.SKU]; dup {
		return domain.OrderID{}, domain.ErrOrderDuplicateLine
	}
	seen[req.SKU] = struct{}{}
	skus = append(skus, req.SKU)
}
prices, err := uc.catalog.UnitPrices(ctx, skus)
```

## APP-13 Check references at write time

Enforce live references inside the write transaction when the contract requires them. For a catalog price snapshot, the quote for every distinct SKU is authoritative at lookup time; an absent SKU fails the whole command with `domain.ErrOrderUnknownSKU` and never vanishes from the order.

**Bad**: skipping unknown SKUs silently drops requested lines.

```go
orderLines := make([]domain.OrderLine, 0, len(cmd.Lines))
for _, req := range cmd.Lines {
	unitPrice, ok := prices[req.SKU]
	if !ok {
		continue // unknown SKU quietly disappears (BP-09, APP-13)
	}
	line, err := domain.NewOrderLine(req.SKU, req.Quantity, unitPrice)
	if err != nil {
		return domain.OrderID{}, err
	}
	orderLines = append(orderLines, line)
}
```

**Good**

```go
orderLines := make([]domain.OrderLine, 0, len(cmd.Lines))
for _, req := range cmd.Lines {
	unitPrice, ok := prices[req.SKU]
	if !ok {
		return domain.OrderID{}, domain.ErrOrderUnknownSKU
	}
	line, err := domain.NewOrderLine(req.SKU, req.Quantity, unitPrice)
	if err != nil {
		return domain.OrderID{}, domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "lines", Reason: "invalid_line"})
	}
	orderLines = append(orderLines, line)
}
```

## APP-14 One port call per atomic write

State changes that must commit together go through one port method that the adapter runs in one `pgx.Tx`. Drain domain events with `order.TakeEvents()` and pass them to `Insert` or `Update` so the adapter appends outbox rows in the same transaction. Never publish directly from the use case when an outbox exists.

**Bad**: two port calls commit in two separate transactions.

```go
if err := uc.orders.Insert(ctx, order, nil); err != nil {
	return domain.OrderID{}, err
}
// A crash or broker failure here loses the events permanently.
if err := uc.outbox.Append(ctx, order.TakeEvents()); err != nil {
	return domain.OrderID{}, err
}
```

**Good**

```go
events := order.TakeEvents()
if err := uc.orders.Insert(ctx, order, events); err != nil {
	return domain.OrderID{}, err
}
return id, nil
```

Without events, omit the `events` slice from the port signature. Across bounded contexts with no shared database transaction, rely on events and the transactional outbox (ADP-31 in the `go-adapters` skill).

## APP-17 Another context is a port this context owns

A bounded context never imports another bounded context (`depguard`, `tools/checkrules`, DOM-24). When `internal/orders` needs prices or data owned elsewhere, it declares an interface in its own terms in `internal/orders/application/ports.go`, and `internal/api` implements it over Postgres, HTTP, or another BC. A use case never calls another BC's use case.

**Bad**: `internal/orders/application` imports `internal/accounts/application`.

```go
// internal/orders/application/usecases.go — rejected by depguard and tools/checkrules
import accountsapp "example.com/model/internal/accounts/application"

type PlaceOrder struct {
	orders OrderRepository
	users  accountsapp.UserRepository // couples orders to accounts' port changes
}
```

**Good**: `orders` defines `Catalog` using `orders/domain` types (`domain.SKU`, `domain.Money`), and `internal/api/pgstore` implements `PgCatalog`.

```go
// internal/orders/application/ports.go
type Catalog interface {
	UnitPrices(ctx context.Context, skus []domain.SKU) (map[domain.SKU]domain.Money, error)
}
```

## APP-20 Message-driven steps are idempotent

A step driven by a broker delivery or retry checks for the target state before calling the strict domain transition and returns `ShipOutcomeAlreadyShipped, nil` with no write and no event. Direct callers of `order.Ship(now)` still receive `ErrOrderInvalidTransition` from `StatusShipped` (DOM-23).

**Bad**: a redelivered message fails until the worker dead-letters it.

```go
func (uc *ShipOrder) Execute(ctx context.Context, cmd ShipOrderCommand) error {
	loaded, err := uc.orders.FindByIDUnscoped(ctx, cmd.OrderID)
	if err != nil || loaded == nil {
		return domain.ErrOrderNotFound
	}
	if err := loaded.Order.Ship(cmd.ShippedAt); err != nil {
		return err // second delivery hits ErrOrderInvalidTransition and dead-letters
	}
	return uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents())
}
```

**Good**

```go
type ShipOutcome string

const (
	ShipOutcomeApplied        ShipOutcome = "shipped"
	ShipOutcomeAlreadyShipped ShipOutcome = "already_shipped"
)

func (uc *ShipOrder) Execute(ctx context.Context, cmd ShipOrderCommand) (ShipOutcome, error) {
	if cmd.OrderID.IsZero() || cmd.ShippedAt.IsZero() {
		return "", domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "shipped_at", Reason: "required"})
	}
	loaded, err := uc.orders.FindByIDUnscoped(ctx, cmd.OrderID)
	if err != nil {
		return "", err
	}
	if loaded == nil {
		return "", domain.ErrOrderNotFound
	}
	if loaded.Order.Status() == domain.StatusShipped {
		return ShipOutcomeAlreadyShipped, nil // no write, no event, keeps original shippedAt
	}
	if err := loaded.Order.Ship(cmd.ShippedAt); err != nil {
		return "", err
	}
	if err := uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents()); err != nil {
		return "", err
	}
	return ShipOutcomeApplied, nil
}
```

Only the exact target state (`StatusShipped`) is a no-op; a `StatusPlaced` or `StatusCancelled` order still fails. If two deliveries race, one wins and the other gets `ErrOrderConflict`; its retry observes `StatusShipped` and returns `ShipOutcomeAlreadyShipped`.

## APP-21 Reserve scarce work

**Bad** — Two API replicas count four placed orders out of five allowed. Both insert a fifth order. The CLI bypasses the API rate limiter. A batch of three consumes one request.

**Good** — Agree on the principal, resource, time window and zone, cost per item, refund conditions and limit error. Validate the whole command before I/O. For a hypothetical daily order allowance, have one application port reserve the validated work and persist the order, events and replay outcome in a single transaction (APP-14, API-10). In the adapter serialize concurrent creation of the same quota row using a unique key. Guard the update by remaining capacity. Reject oversize batches before charging. For an external paid action, commit a reservation and durable dispatch intent, then reconcile unknown results with the provider under the same operation ID before releasing capacity.

Run two callers at the last slot against one store. Require a single committed order, one debit and one event. Retry that intent through another driver after a lost reply. Expect the same result and unchanged spend. Change its payload and expect conflict. Force the write to fail and confirm no debit survives. Include the window boundary and concurrent creation of the first reservation.

## Pitfalls

- Hashing the password before `CheckNewPassword` and `FindByEmail` spends Argon2id CPU on rejected requests (APP-09).
- Checking `order.Status() != domain.StatusPlaced` inside a handler duplicates and drifts from `Order.advanceTo` (APP-08).
- Writing a pass-through `GetOrder` use case that only forwards `OrderQueries.FindView` adds boilerplate without deciding anything (APP-07).
- Persisting an aggregate in one port call and appending outbox rows in a second call loses events on crash (APP-14).
- Recording an event or overwriting `shippedAt` on a redelivered `ShipOrderCommand` corrupts history and emits duplicates (APP-20).
- Defining use cases as package-level functions taking ports on every call spreads wiring across every handler instead of building structs once at startup (APP-01, ADP-22).
