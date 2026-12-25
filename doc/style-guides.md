# External Style Guides

What the official Go documentation and public style guides say, filtered against [conventions.md](conventions.md) and [rule-map.md](rule-map.md). Each item has one status:

| Status | Meaning |
|---|---|
| **Adopted** | A rule or convention says it as a result of this review |
| **Covered** | An existing rule or convention already said it |
| **Tool** | `gofmt`, the Go compiler, `go vet` or `golangci-lint` (conventions §9) enforces it, so no rule restates it |
| **Differs** | A deliberate difference, with its reason in conventions §11 |
| **Not adopted** | Doesn't pull its weight here (conventions §0); reason given |
| **N/A** | Out of scope (published open-source libraries, C interop internals, google3 build systems) |

Contents:

1. [Sources](#1-sources)
2. [Goals](#2-goals)
3. [Effective Go](#3-effective-go)
4. [Go Code Review Comments & Test Comments](#4-go-code-review-comments--test-comments)
5. [Google's Go Style Guide](#5-googles-go-style-guide)
6. [Go Security & Diagnostics Docs](#6-go-security--diagnostics-docs)

---

## 1. Sources

| Code | Source | Read for |
|---|---|---|
| `EG` | [Effective Go](https://go.dev/doc/effective_go) | Idiomatic Go structure, formatting, names, interfaces, concurrency, errors, allocation |
| `CRC` | [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments) | Concrete review rules: error strings, `context.Context`, receivers, empty slices, `crypto/rand`, doc comments |
| `TC` | [Go Test Comments](https://go.dev/wiki/TestComments) | Table-driven tests, clear failure messages, no assertion libraries, fakes over mocks |
| `GSG` | [Google's Go Style Guide](https://google.github.io/styleguide/go/) (`guide`, `decisions`, `best-practices`) | Core principles, package naming, repetition avoidance, interface ownership, goroutine lifetimes |
| `GSEC` | [Go Security Docs](https://go.dev/security/) (`best-practices`, `vuln`, `policy`, `fuzz`) | `govulncheck`, `vuln.go.dev`, `GOSUMDB`, `os.Root`, `crypto/subtle`, `CrossOriginProtection`, fuzzing |
| `GDIAG` | [Go Diagnostics & GC Guide](https://go.dev/doc/diagnostics), [gc-guide](https://go.dev/doc/gc-guide) | `pprof`, `go tool trace`, `FlightRecorder`, `GOGC`, `GOMEMLIMIT`, PGO, `benchstat` |
| `GLAY` | [Organizing a Go module](https://go.dev/doc/modules/layout) | `internal/`, `cmd/`, avoiding unnecessary `pkg/`, progressive growth |

## 2. Goals

| Goal in the source | conventions §0 |
|---|---|
| Clarity, Simplicity, Concision, Maintainability, Consistency (GSG) | Optimize for the reader; Be consistent with the project, then with the Go ecosystem |
| Rules must earn their keep; `gofmt` eliminates mechanical style debates (EG, GSG) | A rule pulls its weight; Let tools check |
| Avoid surprising constructs and silent failures (CRC, GSEC) | Avoid surprising or dangerous constructs |
| Measure before optimizing (`pprof`, `benchstat`, `gc-guide`) (GDIAG) | Concede to performance only with a measurement |

## 3. Effective Go

| Item | Status | Where |
|---|---|---|
| Formatting (`gofmt`) | Tool | `gofmt -l .` in CI (conventions §9, PRJ-03, PRJ-08) |
| Package names: lowercase single words, no underscores/mixedCaps, no stutter | Adopted | conventions §3, BP-16 |
| Getters without `Get` prefix | Covered | BP-19, conventions §3 |
| Interface naming (`-er` for single-method interfaces) | Covered | conventions §3, BP-22 |
| Make the zero value useful | Differs | conventions §11: domain VOs, IDs and `Staff` reject zero values via `IsZero()` (DOM-02, DOM-07, APP-19) |
| Allocation (`make` with capacity when size is known; `new`) | Covered | PRF-06, BP-17 |
| Share memory by communicating; mutexes for state ownership | Covered | BP-12, BP-13 |
| Don't panic on normal error paths; return `error` | Covered | BP-02, BP-01 |
| `init()` functions | Differs | conventions §11: avoid hidden `init()` side effects; wire explicitly in `startup.Build` (ADP-22) |
| Blank identifier `_` | Tool | `errcheck` bans discarding errors with `_ = fn()` unless justified (BP-02, BP-03) |

## 4. Go Code Review Comments & Test Comments

| Item | Status | Where |
|---|---|---|
| `gofmt` / `goimports` | Tool | conventions §9 |
| Comment sentences: exported doc comments begin with the symbol name | Adopted | BP-31, `revive`/`staticcheck` |
| Contexts: `ctx context.Context` first parameter, never stored in structs | Adopted | BP-14, APP-02, `tools/checkrules` |
| Crypto Rand: use `crypto/rand`, never `math/rand`, for keys and tokens | Adopted | SEC-08, SEC-10, `gosec` G404 |
| Declaring empty slices: prefer `var s []T` over `[]T{}` (except JSON empty array DTOs) | Adopted | BP-17, ADP-02 |
| Don't panic in library/handler code | Covered | BP-02 |
| Error strings: lowercase, no trailing punctuation | Adopted | BP-03, DOM-15 |
| Handle errors: never discard with `_` | Tool | `errcheck`, BP-02 |
| Goroutine lifetimes: document and bound when every goroutine exits | Adopted | BP-13, BP-14, ADP-26 |
| Import blank: only in `main` or tests | Covered | ADP-22, `tools/checkrules` |
| Import dot: never use `.` imports | Adopted | BP-32, `revive` dot-imports |
| In-band errors / sentinels vs explicit `(T, bool)` / `(T, error)` | Covered | BP-06 |
| Indent error flow: guard clauses returning early, no `else` after `return` | Adopted | BP-18 |
| Initialisms: uniform case (`URL`, `ID`, `SKU`, `HTTP`) | Adopted | conventions §3 |
| Interfaces: define at consumer, not implementer | Adopted | APP-02, BP-21, BP-22 |
| Naked returns: avoid in non-trivial functions | Tool | `revive` bare-return, BP-18 |
| Receiver names: 1–2 letters, consistent across methods, no `this`/`self` | Adopted | conventions §3, `revive` receiver-naming |
| Receiver type: pointer when mutating, holding sync primitives, or large struct | Covered | BP-17, DOM-09 |
| Pass values for small structs; avoid copying `sync.Mutex` | Tool | `go vet` copylocks, BP-12 |
| Synchronous functions over goroutine-spawning APIs | Adopted | BP-11 (let the caller control concurrency) |
| Useful test failures (`got ... want ...`), table-driven tests, no assertion libraries | Adopted | conventions §7, BP-23, BP-24, BP-26 |

## 5. Google's Go Style Guide

| Item | Status | Where |
|---|---|---|
| Style principles (Clarity > Simplicity > Concision > Maintainability > Consistency) | Adopted | conventions §0 |
| Package naming and avoiding stutter (`yamlconfig.Parse`, not `ParseYAMLConfig`) | Adopted | conventions §3, BP-16 |
| Avoid grab-bag packages (`util`, `common`, `helpers`, `types`, `models`) | Adopted | BP-16, `tools/checkrules` |
| Error wrapping with `%w`, checking with `errors.Is` / `errors.As` | Adopted | BP-01, BP-03, `errorlint` |
| Avoid `testify/assert` and mocking frameworks; prefer stdlib `testing` + hand-written fakes | Adopted | conventions §7, BP-23, BP-26, `depguard` |
| Option structs / functional options only when a constructor needs many optional knobs | Covered | BP-21 |
| Don't log and return the same error | Adopted | BP-04 |
| Never mutate caller-owned slices/maps or expose internal slices without copying | Adopted | DOM-22, BP-17 |
| Keep `main()` thin; delegate to `run() error` | Adopted | ADP-21, ADP-22 |

## 6. Go Security & Diagnostics Docs

| Item | Status | Where |
|---|---|---|
| `govulncheck` source & binary scanning against `vuln.go.dev` (`GO-YYYY-NNNN`) | Adopted | conventions §12, VUL-05, VUL-13, VUL-30, VUL-50 |
| `go.sum` + `GOSUMDB` checksum verification, committed `go.mod` & `go.sum` | Adopted | SEC-19, PRJ-04 |
| `os.Root` / `os.OpenRoot` (Go 1.24+) for path traversal confinement | Adopted | SEC-23, ADP-17 |
| `net/http.CrossOriginProtection` (Go 1.25+) for CSRF defense | Adopted | SEC-24, SEC-17 |
| `crypto/subtle.ConstantTimeCompare` and `hmac.Equal` for secret comparison | Adopted | VUL-37, SEC-09 |
| `net.Dialer.Control` + `net/netip.Addr` for SSRF defense | Adopted | VUL-36 |
| `http.MaxBytesReader` + `io.LimitReader` for bounded decoding | Adopted | ADP-03, VUL-38 |
| `regexp` (RE2 linear-time) vs backtracking regex engines | Adopted | VUL-39 |
| `exec.CommandContext` without shell + `--` / `--end-of-options` | Adopted | VUL-35 |
| Native fuzzing (`go test -fuzz`) + `-race` + `testing/synctest` | Adopted | BP-28, BP-27, PRJ-08 |
| `pprof`, `go tool trace`, `FlightRecorder`, `benchstat`, `for b.Loop()`, `GOGC`, `GOMEMLIMIT`, PGO | Adopted | PRF-01…13 |
| [Build caching and test execution](https://pkg.go.dev/cmd/go) | Covered | PRF-14…16 |
| Organizing a Go module (`internal/`, `cmd/`, no `pkg/` by default) | Adopted, Differs | conventions §2, §11 |
