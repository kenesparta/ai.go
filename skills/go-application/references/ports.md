# Ports

Consumer-defined interfaces in `internal/<bc>/application/ports.go` implemented by adapters in `internal/api/pgstore` (or HTTP/worker/CLI adapters): write ports (`<Agg>Repository`), read ports (`<Agg>Queries`; see `queries.md` in this folder), and cross-context ports (`Catalog`, `PasswordHasher`; see APP-17 in `use-cases.md`).

Contents:

1. [APP-02 Consumer-defined ports, one per aggregate](#app-02-consumer-defined-ports-one-per-aggregate)
2. [APP-03 Ports speak domain types](#app-03-ports-speak-domain-types)
3. [APP-05 Updates are conditional](#app-05-updates-are-conditional)
4. [APP-15 Concurrency-safe in-memory fakes](#app-15-concurrency-safe-in-memory-fakes)
5. [Pitfalls](#pitfalls)

---

## APP-02 Consumer-defined ports, one per aggregate

Declare port interfaces in `internal/<bc>/application/ports.go`, one write port per aggregate, holding only the methods its use cases call. Every method takes `ctx context.Context` as its first parameter (`noctx`, BP-14). Go interfaces are satisfied implicitly, so adapters in `internal/api/pgstore` implement them without `application` knowing Postgres exists.

**Bad**: a generic CRUD interface placed in `domain/` with methods no use case calls and missing `ctx`.

```go
// internal/orders/domain/repository.go — wrong package and unused CRUD surface
type Repository[T any, ID any] interface {
	Find(id ID) (*T, error)               // no context.Context
	FindAll() ([]*T, error)               // unbounded list on write port (APP-04)
	Save(entity *T) error                 // unconditional upsert (APP-05)
	Delete(id ID) error                   // orders are cancelled, never deleted
}
```

**Good**

```go
// internal/orders/application/ports.go
type LoadedOrder struct {
	Order    *domain.Order
	Revision int64
}

type OrderRepository interface {
	// FindByID returns (nil, nil) when the order is missing or owned by someone else.
	FindByID(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (*LoadedOrder, error)
	// FindByIDUnscoped is restricted to Staff and message-driven use cases.
	FindByIDUnscoped(ctx context.Context, id domain.OrderID) (*LoadedOrder, error)
	// Insert stores the new order and its drained domain events in one transaction.
	Insert(ctx context.Context, order *domain.Order, events []domain.OrderEvent) error
	// Update checks ID, owner and expectedRevision, returning domain.ErrOrderConflict on mismatch.
	Update(ctx context.Context, order *domain.Order, expectedRevision int64, events []domain.OrderEvent) error
}
```

Load the aggregate and its revision in one query so no concurrent edit can slip between them. Without domain events, omit the `events` slice.

## APP-03 Ports speak domain types

Port parameters are typed IDs and value objects; return values are aggregates, views and aggregate errors (`*domain.OrderError`, `*domain.UserError`). No SQL fragments, column names, `pgx.Rows` or driver errors cross the port. Taking VOs guarantees every lookup uses the normalized value.

**Bad**: raw strings skip normalization and SQL strings invite injection.

```go
type UserRepository interface {
	// Raw email: "Ana@Example.com " misses stored "ana@example.com".
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
	// SQL leaks across the boundary.
	FindWhere(ctx context.Context, whereSQL string) ([]*domain.User, error)
}
```

**Good**

```go
// internal/accounts/application/ports.go
type UserRepository interface {
	FindByEmail(ctx context.Context, email domain.Email) (*domain.User, error)
	FindByID(ctx context.Context, id sharedkernel.UserID) (*domain.User, error)
	Insert(ctx context.Context, user *domain.User) error
	UpdateRole(ctx context.Context, id sharedkernel.UserID, expectedRole, nextRole sharedkernel.Role) error
	UpdatePassword(ctx context.Context, id sharedkernel.UserID, expectedHash, nextHash domain.PasswordHash) error
}

type PasswordHasher interface {
	Hash(ctx context.Context, plain domain.PlainPassword) (domain.PasswordHash, error)
	Verify(ctx context.Context, plain domain.PlainPassword, hash domain.PasswordHash) (bool, error)
}
```

Adapters wrap driver failures in `domain.NewOrderInfraError(err)` / `domain.NewUserInfraError(err)` and translate known database constraints (such as SQLSTATE `23505`) into domain sentinels (`ErrUserEmailTaken`, `ErrOrderConflict`; see the `go-adapters` skill).

## APP-05 Updates are conditional

Every write compares an expected guard and fails with `Conflict` when the row changed concurrently. An order can edit lines while remaining `StatusPlaced`, so `OrderRepository.Update` compares and increments `revision` on every write — a status-only check misses concurrent quantity edits. For single-field updates on `User`, `UpdatePassword` guards on `expectedHash` and `UpdateRole` guards on `expectedRole` so independent concurrent updates both succeed without overwriting each other.

**Bad**: unconditional save lets the last writer silently erase concurrent changes.

```go
type OrderRepository interface {
	// UPDATE orders SET ... WHERE id = $1
	Save(ctx context.Context, order *domain.Order) error
}
```

If staff confirms while a customer changes quantity or cancels, both load `StatusPlaced`, both save, and the second silently discards the first.

**Good**: capture `loaded.Revision` before mutating and pass it back to `Update`.

```go
loaded, err := uc.orders.FindByID(ctx, cmd.OrderID, cmd.Actor)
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
```

## APP-15 Concurrency-safe in-memory fakes

Put hand-written fakes in `internal/<bc>/application/fakes/` so both `application_test` and `internal/api/httpapi_test` can import them (unlike `*_test.go` files, which other packages cannot import). Guard state with `sync.Mutex` so every test passes `go test -race ./...`, respect `ctx.Err()`, clone aggregates on read and write so callers cannot mutate stored state, record persisted events, and mirror every conditional write guard faithfully.

Match the exact fields each real Postgres method checks and writes: `InMemoryUserRepository.UpdatePassword` updates only the hash when `u.PasswordHash() == expectedHash`, and `UpdateRole` updates only the role when `u.Role() == expectedRole`. Run the same contract test against both the fake and Postgres.

**Bad**: unguarded map, no revision check, or a mocking framework asserting call order.

```go
type StubOrderRepo struct {
	Orders map[domain.OrderID]*domain.Order // data race under -race; caller shares pointer
}

func (s *StubOrderRepo) Update(_ context.Context, o *domain.Order, _ int64, _ []domain.OrderEvent) error {
	s.Orders[o.ID()] = o // ignores expectedRevision and owner; broken use cases pass tests
	return nil
}
```

Mocking libraries (`gomock`, `testify/mock`) are banned by `depguard` (BP-26).

**Good**

```go
// internal/orders/application/fakes/fakes.go
type storedOrder struct {
	order    *domain.Order
	revision int64
}

type InMemoryOrderRepository struct {
	mu     sync.Mutex
	orders map[domain.OrderID]storedOrder
	events []domain.OrderEvent
}

func (r *InMemoryOrderRepository) Update(
	ctx context.Context,
	order *domain.Order,
	expectedRevision int64,
	events []domain.OrderEvent,
) error {
	if err := ctx.Err(); err != nil {
		return domain.NewOrderInfraError(err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, exists := r.orders[order.ID()]
	if !exists || rec.order.CustomerID() != order.CustomerID() || rec.revision != expectedRevision {
		return domain.ErrOrderConflict
	}
	r.orders[order.ID()] = storedOrder{order: cloneOrder(order), revision: rec.revision + 1}
	r.events = append(r.events, events...)
	return nil
}
```

`cloneOrder` rehydrates via `domain.OrderFromPersistence`, keeping test fakes isolated from caller mutations and verifying round-trip consistency on every write.

## Pitfalls

- Accepting raw `string` emails on `UserRepository.FindByEmail` lets `"Ana@Example.com"` and `"ana@example.com"` diverge; take `domain.Email` (APP-03).
- Putting `InMemoryOrderRepository` in `usecases_test.go` forces `internal/api/httpapi_test` to duplicate fakes instead of importing `internal/orders/application/fakes` (APP-15).
- A fake `Update` that ignores `expectedRevision` or overwrites all columns hides lost-update bugs until production (APP-05, APP-15).
- Returning `nil` from `FindByID` on a cancelled context instead of `domain.NewOrderInfraError(ctx.Err())` masks transport failures as "not found" (APP-03, APP-15).
- Adding list queries (`ListForCustomer`) onto `OrderRepository` mixes read projections into the write port; keep them on `OrderQueries` (APP-04).
