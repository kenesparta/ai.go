# Measuring

Budgets, selecting the right Go diagnostic tool (`benchstat`, `pprof`, `go tool trace`, `FlightRecorder`, `-gcflags=-m`, `testing.AllocsPerRun`), and locking kept gains. Good examples come from `internal/api/export/export_test.go`.

Contents:

- [PRF-01 Start from a budget](#prf-01-start-from-a-budget)
- [PRF-02 Measure with the right Go tool](#prf-02-measure-with-the-right-go-tool)
- [PRF-03 One change, numbers kept](#prf-03-one-change-numbers-kept)
- [Pitfalls](#pitfalls)

## PRF-01 Start from a budget

A budget is a number, the condition it holds under, and how it is measured. Without a budget, "faster" and "smaller" have no stopping point and trade readability for gains nobody needs. Read budgets from `docs/architecture.md` (written by the `go-architecture` skill) when it exists; otherwise propose concrete targets to the user before doing non-default optimization work:

| App kind | Budgets worth writing down |
|---|---|
| HTTP service (`cmd/api`) | p99 latency per route class at stated RPS; steady/peak RSS; GC CPU %; allocs/op on hottest routes |
| Worker or batch job (`cmd/worker`) | peak RSS for largest realistic job (for example, 1,000,000-order CSV export); rows/sec throughput |
| CLI (`cmd/cli`) | wall time on typical input; stripped binary size |
| Wails desktop (`cmd/desktop`) | Go process + webview idle RSS (see `go-desktop`); time to first window; binary size |

**Bad**: no number, no condition, no measurement method.

```text
Make the order export faster and use less memory.
```

**Good**: number, workload condition and measurement tool.

```text
Order export: peak RSS under 64 MB for 1,000,000 orders measured with /usr/bin/time -l
against seeded Postgres. WriteCSVRow: <= 1 alloc/op (TestWriteCSVRowBoundedAllocs).
```

Without a budget, apply only the defaults (PRF-04 to PRF-07, PRF-10).

## PRF-02 Measure with the right Go tool

Match the diagnostic tool to the question on realistic input sizes (see `go.dev/doc/diagnostics`):

| Question | Go tool | How to run |
|---|---|---|
| Time and allocations per operation? | `for b.Loop()` + `benchstat` | `go test -bench=BenchmarkExportCSV -benchmem -count=10 ./... > old.txt` then `benchstat old.txt new.txt` |
| Does a hot helper stay within its alloc budget in CI? | `testing.AllocsPerRun` | Unit test (non-parallel) asserting `allocs <= N` |
| Where are CPU cycles or allocations going? | `go tool pprof` | `go test -cpuprofile=cpu.out -memprofile=mem.out -bench=.` or `net/http/pprof` on a private loopback admin listener |
| Why did tail latency spike (GC, scheduler, lock, netpoller)? | `go tool trace` and `runtime/trace.FlightRecorder` | `go test -trace=trace.out` locally; `FlightRecorder` ring buffer in production triggered on slow requests |
| Why did a local value escape to the heap? | compiler escape analysis | `go build -gcflags=-m ./internal/api/export` |
| What is peak RSS or soak RSS? | `/usr/bin/time -v` (Linux) / `-l` (macOS), container metrics, `runtime/metrics` | Run the release binary against production-scale data or a multi-hour soak |
| What makes the binary large? | `go tool nm -size` and `go version -m` | Inspect largest symbols and compiled modules |

**Bad**: timing a single tiny call with `time.Since`.

```go
start := time.Now()
_, _ = order.Total()
fmt.Println(time.Since(start)) // measures timer overhead and cold cache, not throughput
```

**Good**: repeatable `for b.Loop()` benchmark with `b.ReportAllocs()` and a `testing.AllocsPerRun` regression test (`internal/api/export/export_test.go`).

```go
func BenchmarkExportCSV(b *testing.B) {
	rows := make([]application.OrderSummary, 100)
	for i := range rows {
		rows[i] = sampleSummary()
	}
	seq := func(yield func(application.OrderSummary, error) bool) {
		for _, r := range rows {
			if !yield(r, nil) {
				return
			}
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := export.ExportCSV(seq, io.Discard); err != nil {
			b.Fatalf("ExportCSV() err = %v", err)
		}
	}
}
```

```go
func TestWriteCSVRowBoundedAllocs(t *testing.T) {
	row := sampleSummary()
	var buf bytes.Buffer
	buf.Grow(128)
	allocs := testing.AllocsPerRun(100, func() {
		export.WriteCSVRow(&buf, row)
	})
	if allocs > 1 {
		t.Errorf("WriteCSVRow allocs/op = %.1f, want <= 1 (PRF-03, PRF-06)", allocs)
	}
}
```

`for b.Loop()` keeps benchmark setup outside timing automatically, prevents dead-code elimination of loop bodies, and scales iterations accurately without `b.ResetTimer()` mistakes. Compare at least 10 samples with `benchstat`:

```sh
go test -bench=BenchmarkExportCSV -benchmem -count=10 ./internal/api/export > before.txt
# make one change
go test -bench=BenchmarkExportCSV -benchmem -count=10 ./internal/api/export > after.txt
benchstat before.txt after.txt
```

Use `runtime/trace.FlightRecorder` in services to keep a small rolling in-memory execution trace and snapshot it to disk only when a request exceeds its latency budget—capturing exact GC, mutex and scheduler stalls without continuous trace overhead.

## PRF-03 One change, numbers kept

Apply one optimization at a time against the same input, machine and build flags as the baseline. Record the `benchstat` or profile output in the commit message or PR description:

```text
Stream order CSV export with reused row buffer

benchstat before.txt after.txt (100 rows, -count=10):
ExportCSV-8  48.2µs ± 2%   14.9µs ± 1%  -69.09% (p=0.000 n=10)
ExportCSV-8  31.4kB ± 0%    3.8kB ± 0%  -87.90% (p=0.000 n=10)
ExportCSV-8     412 ± 0%       12 ± 0%  -97.09% (p=0.000 n=10)
```

Lock every kept gain with the cheapest deterministic check:

| Gain | Lock |
|---|---|
| Struct shrunk or alignment fixed | `reflect.TypeOf(T{}).Size() <= N` test (PRF-04) |
| Hot helper stopped allocating per item | `testing.AllocsPerRun` unit test |
| Hot loop sped up | `for b.Loop()` benchmark compared with `benchstat` |
| Binary shrunk | Recorded `ls -lh` + `go tool nm -size` before/after |

Revert any change that fails to move the number meaningfully.

## Pitfalls

- Running `benchstat` with `-count=1`: one sample cannot compute statistical significance (`p`-value); use `-count=10` (PRF-02).
- Calling `t.Parallel()` in a test that calls `testing.AllocsPerRun`: allocations from concurrent tests pollute the global malloc counter and cause flakes (PRF-02).
- Exposing `net/http/pprof` on the public API mux instead of a loopback-only admin listener (PRF-02, SEC-01).
- Bundling three optimizations into one commit so a readability-hurting change rides along with the one real win (PRF-03).
- Checking `-gcflags=-m` on a toy function that gets inlined differently from the real call site (PRF-02).
