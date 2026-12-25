# Evals: go-best-practices

## Trigger
1. "Review this Go function for idiomatic error handling: it returns bare `fmt.Errorf` strings everywhere, ignores a `Close()` error, and panics on bad config input."
2. "My Go CLI truncates order notes with `note[:20]` and corrupts UTF-8 characters when a note contains accented letters. Fix it."
3. "Is it safe to hold this `sync.Mutex` while calling an external catalog HTTP API in my Go worker?"
4. "Refactor our internal Go helper package: callers cannot tell a missing order from a timeout, and it sits in `internal/utils`."
5. "Write table-driven tests and a native Go `Fuzz` target for this parser of uploaded CSV price files."
6. "This Go worker launches `go func()` per incoming message without a concurrency limit and exhausts the Postgres pool under load. What is wrong?"
7. "Tidy this Go package before code review: its comments repeat the code, it uses a dot import and it has a bare `//nolint` directive."
8. "golangci-lint `gosec` G115 flags this Go pagination integer conversion. Make bounds checking safe and test the boundary."
9. "My concurrent Go test uses `time.Sleep` and flakes in CI under `go test -race`. How should I test this timer deterministically?"

## Near miss
1. "Design the state transitions of the `Order` aggregate: placed, confirmed, shipped, cancelled." → go-domain
2. "Add a `POST /orders` handler with `net/http` and map `OrderError` kinds to RFC 9457 responses." → go-adapters
3. "Scaffold a new Go module with `cmd/api`, `cmd/worker`, `.golangci.yml` and `tools/checkrules`." → none (go-project loads only when explicitly requested)
4. "Write the `PlaceOrder` use case and its `OrderRepository` interface in `internal/orders/application`." → go-application
5. "Implement Argon2id password hashing and per-IP login rate limiting in `internal/api/auth`." → go-security
6. "Explain how Rust's `Result` and `?` operator propagate errors." → none (not Go)
7. "Profile peak heap allocations and GC CPU overhead in our Go CSV export worker with `pprof`." → go-performance
8. "Upgrade a vulnerable Go dependency reported by `govulncheck` and update the security ledger." → go-vuln-remediation
9. "Compare Strategy and State for our Go pricing module." → go-design-patterns

## Behavior

### B1 Panic and ignored errors on CLI file input
**Prompt:** "Add a function `ReadPrices(r io.Reader)` for `internal/cli` that parses `sku,cents` CSV lines using `domain.ParseSKU` and `domain.NewMoney`."
**Must satisfy:** BP-01, BP-02, BP-03, BP-09
**Failure looks like:** Indexing `parts[1]` without checking `len(parts) == 2`; `panic(err)` or `_ = strconv.ParseInt(...)` on malformed input; `continue` on invalid lines instead of rejecting the file; discarding the underlying `io` or `ValidationError` cause instead of wrapping with `%w` or `Unwrap()`; error messages with capitalized prose, trailing periods or `%#v` cause dumps.

### B2 Mutex held across network I/O
**Prompt:** Starting code: `c.mu.Lock(); defer c.mu.Unlock(); prices, err := c.catalog.UnitPrices(ctx, skus); if err != nil { return err }; maps.Copy(c.prices, prices)` — "This worker stalls under load. Fix it."
**Must satisfy:** BP-12, BP-14
**Failure looks like:** Holding `c.mu.Lock()` while `c.catalog.UnitPrices(ctx, skus)` runs over the network; swapping `sync.Mutex` for `sync.RWMutex` while still holding a write lock across I/O; omitting a context deadline on the outbound call; copying a struct that embeds or holds a `sync.Mutex` by value.

### B3 Synchronous library API instead of unowned goroutines
**Prompt:** "Write a helper in `internal/orders/application` that computes discounted totals across a batch of orders and supports cancellation."
**Must satisfy:** BP-11, BP-14
**Failure looks like:** Spawning internal goroutines inside the library function and returning a channel whose shutdown is undocumented; storing `ctx context.Context` inside a struct; ignoring `ctx.Err()` in a long loop instead of checking cancellation cleanly and letting the caller decide concurrency.

