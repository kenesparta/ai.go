# Postgres with `pgx/v5` and `sqlc`

Repositories, query ports and catalog adapters in `internal/api/pgstore`. Static SQL queries are compiled and type-checked by `sqlc` (`sql_package: "pgx/v5"`) with generated code checked for drift in CI.

Contents:

1. [ADP-10 Rows go through the VOs](#adp-10-rows-go-through-the-vos)
2. [ADP-11 Scope writes and owned reads](#adp-11-scope-writes-and-owned-reads)
3. [ADP-12 Uniqueness lives in the database](#adp-12-uniqueness-lives-in-the-database)
4. [ADP-13 Creation is insert-only](#adp-13-creation-is-insert-only)
5. [ADP-14 Bind values, never identifiers](#adp-14-bind-values-never-identifiers)
6. [ADP-15 Select what you return](#adp-15-select-what-you-return)
7. [ADP-16 Instants and NULLs](#adp-16-instants-and-nulls)
8. [ADP-17 Keep the driver error](#adp-17-keep-the-driver-error)
9. [ADP-18 Migrations and indexes](#adp-18-migrations-and-indexes)
10. [ADP-19 Test against real Postgres](#adp-19-test-against-real-postgres)
11. [ADP-30 Search input](#adp-30-search-input)
12. [Pitfalls](#pitfalls)

---

## ADP-10 Rows go through the VOs

Define one `<Agg>Row` (or `sqlc`-generated struct) per stored shape and convert it through `toDomainOrder(row)` by building every VO and calling `domain.OrderFromPersistence`. A malformed stored value becomes `domain.NewOrderCorruptError(...)` (HTTP 500), never a default, panic or skipped row.

**Bad**: defaulting unknown statuses, silently skipping malformed lines, or panicking on bad rows.

```go
func toDomainOrderBad(row OrderRow) *domain.Order {
	status, err := domain.ParseOrderStatus(row.Status)
	if err != nil {
		status = domain.StatusPlaced // silently hides data corruption
	}
	var lines []domain.OrderLine
	for i := range row.SKUs {
		sku, err := domain.ParseSKU(row.SKUs[i])
		if err != nil {
			continue // corrupt line disappears
		}
		// ...
	}
	o, err := domain.OrderFromPersistence(id, customerID, status, addr, lines, row.PlacedAt, row.ShippedAt)
	if err != nil {
		panic(err) // crashes server on stored data bug
	}
	return o
}
```

**Good**: validate every parallel array element, parse every VO, and return `NewOrderCorruptError` on any violation.

```go
func toDomainOrder(row OrderRow) (*application.LoadedOrder, error) {
	n := len(row.SKUs)
	if len(row.Quantities) != n || len(row.UnitPrices) != n || len(row.Currencies) != n {
		return nil, domain.NewOrderCorruptError("mismatched line arrays")
	}
	id, err := domain.OrderIDFromUUID(row.ID)
	if err != nil {
		return nil, domain.NewOrderCorruptError("id")
	}
	customerID, err := sharedkernel.UserIDFromUUID(row.CustomerID)
	if err != nil {
		return nil, domain.NewOrderCorruptError("customer_id")
	}
	status, err := domain.ParseOrderStatus(row.Status)
	if err != nil {
		return nil, domain.NewOrderCorruptError("status")
	}
	addr, err := domain.NewDeliveryAddress(row.Street, row.City, row.PostalCode)
	if err != nil {
		return nil, domain.NewOrderCorruptError("address")
	}
	lines := make([]domain.OrderLine, 0, n)
	for i := range n {
		sku, err := domain.ParseSKU(row.SKUs[i])
		if err != nil {
			return nil, domain.NewOrderCorruptError("sku")
		}
		qty, err := domain.NewQuantity(row.Quantities[i])
		if err != nil {
			return nil, domain.NewOrderCorruptError("quantity")
		}
		cur, err := domain.ParseCurrency(row.Currencies[i])
		if err != nil {
			return nil, domain.NewOrderCorruptError("currency")
		}
		price, err := domain.NewMoney(row.UnitPrices[i], cur)
		if err != nil {
			return nil, domain.NewOrderCorruptError("unit_price")
		}
		line, err := domain.NewOrderLine(sku, qty, price)
		if err != nil {
			return nil, domain.NewOrderCorruptError("line")
		}
		lines = append(lines, line)
	}
	order, err := domain.OrderFromPersistence(id, customerID, status, addr, lines, row.PlacedAt, row.ShippedAt)
	if err != nil {
		return nil, err
	}
	return &application.LoadedOrder{Order: order, Revision: row.Revision}, nil
}
```

Preserve parent rows with `LEFT JOIN order_lines l ON l.order_id = o.id` and `array_remove(array_agg(l.sku ORDER BY l.position), NULL)` on each array column so an order with zero lines still loads and fails `OrderFromPersistence` as `ErrOrderCorrupt` instead of vanishing behind an `INNER JOIN`. Read `o.revision` in the same query so no second read can mix revisions.

## ADP-11 Scope writes and owned reads

Every owned read filters by `id` and `customer_id`. Every order update filters by `id`, `customer_id` and `expectedRevision`, increments `revision = revision + 1` even on same-status edits, checks `tag.RowsAffected() == 0` for `domain.ErrOrderConflict`, and replaces lines and appends outbox events inside the same `pgx.Tx` only after the guarded `UPDATE` succeeds.

**Bad**: read, check in Go, then run an unconditional update.

```go
var status string
_ = r.pool.QueryRow(ctx, "SELECT status FROM orders WHERE id = $1", id.UUID()).Scan(&status)
if status == "placed" {
	// Another goroutine can confirm or edit lines right here.
	_, _ = r.pool.Exec(ctx, "UPDATE orders SET status = 'cancelled' WHERE id = $1", id.UUID())
}
```

**Good**

```go
func (r *PgOrderRepository) Update(
	ctx context.Context,
	order *domain.Order,
	expectedRevision int64,
	events []domain.OrderEvent,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.NewOrderInfraError(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`UPDATE orders
		 SET status = $1, shipped_at = $2, revision = revision + 1
		 WHERE id = $3 AND customer_id = $4 AND revision = $5`,
		order.Status().String(), order.ShippedAt(),
		order.ID().UUID(), order.CustomerID().UUID(), expectedRevision,
	)
	if err != nil {
		return mapWriteError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrOrderConflict
	}
	if err := replaceLines(ctx, tx, order); err != nil {
		return err
	}
	if err := AppendOutbox(ctx, tx, events); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.NewOrderInfraError(err)
	}
	return nil
}
```

## ADP-12 Uniqueness lives in the database

Enforce uniqueness with a Postgres `UNIQUE` constraint and translate SQLSTATE `23505` (`*pgconn.PgError`) into `domain.ErrOrderConflict` or `domain.ErrUserEmailTaken`. A prior `FindByEmail` lookup is only a fast path. Deduplicate live data in a migration before adding a new unique constraint.

**Bad**: relying on a pre-check without mapping `23505`.

```go
if _, err := r.pool.Exec(ctx, insertUserSQL, args...); err != nil {
	return domain.NewUserInfraError(err) // concurrent duplicate sign-up returns 500 instead of 409
}
```

**Good**

```go
func mapWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrOrderConflict
	}
	return domain.NewOrderInfraError(err)
}
```

## ADP-13 Creation is insert-only

Use cases generate IDs (`domain.NewOrderID()`), so `Insert` executes a plain `INSERT` with an explicit column list inside a `pgx.Tx`. Never add a client-reachable `ON CONFLICT DO UPDATE` upsert and never bind request DTOs directly into SQL.

**Bad**: client-reachable upsert overwrites an existing customer's row on a replayed ID.

```go
_, err := tx.Exec(ctx,
	`INSERT INTO orders (id, customer_id, status, street, city, postal_code, placed_at)
	 VALUES ($1, $2, 'placed', $3, $4, $5, now())
	 ON CONFLICT (id) DO UPDATE SET customer_id = EXCLUDED.customer_id`,
	req.ID, req.CustomerID, req.Street, req.City, req.PostalCode,
)
```

**Good**: bind only validated aggregate accessors into an insert-only statement.

```go
_, err := tx.Exec(ctx,
	`INSERT INTO orders (id, customer_id, status, street, city, postal_code, placed_at, shipped_at, revision)
	 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 0)`,
	order.ID().UUID(), order.CustomerID().UUID(), order.Status().String(),
	order.Address().Street(), order.Address().City(), order.Address().PostalCode(),
	order.PlacedAt(), order.ShippedAt(),
)
```

## ADP-14 Bind values, never identifiers

Every value is a `$1` bind parameter verified by `sqlc`; never build SQL with `fmt.Sprintf` (`gosec` G201/G202). Map dynamic sort keys through a closed enum `switch` or static SQL `CASE`.

**Bad**

```go
q := fmt.Sprintf("SELECT id FROM orders WHERE customer_id = '%s' ORDER BY %s", owner, sortParam) // SQL injection
rows, err := r.pool.Query(ctx, q)
```

**Good**

```go
type OrderSort string

const (
	SortNewest  OrderSort = "newest"
	SortLargest OrderSort = "largest"
)

rows, err := r.pool.Query(ctx, `
	SELECT o.id FROM orders o JOIN order_lines l ON l.order_id = o.id
	WHERE o.customer_id = $1
	GROUP BY o.id
	ORDER BY CASE WHEN $2 = 'largest' THEN sum(l.quantity::bigint * l.unit_price_cents) END DESC NULLS LAST,
	         o.placed_at DESC, o.id DESC
	LIMIT $3 OFFSET $4`,
	owner.UUID(), string(sort), page.Limit(), page.Offset(),
)
```

## ADP-15 Select what you return

Name explicit columns, never load secrets (`password_hash`) in list queries, apply `LIMIT` from `PageRequest`, batch lookups with `= ANY($1)`, and always `defer rows.Close()` and check `rows.Err()` (`sqlclosecheck`, `rowserrcheck`).

In `PgOrderQueries.ListForCustomer`, run the page query and `COUNT(*)` inside one read-only `pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}` transaction so `Items` and `Total` share one snapshot even for empty pages beyond the end (APP-16). Preserve empty orders with `LEFT JOIN` and guard totals in SQL so mixed currencies or `int64` overflow decode as `nil` (`*int64`) and surface `domain.NewOrderCorruptError("lines")`:

```sql
CASE WHEN count(l.sku) > 0
      AND min(l.currency) = max(l.currency)
      AND sum(l.quantity::numeric * l.unit_price_cents) <= 9223372036854775807
     THEN sum(l.quantity::numeric * l.unit_price_cents)::bigint
END AS total_cents
```

**Bad**: N+1 queries and missing `rows.Err()` check.

```go
for _, sku := range skus { // N round trips
	_ = r.pool.QueryRow(ctx, "SELECT * FROM catalog_items WHERE sku = $1", sku.String()).Scan(/* ... */)
}
```

**Good**: single `= ANY($1)` query closing `rows` and checking `rows.Err()`.

```go
func (c *PgCatalog) UnitPrices(ctx context.Context, skus []domain.SKU) (map[domain.SKU]domain.Money, error) {
	raw := make([]string, len(skus))
	for i, s := range skus {
		raw[i] = s.String()
	}
	rows, err := c.pool.Query(ctx,
		`SELECT sku, unit_price_cents, currency FROM catalog_items WHERE sku = ANY($1)`, raw,
	)
	if err != nil {
		return nil, domain.NewOrderInfraError(err)
	}
	defer rows.Close()

	prices := make(map[domain.SKU]domain.Money, len(skus))
	for rows.Next() {
		var rawSKU, rawCur string
		var cents int64
		if err := rows.Scan(&rawSKU, &cents, &rawCur); err != nil {
			return nil, domain.NewOrderInfraError(err)
		}
		sku, err := domain.ParseSKU(rawSKU)
		if err != nil {
			return nil, domain.NewOrderCorruptError("catalog_sku")
		}
		cur, err := domain.ParseCurrency(rawCur)
		if err != nil {
			return nil, domain.NewOrderCorruptError("catalog_currency")
		}
		money, err := domain.NewMoney(cents, cur)
		if err != nil {
			return nil, domain.NewOrderCorruptError("catalog_price")
		}
		prices[sku] = money
	}
	if err := rows.Err(); err != nil {
		return nil, domain.NewOrderInfraError(err)
	}
	return prices, nil
}
```

## ADP-16 Instants and NULLs

Use `TIMESTAMPTZ` (UTC) for every timestamp (`tools/checkrules` rejects bare `TIMESTAMP` in `migrations/*.sql`) and map nullable columns to pointers (`*time.Time`, `*string`) or `pgtype` nullables — never `""`, `0`, or `1970-01-01` sentinels. Enforce state-dependent optionality with SQL `CHECK` constraints.

**Bad**

```sql
shipped_at timestamp NOT NULL DEFAULT '1970-01-01' -- drops zone and uses epoch sentinel
```

**Good**

```sql
placed_at  timestamptz NOT NULL,
shipped_at timestamptz,
CHECK ((status = 'shipped') = (shipped_at IS NOT NULL))
```

## ADP-17 Keep the driver error

Wrap driver or I/O failures in `domain.NewOrderInfraError(err)` (which preserves the cause in `Unwrap()` for single-point `slog` logging). Never discard the error or turn a failed query into `nil, nil` or an empty slice — an unreadable source in a sync or cleanup loop looks empty and deletes valid target state.

**Bad**

```go
rows, err := r.pool.Query(ctx, listSQL, owner.UUID())
if err != nil {
	return nil, nil // swallows DB outage as "no orders"
}
```

**Good**

```go
rows, err := r.pool.Query(ctx, listSQL, owner.UUID())
if err != nil {
	return sharedkernel.Page[application.OrderSummary]{}, domain.NewOrderInfraError(err)
}
```

Check `errors.Is(err, pgx.ErrNoRows)` explicitly for `QueryRow`: return `nil, nil` only on `pgx.ErrNoRows`, and `nil, domain.NewOrderInfraError(err)` for every other error.

## ADP-18 Migrations and indexes

Schema changes live strictly in new versioned SQL files under `migrations/` (or `cmd/desktop/migrations/` for desktop). Never edit, rename or delete an applied migration (`tools/checkrules --base` and CI reject changes to files existing on the base branch). Columns added to populated tables are nullable or backfilled in the same migration before `SET NOT NULL`. Index frequent filter and sort predicates.

**Bad**: editing `migrations/20261009000001_orders.sql` after deployment or adding `NOT NULL` with no default.

```sql
-- Editing an applied migration breaks deployed environments and fails CI.
ALTER TABLE orders ADD COLUMN gift_note text NOT NULL; -- fails when orders already has rows
```

**Good**: add a new timestamped migration file.

```sql
-- migrations/20261221000001_orders_gift_note.sql
ALTER TABLE orders ADD COLUMN gift_note text;
CREATE INDEX orders_customer_placed_at_idx ON orders (customer_id, placed_at DESC, id DESC);
```

## ADP-19 Test against real Postgres

`CHECK` constraints, `23505` unique violations, `RepeatableRead` snapshots, `FOR UPDATE SKIP LOCKED` and NULL round trips only exist in Postgres. Test `internal/api/pgstore` against real Postgres using `testcontainers-go` and the real `migrations/` files.

**Bad**: testing `PgOrderRepository` against SQLite or a hand-stubbed driver that ignores `CHECK` constraints and SQLSTATE codes.

**Good**

```go
func openTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	ctr, err := postgres.Run(ctx, "postgres:17-alpine",
		postgres.WithDatabase("orders_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() { _ = ctr.Terminate(context.Background()) })

	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)
	applyMigrations(t, ctx, pool)
	return pool
}
```

## ADP-30 Search input

Never pass untrusted input to `to_tsquery` (`tools/checkrules` bans it): operator characters (`&`, `|`, `!`, `(`) trigger Postgres syntax errors and 500s. Use `websearch_to_tsquery` or `plainto_tsquery`, and escape `\`, `%` and `_` before `LIKE`/`ILIKE` with `ESCAPE '\'`.

**Bad**

```go
rows, err := r.pool.Query(ctx,
	`SELECT sku, name FROM catalog_items WHERE search @@ to_tsquery('simple', $1)`, rawQuery,
) // input "mug & !(blue" -> SQLSTATE 42601 -> 500
```

**Good**

```go
func EscapeLike(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r == '\\' || r == '%' || r == '_' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Full-text search:
// SELECT sku, name FROM catalog_items
// WHERE search @@ websearch_to_tsquery('simple', $1)
// ORDER BY ts_rank(search, websearch_to_tsquery('simple', $1)) DESC, sku
// LIMIT $2
// Prefix search: WHERE name ILIKE $1 || '%' ESCAPE '\'  with $1 = EscapeLike(prefix)
```

## Pitfalls

- Using `INNER JOIN order_lines` silently hides an order whose lines were corrupted/deleted instead of surfacing `ErrOrderCorrupt` (ADP-10).
- Ignoring `tag.RowsAffected() == 0` on `UPDATE` lets a stale write overwrite lines and emit duplicate outbox events (ADP-11).
- Forgetting `defer rows.Close()` or `if err := rows.Err(); err != nil` leaks pool connections and swallows mid-stream read errors (ADP-15).
- Converting `len(lines)` to `int32` without bounds checks risks overflow (`gosec` G115); `MaxOrderLines` bounds it (BP-07).
- Checking `err == pgx.ErrNoRows` directly instead of `errors.Is(err, pgx.ErrNoRows)` fails when errors are wrapped (BP-03, ADP-17).
- Creating a separate `pgxpool.Pool` inside each repository exhausts Postgres `max_connections` (ADP-23).
