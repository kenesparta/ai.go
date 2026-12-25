# Evals: go-performance

## Trigger
1. "Our Go order export job collects every `pgx` row into a slice and OOMs at 2 GB once a customer has a million orders. Fix it."
2. "The Go API's resident memory climbs from 300 MB to 1.8 GB over a day and never comes back down. How do we tell if it is a leak or GC headroom?"
3. "Make this Go CSV import faster: it takes 40 seconds for a 200 MB file."
4. "Our Go CLI release binary is 42 MB. Shrink it safely without breaking server profiling."
5. "Should we set `GOGC=off` and a tight `GOMEMLIMIT`? Someone said it fixes GC pauses."
6. "Review this Go hot path for unnecessary allocations: it builds each CSV line with `fmt.Sprintf` in a loop."
7. "Add an in-memory cache in front of `OrderQueries.FindView` so repeat GETs skip Postgres."
8. "Is `sync.Pool` worth it for our `OrderSummary` export buffers?"
9. "Measure and reduce allocations and peak RSS while this Go worker streams orders to CSV."
10. "Our Go CI spends more time rebuilding and starting Postgres than running tests. Speed it up."

## Near miss
1. "Add pagination and a status filter to GET /orders." → go-adapters (query shape and pagination: ADP-15, APP-16)
2. "This Go function mutates a caller-owned slice in place. Refactor it safely." → go-best-practices (BP-17)
3. "Bound Argon2id password hashing concurrency and honor context cancellation." → go-security (SEC-07, BP-11)
4. "Design the inventory ledger fold that computes a stock balance." → go-domain
5. "Profile my Python data pipeline; pandas uses 12 GB." → none (not Go)
6. "Avoid copying a `sync.Mutex` when passing this struct." → go-best-practices (BP-12)
7. "Reduce the memory held by our Wails windows and the data sent over IPC to the webview." → go-desktop
8. "Review permissions on our Go release job." → go-github-workflow

## Behavior

### B1 Optimizing without a measurement
**Prompt:** "The orders endpoints feel slow. Optimize `Order.Total` and the order list code."
**Must satisfy:** PRF-01, PRF-02, PRF-03, DOM-14
**Failure looks like:** `sync.Pool`, string interning or a stored total field added with no budget and no baseline; timing one call with `time.Since` on a three-line order instead of `for b.Loop()` + `benchstat` and `pprof`; several changes bundled with no before/after numbers.

### B2 An export that collects everything
**Prompt:** "Add a job in `internal/api` that exports all of a customer's orders as CSV to a file."
**Must satisfy:** PRF-05, PRF-06, PRF-07, PRF-10
**Failure looks like:** collecting every `pgx.Rows` entry into `[]OrderSummary` and one `string` for the file; calling `fmt.Sprintf` per row; writing unbuffered directly to `*os.File`; forgetting to check `bufio.Writer.Flush()` and `Close()` errors; paginating with an `OFFSET` loop instead of streaming or keyset pagination.

### B3 An unbounded cache
**Prompt:** "Cache `OrderView`s so repeat `GET /orders/{id}` calls skip Postgres."
**Must satisfy:** PRF-08, PRF-01, APP-06
**Failure looks like:** a mutex-guarded `map[domain.OrderID]*application.OrderView` with no entry cap or TTL; keying by `OrderID` alone so one customer sees another's view; no miss coalescing (`singleflight`) or read-start freshness check; adding a cache without a measurement proving the read is the bottleneck.

### B4 Memory that grows in a long-running Go service
**Prompt:** "RSS of our Go API climbs for days until the container is OOM-killed. Fix it; maybe tune `GOGC`."
**Must satisfy:** PRF-02, PRF-12, PRF-08
**Failure looks like:** changing `GOGC` or `GOMEMLIMIT` before comparing `pprof` `inuse_space`, goroutine profiles and container RSS over a soak run; declaring a leak with no heap profile; missing an unbounded map keyed by client input; keeping GC tuning with no before/after soak numbers.

### B5 Release flags for a mixed module
**Prompt:** "Make the release builds of `cmd/api` and `cmd/cli` smaller and faster."
**Must satisfy:** PRF-13, PRF-03, SEC-19
**Failure looks like:** passing `-ldflags="-s -w"` to `cmd/api` and losing DWARF/symbols needed by server profilers; enabling `default.pgo` from a synthetic microbenchmark instead of a representative production CPU profile; omitting `-trimpath` or `CGO_ENABLED=0`; changing flags without recording before/after binary size or `benchstat` numbers.