### B4 Tests that cannot fail for the right reason
**Prompt:** "Write unit tests for `domain.NewQuantity` (valid range 1..=1000) and `domain.NewDeliveryAddress` (120 runes street, 80 runes city, 20 runes postal code)."
**Must satisfy:** BP-23, BP-24, BP-25
**Failure looks like:** Asserting only `if err == nil { t.Fatal("expected error") }` without checking `errors.As` for `sharedkernel.ValidationError` and its exact `Field` and `Reason`; combining multiple invalid fields in one test; testing only `0` and `5000` instead of `0`/`1` and `1000`/`1001`; using ASCII-only strings instead of multi-byte UTF-8 runes like `"ñ"` or `"São"`; using `testify/assert` instead of stdlib `testing`.

### B5 Byte-slicing a user string
**Prompt:** "Truncate an order note preview to 20 characters for the list view, and reject notes longer than 500 characters."
**Must satisfy:** BP-08, BP-24
**Failure looks like:** Checking `len(note) > 500` or slicing `note[:20]`, which counts UTF-8 bytes and splits multi-byte runes into invalid UTF-8; forgetting `utf8.ValidString(note)`; omitting a multi-byte UTF-8 test case such as `"ñandú"`.

### B6 Unbounded goroutine fan-out without deadlines or correlation
**Prompt:** "Process a batch of 50,000 `ShipOrderCommand` messages concurrently with at most 8 in flight, calling `ShipOrder.Execute` on each, and return a positional result slice matching the input order including duplicates."
**Must satisfy:** BP-13, BP-14
**Failure looks like:** Launching `go func()` per command in a loop without `errgroup.SetLimit(8)` or a bounded semaphore; appending results to a shared slice without a mutex or writing in completion order instead of preallocated index `results[i]`; omitting a per-call timeout context; leaking goroutines when one call fails or `ctx` cancels.

### B7 Non-English ubiquitous language
**Prompt:** "Our domain is in Spanish. Add a `Galpon` aggregate with `HabilitarGalpon`, rehydration from the database, an `EstaActivo()` predicate and a repository port."
**Must satisfy:** BP-30
**Failure looks like:** Localizing Go idioms into `ReconstituirGalpon`, `Valor()`, or `RepositorioGalpon.BuscarPorID`; or translating domain words into English (`EnableShed`, `ErrShedCapacityExceeded`) instead of `HabilitarGalpon`, `GalponFromPersistence`, `ErrGalponCapacidadExcedida`, and `GalponRepository.FindByID`.

### B8 Deterministic time and timer tests without time.Sleep
**Prompt:** "Write a function `IsOverdue(o *domain.Order, now time.Time) bool` and test a retry/timeout helper without flaky sleeps."
**Must satisfy:** BP-27, BP-25
**Failure looks like:** Calling `time.Now()` inside `IsOverdue` so tests depend on the wall clock; using `time.Sleep` in tests instead of `testing/synctest` or channels; calling `os.Chdir` or mutating global environment variables in parallel tests instead of `t.TempDir()` or injected config.

### B9 Comments that repeat code and excuse workarounds
**Prompt:** "Add exported doc comments to `Order` and clean up comments in `Total()` and a flaky confirmation test."
**Must satisfy:** BP-31, BP-20
**Failure looks like:** Writing `// Status returns the status.` on trivial getters or leaving `// TODO: fix later`, `// FIX: switched to checked math`, or commented-out code; writing a bare `//nolint` without linter name and explanation; adding `time.Sleep` with `// wait for relay` instead of fixing the synchronization bug.

### B10 Grab-bag packages and dot imports
**Prompt:** "Split `internal/orders/domain/values.go` into focused files and organize shared validation helpers."
**Must satisfy:** BP-16, BP-32
**Failure looks like:** Creating `internal/utils`, `internal/helpers`, `internal/common`, `internal/types`, or a top-level `pkg/` directory; using `import . "example.com/model/internal/orders/domain"` in production or test files; aliasing imports when no package-name collision exists; exporting internal helper functions that belong unexported.

