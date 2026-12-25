---
name: go-performance
description: Profiles Go runtime and build performance. Use when diagnosing slow builds, CI, growing RSS, GC overhead, excess allocations or large binaries, benchmarking with benchstat or pprof, streaming data or sizing caches. Use go-desktop for Wails window memory, go-best-practices for ordinary idioms.
license: MIT
metadata:
  author: kenesparta
  version: "1.1.0"
---

# Go performance and memory

Rules for making Go code cheaper to run: lower latency on hot paths, fewer allocations, lower GC overhead, flat resident memory in long-running services, and appropriately sized release binaries. Conventions §0 concedes to performance only with a measurement, so this skill splits into defaults (PRF-04 to PRF-07, PRF-10) that cost no readability and apply while writing, and non-default optimizations that always begin from a budget and a measurement (PRF-01 to PRF-03). Precedence: shared conventions, then this skill, then `go-best-practices`; in an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

Efficiency rules owned by other skills and cited here:
- BP-10: compile regexes and lookup tables once
- BP-11: keep library APIs synchronous and honor context cancellation
- BP-13: bound concurrency and goroutine lifetimes
- BP-14: pass `ctx` with deadlines and close HTTP bodies (`bodyclose`)
- BP-15: run independent I/O concurrently with `errgroup.WithContext`
- DOM-14: compute derived values on read unless a measurement justifies storing them
- ADP-03: cap request DTOs and body bytes (`http.MaxBytesReader`)
- ADP-15: select only needed columns, avoid N+1 queries, close `pgx.Rows`
- APP-16: cap pagination (`PageRequest`)
- SEC-19: keep dependencies lean and verified with `govulncheck` and `GOSUMDB`

Examples come from the shared model (`internal/api/export`, `internal/api/manifest`, `internal/api/cache`, `OrderSummary`, `Money`).

## Rules

### Measure first

