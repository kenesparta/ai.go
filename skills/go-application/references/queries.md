# Queries

The read side: `<Agg>Queries` interfaces that return view structs and paginated summaries, never aggregates. Views live in `internal/<bc>/application/` with zero `json` tags; adapters select only the columns they return and project views into HTTP response DTOs (see the `go-adapters` skill).

Contents:

1. [APP-04 Repository writes, Queries reads](#app-04-repository-writes-queries-reads)
2. [APP-07 No pass-through use cases](#app-07-no-pass-through-use-cases)
3. [APP-16 Paginate with a capped PageRequest](#app-16-paginate-with-a-capped-pagerequest)
4. [Pitfalls](#pitfalls)

---

## APP-04 Repository writes, Queries reads

`OrderRepository` loads, inserts and updates one `*domain.Order`. Lists, filters and projections belong on `OrderQueries`, returning `*OrderView` or `sharedkernel.Page[OrderSummary]`. A view may hold typed IDs and enums (`domain.OrderID`, `domain.OrderStatus`, `domain.Currency`), but no aggregates and no mutating VOs — amounts are plain `TotalCents int64`. Order bulk view struct fields from largest to smallest alignment to avoid padding waste (PRF-04).

**Bad**: adding a list method to the write repository that hydrates full aggregates.

```go
type OrderRepository interface {
	// Loads every order and all its lines just to render ten summary rows.
	ListForCustomer(ctx context.Context, owner sharedkernel.UserID) ([]*domain.Order, error)
}
```

**Good**

```go
// internal/orders/application/ports.go
type OrderSummary struct {
	PlacedAt   time.Time
	Currency   domain.Currency
	Status     domain.OrderStatus
	ID         domain.OrderID
	TotalCents int64
	LineCount  int32
}

type OrderFilter struct {
	Status *domain.OrderStatus
}

type OrderQueries interface {
	FindView(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (*OrderView, error)
	ListForCustomer(
		ctx context.Context,
		owner sharedkernel.UserID,
		filter OrderFilter,
		page sharedkernel.PageRequest,
	) (sharedkernel.Page[OrderSummary], error)
}
```

Filtering, sorting and counting happen in the query adapter, never by loading all rows into memory and filtering in Go.

## APP-07 No pass-through use cases

A use case that only forwards arguments to `OrderQueries` adds a struct, constructor and wiring field while deciding nothing. When a read has no business logic beyond owner scoping, the handler calls `OrderQueries` directly. Owner-scoped methods require `owner sharedkernel.UserID` as a non-pointer value — never `*sharedkernel.UserID` where `nil` means "all customers".

**Bad**: a pass-through struct that adds boilerplate and zero decisions.

```go
type GetOrder struct {
	queries OrderQueries
}

func NewGetOrder(queries OrderQueries) *GetOrder {
	return &GetOrder{queries: queries}
}

func (uc *GetOrder) Execute(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (*OrderView, error) {
	return uc.queries.FindView(ctx, id, owner)
}
```

**Good**: the handler calls `OrderQueries.FindView` directly with the verified caller's ID.

```go
// In internal/api/httpapi/orders.go:
view, err := h.deps.OrderQueries.FindView(r.Context(), id, actor.ID)
if err != nil {
	WriteProblem(w, r, h.deps.Logger, FromOrderError(err))
	return
}
if view == nil {
	WriteProblem(w, r, h.deps.Logger, FromOrderError(domain.ErrOrderNotFound))
	return
}
writeJSON(w, http.StatusOK, toOrderResponse(view))
```

Introduce a read use case only when it owns real logic: combining multiple ports, enforcing a policy beyond ownership, or computing a derived domain decision.

## APP-16 Paginate with a capped PageRequest

Every list method takes `sharedkernel.PageRequest` and returns `sharedkernel.Page[T]{Items, Total}`. `sharedkernel.NewPageRequest(limit, offset)` rejects negative limits or offsets, applies the default limit (50) when `limit == 0`, and caps `limit` at `MaxPageLimit` (100), so no caller can request the whole table. Use keyset/cursor pagination only when deep pages over large append-heavy tables require it.

Read `Items` and `Total` with the same owner and filter from a **single consistent snapshot**, including `Total` on empty pages beyond the end. In `InMemoryOrderRepository`, compute both under one `r.mu.Lock()`. In Postgres, run both statements in one read-only `pgx.RepeatableRead` transaction (or a single query that still reports the true count when the page slice is empty). Under default `ReadCommitted`, a concurrent `ConfirmOrder` between the rows query and count query can return one placed order alongside `Total: 0`.

**Bad**: trusting the caller's raw limit and omitting the total count.

```go
type OrderQueries interface {
	// ?limit=2000000000 allocates and scans every order in the table.
	ListForCustomer(ctx context.Context, owner sharedkernel.UserID, limit, offset int32) ([]OrderSummary, error)
}
```

**Good**

```go
pageReq, err := sharedkernel.NewPageRequest(limit, offset) // rejects < 0, defaults 50, caps 100
if err != nil {
	return sharedkernel.Page[OrderSummary]{}, err
}
return queries.ListForCustomer(ctx, actor.ID, application.OrderFilter{Status: status}, pageReq)
```

In `InMemoryOrderRepository.ListForCustomer`, preserve the matching `Total` even when `int(page.Offset()) >= len(matched)`:

```go
total := int64(len(matched))
start := int(page.Offset())
if start >= len(matched) {
	return sharedkernel.Page[application.OrderSummary]{Items: nil, Total: total}, nil
}
end := min(start+int(page.Limit()), len(matched))
return sharedkernel.Page[application.OrderSummary]{
	Items: slices.Clone(matched[start:end]),
	Total: total,
}, nil
```

## Pitfalls

- Loading full `*domain.Order` aggregates through `OrderRepository` and filtering in memory grows linearly with table size and breaks totals (APP-04).
- Embedding `domain.Money` or `domain.DeliveryAddress` into `OrderSummary` drags domain invariants into a display projection (APP-04).
- Making `owner` a `*sharedkernel.UserID` pointer where `nil` skips the `WHERE customer_id = $1` clause turns one nil bug into a cross-tenant leak (APP-07).
- Running rows and `COUNT(*)` in two separate auto-committed statements lets concurrent status transitions produce inconsistent `Items` and `Total` (APP-16).
- Returning `Total: 0` when an offset lands past the last item breaks pagination UIs that compute page counts from `Total` (APP-16).