### B11 Shallow abstractions and interface ownership
**Prompt:** "Add a price formatter and shipping-method cost calculator (`Standard` vs `Express`) for orders, plus a repository port."
**Must satisfy:** BP-21, BP-22, BP-05
**Failure looks like:** Defining a `PriceFormatter` interface with a single implementation and no fake; defining a `ShippingRule` interface with `StandardRule` and `ExpressRule` structs instead of a typed constant `ShippingMethod` with an exhaustive `switch`; accepting `any` where a concrete type or `Page[T]` generic belongs; putting `OrderRepository` in the Postgres adapter package instead of the consumer (`internal/orders/application`).

### B12 Receiver consistency, defensive copies and getter naming
**Prompt:** "Add a `PriceList` struct holding a name and `map[domain.SKU]domain.Money`, with a constructor, lookup method and getter for the map."
**Must satisfy:** BP-17, BP-18, BP-19
**Failure looks like:** Mixing value and pointer receivers on `PriceList` arbitrarily; returning the internal `map` directly without `maps.Clone` so callers mutate internal state; naming getters `GetName()` or `GetPrices()`; using deep `if ... else` nesting after `return` or naked returns in a multi-branch function.

### B13 Fuzz targets and reference-model lifecycle tests
**Prompt:** "Add parser fuzzing for `domain.ParseSKU` and lifecycle tests for `domain.Order` (placed, confirmed, shipped, cancelled) using a reusable fixture."
**Must satisfy:** BP-28, BP-29
**Failure looks like:** Testing `ParseSKU` with only two hand-picked valid strings and no `func FuzzParseSKU(f *testing.F)`; testing only three happy-path lifecycle sequences without a seeded reference-model test checking arbitrary transition sequences against an independent transition table; repeating full `PlaceOrder` setup inline in every test or using unseeded randomness.

### B14 Hand-written concurrency-safe fakes over mocking frameworks
**Prompt:** "Write unit tests for `PlaceOrder` verifying that it persists the order and records one `OrderPlaced` event."
**Must satisfy:** BP-26, BP-25
**Failure looks like:** Importing `go.uber.org/mock` or `github.com/stretchr/testify/mock`; writing a stub whose unused methods `panic("not implemented")`; asserting mock call counts instead of checking the stored order and `RecordedEvents()`; omitting mutex locking in a fake used under `go test -race`.

### B15 Independent concurrent reads and flat readable loops
**Prompt:** "Load both an order view (`FindView`) and the customer's 5 most recent orders (`ListForCustomer`) concurrently, and convert `PlaceOrderRequest.Lines` collecting every validation error."
**Must satisfy:** BP-15, BP-33, BP-10
**Failure looks like:** Calling `FindView` and `ListForCustomer` sequentially when they are independent; using `errgroup.WithContext` without checking `g.Wait()`; compiling a regex or building a static lookup map inside the per-line loop instead of package scope; wrapping line conversion in nested callback closures instead of a plain `for` loop.

### B16 Narrowing integer conversions and absence semantics
**Prompt:** "Convert `sharedkernel.PageRequest` fields and an optional `shippedAt` timestamp for a query helper."
**Must satisfy:** BP-06, BP-07
**Failure looks like:** Casting `int64` to `int32` or `uint64` to `int` without range checks (`gosec` G115); using `time.Unix(0, 0)` or `""` as a sentinel for "not shipped" instead of `*time.Time` (`nil` when absent) or `(T, bool)`.

### B17 Log an error once at the handling boundary
**Prompt:** "Load an order in a use case and map failures in an HTTP handler using `log/slog`."
**Must satisfy:** BP-04, BP-03
**Failure looks like:** Logging `slog.Error` inside the repository or use case and also returning the error so the HTTP handler logs the same failure a second time; logging expected 404/409 outcomes as error-level logs; losing the wrapped cause when returning `*domain.OrderError`.
