# Concurrency

Contents:

- [BP-11 Keep library APIs synchronous](#bp-11-keep-library-apis-synchronous)
- [BP-12 Never hold a mutex across IO or copy sync primitives](#bp-12-never-hold-a-mutex-across-io-or-copy-sync-primitives)
- [BP-13 Bound concurrency and document goroutine exits](#bp-13-bound-concurrency-and-document-goroutine-exits)
- [BP-14 Pass context with deadlines and close response bodies](#bp-14-pass-context-with-deadlines-and-close-response-bodies)
- [BP-15 Run independent IO concurrently with errgroup](#bp-15-run-independent-io-concurrently-with-errgroup)
- [Pitfalls](#pitfalls)

## BP-11 Keep library APIs synchronous

Go makes spawning a goroutine trivial at the call site, so library functions should be synchronous and return `(T, error)`. Spawning background goroutines inside a helper hides lifetime ownership, complicates error handling and causes leaks when callers cancel early. For long CPU-bound loops, check `ctx.Err()` periodically and return early when cancelled.

**Bad**: spawns an unowned goroutine that leaks if the caller stops reading `ch`.

```go
func TotalAsync(orders []*domain.Order) <-chan domain.Money {
	ch := make(chan domain.Money)
	go func() {
		defer close(ch)
		for _, o := range orders {
			ch <- o.Total() // blocks forever if caller returns early
		}
	}()
	return ch
}
```

**Good**: synchronous function with clean cancellation; callers decide whether to run it in a goroutine.

```go
func BatchTotals(ctx context.Context, orders []*domain.Order) ([]domain.Money, error) {
	totals := make([]domain.Money, 0, len(orders))
	for _, o := range orders {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		totals = append(totals, o.Total())
	}
	return totals, nil
}
```

## BP-12 Never hold a mutex across IO or copy sync primitives

Holding a `sync.Mutex` or `sync.RWMutex` across a network call, database query or arbitrary callback stalls every other goroutine waiting on the lock and invites deadlocks. Perform I/O first, then acquire the lock only around the brief in-memory update. Never copy a struct containing a `sync.Mutex`, `sync.RWMutex`, or `sync.WaitGroup` by value (`go vet` copylocks): pass pointers (`*PriceCache`) and keep pointer receivers. Immutable shared state (validated `Config`, compiled tables) needs no lock at all.

**Bad**: holds the write lock across `catalog.UnitPrices` network I/O.

```go
type PriceCache struct {
	mu      sync.Mutex
	catalog application.Catalog
	prices  map[domain.SKU]domain.Money
}

func (c *PriceCache) Refresh(ctx context.Context, skus []domain.SKU) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	fresh, err := c.catalog.UnitPrices(ctx, skus) // stalls every caller on slow I/O
	if err != nil {
		return err
	}
	maps.Copy(c.prices, fresh)
	return nil
}
```

**Good**: fetch outside the lock, then update memory briefly.

```go
func (c *PriceCache) Refresh(ctx context.Context, skus []domain.SKU) error {
	fresh, err := c.catalog.UnitPrices(ctx, skus)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	maps.Copy(c.prices, fresh)
	return nil
}
```

## BP-13 Bound concurrency and document goroutine exits

Launching `go func()` for every item in a 50,000-command batch exhausts memory and Postgres connection pools. Bound fan-out with `errgroup.SetLimit(n)` or a buffered semaphore channel, size work channels explicitly, and know when every goroutine exits (on `ctx.Done()` or channel close). When callers need results matched to inputs—including duplicate inputs—write each outcome into its preallocated slot `results[i]` rather than appending in completion order.

**Bad**: unbounded goroutines, ignored errors, and no exit tracking.

```go
func ShipBatch(ctx context.Context, ship *application.ShipOrder, cmds []application.ShipOrderCommand) {
	for _, cmd := range cmds {
		go func() {
			_, _ = ship.Execute(ctx, cmd) // unbounded fan-out; results and errors lost
		}()
	}
}
```

**Good**: bounded concurrency with `errgroup.SetLimit`, positional results, and guaranteed join before return.

```go
type ShipResult struct {
	Outcome application.ShipOutcome
	Err     error
}

// ShipBatch runs at most maxConcurrent shipments and returns results in cmds index order.
func ShipBatch(ctx context.Context, ship *application.ShipOrder, cmds []application.ShipOrderCommand, maxConcurrent int) []ShipResult {
	results := make([]ShipResult, len(cmds))
	var g errgroup.Group
	g.SetLimit(maxConcurrent)
	for i, cmd := range cmds {
		g.Go(func() error {
			callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			outcome, err := ship.Execute(callCtx, cmd)
			results[i] = ShipResult{Outcome: outcome, Err: err}
			return nil
		})
	}
	_ = g.Wait()
	return results
}
```

## BP-14 Pass context with deadlines and close response bodies

Every network, database or blocking I/O function takes `ctx context.Context` as its first parameter (`noctx`) and never stores `context.Context` inside a struct (`tools/checkrules`). Attach a deadline (`context.WithTimeout`) and always `defer resp.Body.Close()` after checking `err == nil` (`bodyclose`). Never use `http.Get`, `http.Post` or `http.DefaultClient` (`forbidigo`): share a configured `*http.Client` with timeouts (ADP-27).

In consumer loops selecting on a channel and `ctx.Done()`, check `ctx.Err()` first so a cancelled context does not pick another ready command, and exit cleanly when the channel closes.

**Bad**: stores `ctx` in a struct, uses `http.DefaultClient`, no timeout, leaks `resp.Body`.

```go
type WarehouseClient struct {
	ctx context.Context // forbidden: context stored in struct
}

func (c *WarehouseClient) Ping(url string) error {
	resp, err := http.Get(url) // no ctx, no timeout, default client
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode) // leaks resp.Body
	}
	return nil
}
```

**Good**: `ctx` first with explicit timeout, shared `*http.Client`, and closed body.

```go
type WarehouseClient struct {
	http *http.Client
}

func (c *WarehouseClient) Ping(ctx context.Context, url string) error {
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build ping request: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("ping warehouse: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("warehouse ping status %d", resp.StatusCode)
	}
	return nil
}
```

## BP-15 Run independent IO concurrently with errgroup

Running two independent read queries sequentially doubles latency. Use `errgroup.WithContext(ctx)` so both run concurrently and cancel the sibling if either fails. Keep dependent steps sequential (load order, apply transition, update revision) and never share one `pgx.Tx` concurrently across goroutines.

**Bad**: waits for `FindView` before starting an independent `ListForCustomer` read.

```go
view, err := queries.FindView(ctx, id, owner)
if err != nil {
	return nil, err
}
recent, err := queries.ListForCustomer(ctx, owner, application.OrderFilter{}, page)
if err != nil {
	return nil, err
}
```

**Good**: runs both independent queries concurrently and cancels on the first error.

```go
func LoadDashboard(
	ctx context.Context,
	queries application.OrderQueries,
	id domain.OrderID,
	owner sharedkernel.UserID,
) (*application.OrderView, sharedkernel.Page[application.OrderSummary], error) {
	page, err := sharedkernel.NewPageRequest(5, 0)
	if err != nil {
		return nil, sharedkernel.Page[application.OrderSummary]{}, err
	}
	var (
		view   *application.OrderView
		recent sharedkernel.Page[application.OrderSummary]
	)
	g, gCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		view, err = queries.FindView(gCtx, id, owner)
		return err
	})
	g.Go(func() error {
		var err error
		recent, err = queries.ListForCustomer(gCtx, owner, application.OrderFilter{}, page)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, sharedkernel.Page[application.OrderSummary]{}, err
	}
	return view, recent, nil
}
```

## Pitfalls

- Calling `defer cancel()` inside a loop leaks timers until the enclosing function returns; wrap each iteration's call in a helper function or goroutine body (BP-14).
- Using a value receiver on a struct that holds `sync.Mutex` copies the lock on every call and silently breaks mutual exclusion (`go vet` copylocks, BP-12).
- Failing to drain or close `resp.Body` prevents `http.Transport` from reusing TCP keep-alive connections (`bodyclose`, BP-14, PRF-07).
- Selecting on `select { case <-ctx.Done(): return; case cmd, ok := <-cmds: ... }` without checking `if !ok { return }` spins forever once `cmds` closes (BP-13, BP-14).
- Spawning goroutines on a single `pgx.Tx` causes driver races because a Postgres connection executes one query at a time (BP-15).
