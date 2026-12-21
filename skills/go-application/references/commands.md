# Commands

What a command carries: validated value objects, the authenticated caller, and the name of one intent. Commands live in `internal/<bc>/application/` and carry zero `json` struct tags (`tools/checkrules`); adapters construct them from HTTP, CLI or message DTOs and use cases guard against Go zero values via `IsZero()`.

Contents:

1. [APP-06 Owned data: the command carries the caller](#app-06-owned-data-the-command-carries-the-caller)
2. [Scoped and unscoped loads](#scoped-and-unscoped-loads)
3. [APP-18 Clients send intents, never state](#app-18-clients-send-intents-never-state)
4. [APP-19 Staff-only commands carry the Staff capability](#app-19-staff-only-commands-carry-the-staff-capability)
5. [Pitfalls](#pitfalls)

---

## APP-06 Owned data: the command carries the caller

Every command that reads or mutates owned data carries `Actor sharedkernel.UserID` (filled by the adapter from the verified auth context, never from the path or request body). The use case checks `cmd.Actor.IsZero()` and passes `cmd.Actor` to every port call, so a missing order and another customer's order both return `domain.ErrOrderNotFound` (404). Staff operations are separate use cases with their own commands (APP-19).

**Bad**: no caller on the command lets any customer cancel any order by UUID.

```go
type CancelOrderCommand struct {
	OrderID domain.OrderID
}

func (uc *CancelOrder) Execute(ctx context.Context, cmd CancelOrderCommand) error {
	loaded, err := uc.orders.FindByIDUnscoped(ctx, cmd.OrderID) // any customer can hit any ID
	if err != nil {
		return err
	}
	if loaded == nil {
		return domain.ErrOrderNotFound
	}
	if err := loaded.Order.Cancel(uc.now()); err != nil {
		return err
	}
	return uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents())
}
```

**Good**

```go
type CancelOrderCommand struct {
	Actor   sharedkernel.UserID
	OrderID domain.OrderID
}

func (uc *CancelOrder) Execute(ctx context.Context, cmd CancelOrderCommand) error {
	if cmd.Actor.IsZero() || cmd.OrderID.IsZero() {
		return domain.NewOrderValidationError(sharedkernel.ValidationError{Field: "order_id", Reason: "required"})
	}
	loaded, err := uc.orders.FindByID(ctx, cmd.OrderID, cmd.Actor) // missing or foreign -> nil, nil
	if err != nil {
		return err
	}
	if loaded == nil {
		return domain.ErrOrderNotFound
	}
	if err := loaded.Order.Cancel(uc.now()); err != nil {
		return err
	}
	return uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents())
}
```

The Postgres adapter also scopes `UPDATE orders ... WHERE id = $1 AND customer_id = $2 AND revision = $3` (ADP-11 in the `go-adapters` skill).

## Scoped and unscoped loads

`OrderRepository` exposes two distinct load methods so code review can spot unscoped access immediately:

| Method | Allowed callers |
|---|---|
| `FindByID(ctx, id, owner)` | every use case whose command carries a customer `Actor sharedkernel.UserID` |
| `FindByIDUnscoped(ctx, id)` | only use cases whose command carries `sharedkernel.Staff` (`ConfirmOrder`) or originates from a trusted message (`ShipOrder`) |

Grep for `FindByIDUnscoped` during review and inspect each caller's command type. Never merge the pair into one method accepting `*sharedkernel.UserID`: a `nil` owner pointer silently disables ownership scoping.

## APP-18 Clients send intents, never state

A command names one business change (`CancelOrderCommand`, `PlaceOrderCommand` with `RequestedLine{SKU, Quantity}`). The use case loads the aggregate and invokes the matching domain method. It never accepts a target `OrderStatus`, unit price, total or `CustomerID` from the request, and never saves an aggregate rebuilt from client fields via `OrderFromPersistence`.

**Bad**: client chooses the next status and the use case overwrites the row.

```go
type UpdateOrderStatusCommand struct {
	Actor   sharedkernel.UserID
	OrderID domain.OrderID
	Status  domain.OrderStatus // client supplies target state
}

func (uc *UpdateOrderStatus) Execute(ctx context.Context, cmd UpdateOrderStatusCommand) error {
	loaded, err := uc.orders.FindByID(ctx, cmd.OrderID, cmd.Actor)
	if err != nil || loaded == nil {
		return domain.ErrOrderNotFound
	}
	o := loaded.Order
	// Bypasses domain transition rules and records no event; customer can confirm own order.
	rebuilt, err := domain.OrderFromPersistence(o.ID(), o.CustomerID(), cmd.Status, o.Address(), o.Lines(), o.PlacedAt(), o.ShippedAt())
	if err != nil {
		return err
	}
	return uc.orders.Update(ctx, rebuilt, loaded.Revision, nil)
}
```

**Good**: one command per business step, one domain transition per command.

```go
type RequestedLine struct {
	SKU      domain.SKU
	Quantity domain.Quantity // prices always come from Catalog, never the client
}

type PlaceOrderCommand struct {
	Actor   sharedkernel.UserID
	Address domain.DeliveryAddress
	Lines   []RequestedLine
}
```

Over HTTP, each lifecycle step gets its own route (`POST /orders/{id}/cancel`, `POST /orders/{id}/confirm`), never a `PATCH /orders/{id}` accepting arbitrary status fields.

## APP-19 Staff-only commands carry the Staff capability

`sharedkernel.Staff` wraps an unexported `actor sharedkernel.Actor` and can only be constructed by `sharedkernel.NewStaff(actor)`, which verifies `RoleStaff` or `RoleAdmin` and returns `sharedkernel.ErrNotStaff` otherwise. Because Go permits zero-value structs (`sharedkernel.Staff{}`), every staff use case also checks `cmd.Actor.IsZero()` before loading unscoped.

**Bad**: taking raw `sharedkernel.Actor` leaves the role check easy to forget or mishandle.

```go
type ConfirmOrderCommand struct {
	Actor   sharedkernel.Actor
	OrderID domain.OrderID
}

func (uc *ConfirmOrder) Execute(ctx context.Context, cmd ConfirmOrderCommand) error {
	if cmd.Actor.Role == sharedkernel.RoleCustomer {
		return domain.ErrOrderNotFound // inconsistent status, and the next staff use case forgets it
	}
	loaded, err := uc.orders.FindByIDUnscoped(ctx, cmd.OrderID)
	if err != nil || loaded == nil {
		return domain.ErrOrderNotFound
	}
	if err := loaded.Order.Confirm(uc.now()); err != nil {
		return err
	}
	return uc.orders.Update(ctx, loaded.Order, loaded.Revision, loaded.Order.TakeEvents())
}
```

**Good**: the command requires `sharedkernel.Staff`, built once at the HTTP/CLI boundary via `sharedkernel.NewStaff(actor)`, and the use case rejects zero values.

```go
type ConfirmOrderCommand struct {
	Actor   sharedkernel.Staff
	OrderID domain.OrderID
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

`sharedkernel.ErrNotStaff` maps to HTTP 403 (`auth.forbidden`). Role changes (`GrantRoleCommand`) follow an explicit delegation policy checked in `accounts/domain.User.GrantRole` (SEC-21 in the `go-security` skill).

## Pitfalls

- Relying on the UI to hide links to other customers' orders while omitting `Actor` from the command leaves the API open to IDOR (APP-06).
- Taking `Actor` from a path parameter (`/customers/{id}/orders`) instead of the verified session or token context (APP-06, SEC-05).
- Checking route-level RBAC (`PermOrderReadOwn`) without passing `owner` into `FindByID` checks the role but not ownership (APP-06, SEC-04).
- Forgetting `cmd.Actor.IsZero()` on a `ConfirmOrderCommand` lets a caller pass a zero `sharedkernel.Staff{}` struct into an unscoped load (APP-19).
- Accepting a boolean `IsStaff bool` flag on a shared command instead of splitting staff flows into separate use cases taking `sharedkernel.Staff` (APP-06, APP-19).
