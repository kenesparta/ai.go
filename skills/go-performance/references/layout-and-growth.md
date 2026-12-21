# Layout, data structures and long-running growth

Bulk struct alignment and size locks, bounded owner-scoped caches with miss coalescing, bounded per-connection memory, linear access patterns, GC scan reduction and diagnosing live heap versus RSS before tuning `GOMEMLIMIT` and `GOGC` (`go.dev/doc/gc-guide`). Good examples come from `internal/orders/application`, `internal/orders/domain`, `internal/api/cache/cache.go` and `internal/api/manifest/manifest.go`.

Contents:

- [PRF-04 Lock bulk struct sizes and field alignment](#prf-04-lock-bulk-struct-sizes-and-field-alignment)
- [PRF-08 Bounded caches, scoped keys and miss coalescing](#prf-08-bounded-caches-scoped-keys-and-miss-coalescing)
- [PRF-09 Bound memory and goroutines per connection](#prf-09-bound-memory-and-goroutines-per-connection)
- [PRF-10 Pick the data structure for the access pattern](#prf-10-pick-the-data-structure-for-the-access-pattern)
- [PRF-11 Reduce GC scan and heap overhead cheapest step first](#prf-11-reduce-gc-scan-and-heap-overhead-cheapest-step-first)
- [PRF-12 Diagnose heap and goroutines before tuning GC](#prf-12-diagnose-heap-and-goroutines-before-tuning-gc)
- [Pitfalls](#pitfalls)

## PRF-04 Lock bulk struct sizes and field alignment

Go structs do not reorder fields automatically. Interleaving small fields (`bool`, `int32`) between 8-byte aligned fields (`time.Time`, `string`, `int64`) inserts alignment padding that multiplies across millions of rows. Order fields in bulk types from largest alignment to smallest (`govet` / `fieldalignment` analyzer) and lock the byte size in a unit test with `<=` so accidental growth fails CI.

**Bad**: interleaved fields waste padding bytes with no size test.

```go
type LooseSummary struct {
	LineCount  int32              // 4 bytes + 4 bytes padding
	PlacedAt   time.Time          // 24 bytes
	IsGift     bool               // 1 byte + 7 bytes padding
	TotalCents int64              // 8 bytes
	Status     domain.OrderStatus // 16 bytes
}
```

**Good**: fields ordered by alignment (`internal/orders/application/ports.go`) and locked by unit tests (`usecases_test.go`, `order_test.go`).

```go
// OrderSummary orders fields from largest alignment to smallest to avoid padding waste (PRF-04).
type OrderSummary struct {
	PlacedAt   time.Time
	Currency   domain.Currency
	Status     domain.OrderStatus
	ID         domain.OrderID
	TotalCents int64
	LineCount  int32
}

func TestOrderSummarySizeLock(t *testing.T) {
	if sz := reflect.TypeOf(application.OrderSummary{}).Size(); sz > 88 {
		t.Errorf("OrderSummary size = %d bytes, want <= 88 (PRF-04)", sz)
	}
}
```

Lock only bulk types (`OrderSummary`, `Money`, catalog entries, queue records) and assert `<=` rather than `==` so future shrinkages stay valid.

## PRF-08 Bounded caches, scoped keys and miss coalescing

Add a cache only after a measurement shows the read is a bottleneck (PRF-01). Every cache or map keyed by external input needs:
1. **Hard entry cap** (`MaxViews`) and TTL/eviction policy—never an unbounded `map`. For rate limiters (`auth.LoginLimiter`), preserve active live counters and reject unseen keys at capacity (429) without evicting live buckets (SEC-09).
2. **Scope in the key**: include every authorization scope (`cacheKey{owner, id}`, APP-06) so one customer never receives another's cached view.
3. **Miss coalescing** (`golang.org/x/sync/singleflight.Group` or a per-key in-flight waiter) so concurrent misses share one Postgres lookup and cannot let an older slow read overwrite a newer result.
4. **Read-start freshness**: measure `expiresAt := readStart.Add(ttl)` from when the query began, so a slow query cannot serve stale data for another full TTL.

**Bad**: unbounded map keyed by `OrderID` alone (memory leak + cross-customer data leak).

```go
type LooseCache struct {
	mu    sync.Mutex
	views map[domain.OrderID]*application.OrderView // unbounded, missing owner scope
}
```

**Good**: bounded, owner-scoped, coalesced and read-start fresh (`internal/api/cache/cache.go`).

```go
type cacheKey struct {
	owner sharedkernel.UserID
	id    domain.OrderID
}

func (c *CachedOrderQueries) FindView(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (*application.OrderView, error) {
	key := cacheKey{owner: owner, id: id}
	now := c.now()

	c.mu.Lock()
	if entry, ok := c.entries[key]; ok && now.Before(entry.expiresAt) {
		c.mu.Unlock()
		return entry.view, nil
	}
	if call, ok := c.calls[key]; ok {
		c.mu.Unlock()
		select {
		case <-call.done:
			return call.view, call.err
		case <-ctx.Done():
			return nil, domain.NewOrderInfraError(ctx.Err())
		}
	}
	call := &inflight{done: make(chan struct{})}
	c.calls[key] = call
	c.mu.Unlock()

	readStart := c.now()
	view, err := c.inner.FindView(ctx, id, owner)

	c.mu.Lock()
	call.view, call.err = view, err
	close(call.done)
	delete(c.calls, key)
	if err == nil && view != nil {
		expiresAt := readStart.Add(c.ttl)
		if c.now().Before(expiresAt) {
			if _, exists := c.entries[key]; !exists {
				for len(c.entries) >= c.maxSize && len(c.order) > 0 {
					evict := c.order[0]
					c.order = c.order[1:]
					delete(c.entries, evict)
				}
				c.order = append(c.order, key)
			}
			c.entries[key] = cacheEntry{view: view, expiresAt: expiresAt}
		}
	}
	c.mu.Unlock()
	return view, err
}
```

For larger production caches needing LRU/S3-FIFO eviction or weighted byte budgets, pair a bounded library cache (`hashicorp/golang-lru/v2` or `maypok86/otter`) with `singleflight.Group` keyed by `owner + ":" + id.String()`. Never serve write paths from a cache: conditional updates (APP-04, APP-05) require the live row.

## PRF-09 Bound memory and goroutines per connection

Memory per connection multiplied by active connections is a service's RAM floor. Bound concurrent workers/connections with a semaphore or `errgroup.SetLimit(n)` (BP-13), configure `http.Server` timeouts (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, `MaxHeaderBytes`), cap request and line readers (`http.MaxBytesReader`, `io.LimitedReader`), and size per-connection buffers to need.

**Bad**: unbounded goroutine per accepted connection and uncapped line reads.

```go
for {
	conn, err := ln.Accept()
	if err != nil {
		return err
	}
	go func(c net.Conn) {
		defer c.Close()
		// No concurrency cap, no SetReadDeadline, unbounded ReadString allocates until OOM.
		line, _ := bufio.NewReaderSize(c, 1<<20).ReadString('\n')
		handleLine(line)
	}(conn)
}
```

**Good**: bounded concurrency semaphore, explicit connection deadline, and bounded `ReadManifest` streaming.

```go
sem := make(chan struct{}, maxConns)
for {
	conn, err := ln.Accept()
	if err != nil {
		return err
	}
	select {
	case sem <- struct{}{}:
		go func(c net.Conn) {
			defer func() {
				_ = c.Close()
				<-sem
			}()
			_ = c.SetReadDeadline(time.Now().Add(15 * time.Second))
			_, _ = manifest.ReadManifest(c) // bounded bytes, line length and record count
		}(conn)
	default:
		_ = conn.Close() // shed load cleanly instead of growing goroutines unboundedly
	}
}
```

Verify under load with `go tool pprof /debug/pprof/goroutine` that goroutine count returns to baseline when connections close.

## PRF-10 Pick the data structure for the access pattern

Quadratic patterns pass 10-row unit tests and stall production jobs:

| Access pattern | Use | Avoid |
|---|---|---|
| Repeated membership checks | `map[K]struct{}` | `slices.Contains` inside a loop: O(n·m) |
| FIFO queue | Ring buffer or slice queue clearing popped pointer elements (`var zero T; q[0] = zero; q = q[1:]`) | `q = q[1:]` leaving popped pointers alive in the backing array, or `slices.Delete(q, 0, 1)` shifting O(n) |
| Repeated key lookup | `map[K]V` built once | Linear loop per lookup |
| Whole-table export | Streamed `pgx.Rows` (PRF-05) or keyset pagination (`WHERE (placed_at, id) > ($1, $2)`) | `OFFSET` loop rescanning every skipped row |
| Sort once, search many | `slices.SortFunc` + `slices.BinarySearchFunc` | Linear scan per lookup |

**Bad**: O(n·m) slice scan inside a loop (50,000 × 40,000 = 2 billion comparisons).

```go
func ordersToShipSlow(manifestIDs, shipped []domain.OrderID) []domain.OrderID {
	var pending []domain.OrderID
	for _, id := range manifestIDs {
		if !slices.Contains(shipped, id) { // linear scan every iteration
			pending = append(pending, id)
		}
	}
	return pending
}
```

**Good**: `map[domain.OrderID]struct{}` lookup stays O(n) (`internal/api/manifest/manifest.go`).

```go
func OrdersToShip(manifestIDs []domain.OrderID, shipped map[domain.OrderID]struct{}) []domain.OrderID {
	pending := make([]domain.OrderID, 0, len(manifestIDs))
	for _, id := range manifestIDs {
		if _, done := shipped[id]; !done {
			pending = append(pending, id)
		}
	}
	return pending
}
```

## PRF-11 Reduce GC scan and heap overhead cheapest step first

In Go, GC mark cost scales with the number of live **pointers** scanned, not just live bytes (`go.dev/doc/gc-guide`). Reduce long-lived heap and GC scan cost in order, measuring after each step (PRF-03):

1. **Flat value structs over pointer-heavy slices**: `[]CatalogEntry` holds one backing allocation instead of N+1 allocations for `[]*CatalogEntry`. Replacing `*Money` with value `Money` (or an explicit `HasDiscount bool` + value field when appropriate) removes pointer edges the GC must trace; pointer-free structs live in `noscan` spans.
2. **Trim excess slice capacity once loading ends**: `entries = slices.Clip(entries)` releases unused doubling capacity after building a long-lived slice.
3. **Pool transient buffers with `sync.Pool` only after an `allocs` profile**: reset before `Put` and **drop oversized buffers** (`if buf.Cap() <= maxPooledCap`) so a single spike does not pin megabytes per P in the pool.
4. **Intern repeated immutable strings with `unique.Make`** only when a heap profile proves millions of duplicate long-lived strings dominate `inuse_space`.

**Bad**: pointer-heavy slice of heap pointers plus unguarded `sync.Pool`.

```go
type CatalogEntry struct {
	SKU   string
	Name  string
	Price *domain.Money // extra heap allocation + GC pointer per entry
}
var catalog []*CatalogEntry // 5M separate heap objects to scan

func putBuf(p *sync.Pool, b *bytes.Buffer) {
	p.Put(b) // not reset, and a 50 MB spike stays pinned in the pool
}
```

**Good**: flat value slice clipped after load, and a size-capped `sync.Pool` return guard.

```go
type CatalogEntry struct {
	SKU   string
	Name  string
	Price domain.Money
}

func finalizeCatalog(entries []CatalogEntry) []CatalogEntry {
	return slices.Clip(entries) // drops spare doubling capacity once loading finishes
}

const maxPooledBytes = 64 << 10

func putRowBuf(p *sync.Pool, b *bytes.Buffer) {
	if b.Cap() > maxPooledBytes {
		return // let GC reclaim outlier buffers instead of pinning them
	}
	b.Reset()
	p.Put(b)
}
```

## PRF-12 Diagnose heap and goroutines before tuning GC

Before touching `GOMEMLIMIT` or `GOGC`, collect `pprof` `inuse_space`, `pprof` `goroutine`, GC metrics (`GODEBUG=gctrace=1` or `runtime/metrics`), and container RSS across a soak run (`go.dev/doc/gc-guide`):

| `pprof` `inuse_space` | `goroutine` count | Container RSS | Cause | Fix |
|---|---|---|---|---|
| Grows continuously | Flat or growing | Grows to OOM | Memory leak or unbounded map/slice (PRF-08) | Inspect top `inuse_space` call sites and bound or fix retention |
| Flat | Grows continuously | Grows steadily | Goroutine leak (blocked channel, unclosed body, missing deadline) | Inspect `/debug/pprof/goroutine?debug=2` and bound exits (BP-13, PRF-09) |
| Flat (sawtooth) | Flat | Spikes near cgroup limit or high GC CPU % | GC target too loose (OOM) or too tight (CPU) | Set `GOMEMLIMIT` (~80–90% of container memory limit, leaving headroom for OS/CGO/stacks) and tune `GOGC` |

Guiding rules from `go.dev/doc/gc-guide`:
- Always reserve headroom below the container limit (for example, `GOMEMLIMIT=1800MiB` in a 2 GiB container) because `GOMEMLIMIT` governs Go runtime memory, not non-Go allocations or kernel buffers.
- Never set `GOGC=off` without a real `GOMEMLIMIT` and soak test; if live heap approaches `GOMEMLIMIT`, Go runs back-to-back GC cycles (GC thrashing) unless live heap stays safely below the limit.
- Keep `GOGC` / `GOMEMLIMIT` changes only with before/after soak RSS, p99 latency and GC CPU % recorded in `docs/architecture.md` (PRF-03).

## Pitfalls

- Asserting `reflect.TypeOf(T{}).Size() == N` instead of `<= N`, breaking builds if a future Go release shrinks a type (PRF-04).
- Keying `CachedOrderQueries` by `OrderID` alone without `owner`, leaking one customer's order to another (PRF-08, APP-06).
- Calling `slices.Clip` inside a loading loop instead of once after loading finishes (PRF-11).
- Popping from a slice queue with `q = q[1:]` without zeroing `q[0]`, keeping popped pointer targets alive until the whole backing array is replaced (PRF-10).
- Tuning `GOGC=200` or `GOMEMLIMIT` to "fix" an OOM caused by an unbounded map or leaked goroutines, which only delays the crash (PRF-12).