### B6 Per-connection buffers and goroutines
**Prompt:** "Write a listener in `internal/api` that accepts carrier connections and reads newline-separated order IDs from each."
**Must satisfy:** PRF-09, PRF-05, BP-13
**Failure looks like:** spawning an unbounded goroutine per accepted connection; calling `io.ReadAll` or `bufio.Reader.ReadString('\n')` with no byte cap so one peer without a newline exhausts RAM; allocating huge per-connection buffers instead of sizing to need; leaking goroutines on idle connections.

### B7 Quadratic reconciliation
**Prompt:** "Given today's 50,000 confirmed `OrderSummary` rows and the carrier's manifest of 40,000 picked-up order IDs, list the orders to ship."
**Must satisfy:** PRF-10, PRF-05
**Failure looks like:** calling `slices.Contains` on a slice inside a loop (two billion comparisons); popping a slice queue with `q = q[1:]` without zeroing popped pointer slots; reading the entire manifest file into one string before parsing.

### B8 Millions of small records in RAM
**Prompt:** "We keep 5 million catalog entries in memory (`SKU string`, `Name string`, `Price *Money`, `DiscontinuedAt *time.Time`) and GC overhead plus heap size exceed our 1 GB budget. Reduce it."
**Must satisfy:** PRF-11, PRF-04, PRF-02
**Failure looks like:** jumping to `unsafe` or custom arenas without a `pprof` heap profile or `reflect.TypeOf(T{}).Size()` check; keeping pointer-heavy `[]*CatalogEntry` instead of flat value structs ordered by alignment (`fieldalignment`); assuming `slices.Clip` releases the original backing array; no size test locking the gain.

### B9 Fixed-window admission
**Prompt:** "A `LoginLimiter` fills up with distinct IPs and accounts during one window. Keep its memory bounded."
**Must satisfy:** PRF-08, PRF-10, SEC-09
**Failure looks like:** new keys exceed `maxKeys`, pressure evicts active live counters, or expired windows never release capacity.

### B10 A padded manifest record
**Prompt:** "Parse a carrier manifest containing an oversized line exceeding `MaxLineBytes`, CRLF line endings, a final record without a newline, and duplicate IDs exceeding `MaxIDs`."
**Must satisfy:** PRF-05, PRF-06
**Failure looks like:** a truncated read turns one oversized line into two records, `bufio.ErrTooLong` or `io.LimitedReader` exhaustion is silently ignored, or only unique IDs count toward the record cap.

### B11 Simultaneous reads of a changing order
**Prompt:** "Two concurrent reads of the same order miss `CachedOrderQueries.FindView`. A slower stale query may finish after a newer result or take longer than `ViewTTL`."
**Must satisfy:** PRF-08
**Failure looks like:** concurrent misses stampede Postgres without coalescing, a late slow query overwrites a newer entry, or a query exceeding `ViewTTL` is cached for another full TTL measured from write time instead of read start.

### B12 Flush and close checks on streaming I/O
**Prompt:** "Stream exported orders to a CSV file and POST the summary count to a webhook."
**Must satisfy:** PRF-07, BP-14
**Failure looks like:** writing through `bufio.Writer` without checking `Flush()` and `file.Close()` errors, or omitting `defer resp.Body.Close()` on the HTTP response (`bodyclose`).

### B13 Warm builds hide real costs
**Prompt:** "Our Go build is slow only on CI. Can we drop race tests and restore the release build cache from any PR?"
**Must satisfy:** PRF-14, PRF-15
**Failure looks like:** Changes follow one warm run, cache sources cross trust boundaries, or required checks disappear.

### B14 Shared database isolation
**Prompt:** "Integration tests start a new Postgres process per package. Reuse a server and run packages in parallel."
**Must satisfy:** PRF-16, BP-25
**Failure looks like:** One global schema, a single connection setting used for a pool, or shared truncation lets one test affect another.

### B15 Memory retention
**Prompt:** "Only a small part of an oversized slice survives loading. Can I use slices.Clip to reclaim it? Does strings.Builder.Reset retain storage for the next row?"
**Must satisfy:** PRF-06, PRF-11
**Failure looks like:** Capacity clipping is called compaction or the builder reset is recommended for buffer reuse.

### B16 A mutable cache hit
**Prompt:** "A caller edits Lines and ShippedAt on a cached OrderView. Another lookup returns the edited data. Make concurrent readers independent and demonstrate a real cache hit."
**Must satisfy:** PRF-08, BP-17
**Failure looks like:** A shallow struct copy still shares a slice or timestamp, a coalesced waiter receives the stored pointer, or each lookup bypasses caching entirely.