- **PRF-01** Start from a budget: a number per app with its condition (p99 latency, allocs/op, peak RSS, GC CPU %, binary size) from `docs/architecture.md` (the `go-architecture` skill) or the user. Without one, apply only the defaults below. [→ details](references/measuring.md#prf-01-start-from-a-budget)
- **PRF-02** Measure with the right Go tool on realistic inputs: `go test -bench -benchmem -count=10` using `for b.Loop()` plus `benchstat`, `pprof` (CPU, allocs, heap, goroutine, mutex, block), `go tool trace` and `FlightRecorder`, `go build -gcflags=-m` escape analysis, and `testing.AllocsPerRun`. Never judge from `time.Since` around one tiny call. [→ details](references/measuring.md#prf-02-measure-with-the-right-go-tool)
- **PRF-03** Change one thing at a time, keep before/after `benchstat` or profile numbers with the change, and lock a kept gain in with a test (`reflect.TypeOf(T{}).Size()`, `testing.AllocsPerRun`, benchmark). [→ details](references/measuring.md#prf-03-one-change-numbers-kept)

### Defaults while writing

- **PRF-04** Lock the size of every type held in bulk with a `reflect.TypeOf(T{}).Size()` test and order struct fields from largest alignment to smallest to eliminate wasted padding (`govet` `fieldalignment`). [→ details](references/layout-and-growth.md#prf-04-lock-bulk-struct-sizes-and-field-alignment)
- **PRF-05** Stream instead of collecting (`iter.Seq2`, `pgx.Rows`, `bufio.Scanner`, `csv.Writer`), and bound physical records and bytes per record independently of distinct keys. Reject truncated records at the `LimitReader` boundary. [→ details](references/io.md#prf-05-stream-instead-of-collecting)
- **PRF-06** Reuse buffers in loops (`bytes.Buffer.Reset`, `strconv.AppendInt`, `time.Time.AppendFormat`) instead of `fmt.Sprintf` per item; preallocate slices and maps (`make([]T, 0, n)`) when size is known. [→ details](references/io.md#prf-06-reuse-buffers-in-loops-and-preallocate)
- **PRF-07** Buffer file and socket I/O (`bufio.Reader`, `bufio.Writer`), flush explicitly and check `Flush()` and `Close()` errors before returning, and always close HTTP response bodies (`bodyclose`). [→ details](references/io.md#prf-07-buffer-io-check-flush-and-close-and-close-http-bodies)
- **PRF-10** Pick the data structure for the access pattern: `map[K]struct{}` for repeated membership, ring buffer or slice queue (zeroing popped pointer slots so GC can collect them), and streamed queries or keyset pagination instead of `OFFSET` loops. [→ details](references/layout-and-growth.md#prf-10-pick-the-data-structure-for-the-access-pattern)

### Growth in long-running processes

- **PRF-08** Give every cache and every map keyed by external input a hard entry cap, TTL/eviction policy (preserving live rate limits), a key carrying every scope (owner and ID, APP-06), miss coalescing (`singleflight.Group` or per-key waiter), read-start freshness, and a measurement justifying it. [→ details](references/layout-and-growth.md#prf-08-bounded-caches-scoped-keys-and-miss-coalescing)
- **PRF-09** Bound memory and goroutines per connection: cap concurrent handlers/workers (BP-13), bound request and frame buffers (`http.MaxBytesReader`, buffers sized to need), and verify goroutine profiles so idle connections never leak goroutines. [→ details](references/layout-and-growth.md#prf-09-bound-memory-and-goroutines-per-connection)
- **PRF-11** Reduce GC scan and heap overhead cheapest step first: prefer flat value structs over pointer-heavy slices, copy a measured oversized slice into right-sized storage and drop old aliases, and adopt `sync.Pool` (resetting and capping returned buffers) or interning (`unique.Make`) only after a heap profile. [→ details](references/layout-and-growth.md#prf-11-reduce-gc-scan-and-heap-overhead-cheapest-step-first)
- **PRF-12** Compare live heap (`pprof` `inuse_space`), goroutine profiles and container RSS over a soak before tuning GC: growing `inuse_space` or goroutines is a leak; flat heap with high GC CPU or OOM spikes is tuned with `GOMEMLIMIT` (~80–90% of container memory limit) and `GOGC` (`go.dev/doc/gc-guide`). Keep changes only with numbers. [→ details](references/layout-and-growth.md#prf-12-diagnose-heap-and-goroutines-before-tuning-gc)

### Build

- **PRF-13** Release builds use `-trimpath` and `CGO_ENABLED=0` where possible; servers keep symbols/DWARF (or store debug symbols separately) for `pprof` and adopt PGO (`default.pgo`) only from representative production CPU profiles; CLIs and desktop builds may strip with `-ldflags="-s -w"` after measuring binary size. [→ details](references/build.md#prf-13-release-flags-symbols-and-pgo)

- **PRF-14** Measure cold and warm build costs separately. Attribute time to downloads, compile, link, tests and service startup before changing the graph. [Timing](references/build.md#prf-14-isolate-build-costs)
- **PRF-15** Reuse trusted module and build caches across compatible Go jobs. Keep every required gate and distinguish cached test success from a fresh execution. [CI](references/build.md#prf-15-reuse-compatible-work)
- **PRF-16** Share a test database server only when startup is costly. Isolate each test's data and connection scope, bound parallel pools and verify cleanup. [Isolation](references/build.md#prf-16-isolate-integration-data)

## Review checklist

- Budget, realistic baseline and before/after `benchstat` or profile numbers exist for every non-default change: PRF-01, PRF-02, PRF-03
- Bulk types have `reflect.TypeOf(T{}).Size()` tests and clean field alignment: PRF-04
- Exports, imports and connections stream with bounded records and bytes: PRF-05, PRF-09
- No per-row `fmt.Sprintf`; writers are buffered with checked `Flush()`/`Close()`, and HTTP bodies close (`bodyclose`): PRF-06, PRF-07
- No `slices.Contains` in loops, no unzeroed popped pointers in slice queues, no `OFFSET` export loops: PRF-10
- Caches and external-input maps are bounded, owner-scoped, coalesced and read-start fresh: PRF-08
- `sync.Pool`, GC tuning (`GOMEMLIMIT`, `GOGC`) and build flag/PGO changes carry measured soak or `benchstat` numbers: PRF-11, PRF-12, PRF-13

## References

- [measuring.md](references/measuring.md): read when setting a budget, writing `for b.Loop()` benchmarks, running `benchstat`/`pprof`/`trace`/`-gcflags=-m`, or locking allocation counts.
- [io.md](references/io.md): read when writing streaming exports (`iter.Seq2`, `pgx.Rows`), bounded parsers (`bufio.Scanner`), reused loop buffers or buffered I/O.
- [layout-and-growth.md](references/layout-and-growth.md): read when locking struct sizes, choosing data structures, adding bounded caches, bounding connection memory, shrinking heap/GC scan work or diagnosing growing RSS.
- [build.md](references/build.md): read when diagnosing CI, sharing test services, choosing release build flags, symbol retention, PGO (`default.pgo`) or shrinking CLI/desktop binaries.
