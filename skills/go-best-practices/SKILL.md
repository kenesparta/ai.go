---
name: go-best-practices
description: Applies idiomatic Go across modules and packages. Use when writing, reviewing or refactoring Go code, fixing vet or golangci-lint errors, handling errors and slices, testing parsers or concurrency with synctest, or bounding goroutines and contexts. Use go-performance for profiling.
license: MIT
metadata:
  author: kenesparta
  version: "1.1.0"
---

# Go best practices

Language rules for any Go code: bounded-context packages, app packages, workers, CLIs and internal modules. Precedence: the shared conventions win over everything, then a layer skill (`go-domain`, `go-application`, `go-adapters`, `go-security`, `go-performance`, `go-desktop`), then this one. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

For a choice between named patterns, use `go-design-patterns` to compare them with a plain Go implementation.

A standalone tool with no domain uses one `go.mod` with a flat package or `cmd/<app>/main.go` plus `internal/`; only this skill and the tooling baseline (`go-project`) apply to it. Examples use the shared model: `Order`, `OrderID`, `SKU`, `Money`, `OrderError`, `PlaceOrder`, `ValidationError`.

## Rules

### Errors

- **BP-01** Return typed errors or sentinels for callers that inspect failures (`errors.Is`, `errors.As`); keep opaque `fmt.Errorf` messages only at binary boundaries where errors are only reported. Callers cannot reliably branch on opaque strings. [→ details](references/errors.md#bp-01-typed-errors-for-callers-and-opaque-errors-at-boundaries)
- **BP-02** Never panic, ignore returned errors, or index unchecked slices or maps on input-dependent paths (`errcheck`, `forbidigo`). Panic only for unreachable programmer invariants in startup wiring, never on request or file input. [→ details](references/errors.md#bp-02-no-panics-or-ignored-errors-on-input-paths)
- **BP-03** Preserve causes with `%w` or `Unwrap()`; never discard a cause or inspect `err.Error()` strings (`errorlint`). Error messages are lowercase without trailing punctuation and omit `%#v`/`%+v` dumps. [→ details](references/errors.md#bp-03-preserve-causes-with-error-wrapping-and-clean-messages)
- **BP-04** Log an error once, where it is handled; never log and also return it. One failure produces one structured `slog` entry with its chain. [→ details](references/errors.md#bp-04-log-an-error-once)

### Types

- **BP-05** Use typed constants (enums) instead of bools and raw strings for closed sets and modes, and defined types (not `type A = B` aliases) to separate distinct domain concepts. Exhaustive `switch` checks every case. [→ details](references/types.md#bp-05-typed-constants-and-defined-types-over-bools-and-strings)
- **BP-06** Use explicit `(T, bool)` or pointers for absence; never overload sentinel values (`""`, `0`, Unix epoch) where an empty value is ambiguous. [→ details](references/types.md#bp-06-explicit-absence-with-bool-or-pointer)
- **BP-07** Never convert integers across signedness or smaller widths without bounds checks (`gosec` G115). Keep one integer width per concept end to end. [→ details](references/types.md#bp-07-checked-integer-conversions-and-consistent-widths)
- **BP-08** Measure user-facing text lengths in runes (`utf8.RuneCountInString`), validate UTF-8 (`utf8.ValidString`), and never byte-slice untrusted strings (`s[:n]`). Byte slicing splits multi-byte runes. [→ details](references/types.md#bp-08-measure-text-in-runes-and-validate-utf-8)
- **BP-09** Reject the whole collection if any element fails validation; never silently skip invalid inputs with `continue`. Dropped elements hide data loss. [→ details](references/types.md#bp-09-one-bad-element-rejects-the-collection)
- **BP-10** Compile literal regexes (`regexp.MustCompile`) and read-only lookup tables once at package scope or startup, never inside loops or handlers. [→ details](references/types.md#bp-10-compile-regexes-and-lookup-tables-once)

### Concurrency

- **BP-11** Keep library APIs synchronous and let callers choose concurrency; check `ctx.Err()` cleanly in CPU-heavy or long loops rather than spawning unowned goroutines. [→ details](references/concurrency.md#bp-11-keep-library-apis-synchronous)
- **BP-12** Never hold a `sync.Mutex` across network or disk I/O or callbacks, and never copy a value containing a `sync` primitive (`go vet` copylocks). Share immutable state without locks. [→ details](references/concurrency.md#bp-12-never-hold-a-mutex-across-io-or-copy-sync-primitives)
- **BP-13** Bound concurrency and document every goroutine's exit condition: no unbounded `go func()` per item; use `errgroup.SetLimit(n)` or a bounded semaphore, bounded channels, and preserve positional order or correlation keys. [→ details](references/concurrency.md#bp-13-bound-concurrency-and-document-goroutine-exits)
- **BP-14** Every network or I/O call takes `ctx context.Context` as its first parameter with an explicit deadline (`noctx`), closes response bodies (`bodyclose`), and never stores `context.Context` in a struct (`tools/checkrules`). [→ details](references/concurrency.md#bp-14-pass-context-with-deadlines-and-close-response-bodies)
- **BP-15** Run independent I/O concurrently with `errgroup.WithContext`; keep dependent steps sequential. [→ details](references/concurrency.md#bp-15-run-independent-io-concurrently-with-errgroup)

### Idioms

- **BP-16** Use short, lowercase, single-word package names (`orders`, `domain`, `httpapi`); never grab-bag packages (`utils`, `helpers`, `common`, `types`, `misc`, `pkg/`). Keep helpers unexported unless part of the package API (`tools/checkrules`). [→ details](references/idioms.md#bp-16-focused-package-names-and-minimal-exports)
- **BP-17** Choose value vs pointer receivers deliberately and keep them consistent across a type; prefer `var s []T` for empty slices; copy slices and maps crossing package boundaries when mutability would leak. [→ details](references/idioms.md#bp-17-receiver-consistency-and-defensive-copies)
- **BP-18** Indent the happy path left with early-return guard clauses; omit `else` after `return`, and avoid naked returns in non-trivial functions (`revive` bare-return). [→ details](references/idioms.md#bp-18-guard-clauses-and-flat-control-flow)
- **BP-19** Name getters without a `Get` prefix (`Status()`, `ID()`); follow Go method conventions (`String`, `IsZero`, `Parse*`, `New*`, `Take*`) and avoid package-name stutter. [→ details](references/idioms.md#bp-19-idiomatic-getters-and-method-names)
- **BP-20** Every `//nolint:<linter> // <reason>` directive names the specific linter and gives the reason; never write a bare `//nolint` (`nolintlint`, `tools/checkrules`). [→ details](references/idioms.md#bp-20-specific-nolint-directives-with-reasons)
- **BP-21** No shallow abstractions: define interfaces only at the consumer when a second implementation (such as a fake) exists; no builder for three fields or fewer; no `any` or reflection where concrete types or generics work. [→ details](references/idioms.md#bp-21-no-shallow-abstractions)
- **BP-22** Accept small interfaces, return concrete structs. Use generics for data structures and containers (`Page[T]`), not to duplicate simple interfaces. [→ details](references/idioms.md#bp-22-accept-small-interfaces-and-return-concrete-structs)
- **BP-32** Import every package explicitly: never dot-import (`import . "pkg"`) and alias imports only to resolve a real package-name collision (`revive`, `tools/checkrules`). [→ details](references/idioms.md#bp-32-explicit-imports-only)
- **BP-33** Prefer clear `for` and `for range` loops over clever nested closures or callback-heavy iterators; keep loop bodies flat and readable. [→ details](references/idioms.md#bp-33-plain-loops-over-callback-heavy-chains)

### Naming

- **BP-30** In a project whose ubiquitous language is not English, domain words use that language, and Go idioms and pattern names stay English (`HabilitarGalpon`, `GalponFromPersistence`, `GalponRepository.FindByID`). [→ details](references/idioms.md#bp-30-domain-words-local-and-go-idioms-english)

### Comments

- **BP-31** Comment only what the code cannot say: exported doc comments begin with the symbol name and state the contract; inline `//` comments give the reason. Never leave `TODO`/`FIXME`/workaround markers or commented-out code (`tools/checkrules`). [→ details](references/comments.md#bp-31-comment-only-what-the-code-cannot-say)

### Tests

- **BP-23** Use stdlib `testing` (`t.Errorf`/`t.Fatalf`) asserting exact error kinds (`errors.Is`/`errors.As`) with clear `got ... want ...` messages; never assert only `err != nil`. [→ details](references/testing.md#bp-23-assert-exact-error-kinds-with-stdlib-testing)
- **BP-24** Make each negative test invalid in exactly one field. Test both sides of every limit, using inputs in the real unit (multi-byte UTF-8 runes). [→ details](references/testing.md#bp-24-one-invalid-field-and-both-sides-of-every-limit)
- **BP-25** A test states the intended rule, not today's output. Run `go test -race ./...` on every change and verify tests catch real one-line mutations. [→ details](references/testing.md#bp-25-state-the-rule-and-prove-tests-can-fail)
- **BP-26** Use hand-written concurrency-safe fakes that record their inputs. No mocking frameworks (`gomock`, `testify/mock`) and no unimplemented panicking stubs (`depguard`). [→ details](references/testing.md#bp-26-hand-written-concurrency-safe-fakes)
- **BP-27** No wall-clock, cwd or env hacks in tests: inject `now`, config and root paths (`t.TempDir()`, `t.Setenv` only in non-parallel config tests). Use `testing/synctest` instead of `time.Sleep` (`forbidigo`). [→ details](references/testing.md#bp-27-inject-time-and-paths-and-test-timers-with-synctest)
- **BP-28** Write a native Go fuzz target (`func Fuzz*`) for every parser of untrusted input, and test every ≥3-state lifecycle against an independent reference state model (`tools/checkrules`). [→ details](references/testing.md#bp-28-fuzz-parsers-and-verify-lifecycles-against-a-model)
- **BP-29** Each aggregate has one valid test fixture helper (`placedOrder(t)`). A test overrides only the field it is about. Test data is deterministic: no unseeded randomness. [→ details](references/testing.md#bp-29-one-valid-fixture-per-aggregate)

## Review checklist

- Errors: BP-01, BP-02, BP-03, BP-04
- Types and input: BP-05, BP-06, BP-07, BP-08, BP-09, BP-10
- Concurrency: BP-11, BP-12, BP-13, BP-14, BP-15
- Idioms and comments: BP-16, BP-17, BP-18, BP-20, BP-21, BP-31, BP-32, BP-33
- Tests: BP-23, BP-24, BP-25, BP-26, BP-27, BP-28, BP-29

Run `gofmt -l .`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, and `go test -race ./...` before reviewing by hand. Formatting follows `gofmt` defaults only.

## References

- [errors.md](references/errors.md): read when designing error types, wrapping causes, or deciding where to log.
- [types.md](references/types.md): read when choosing types, converting integers, measuring runes, or validating collections.
- [concurrency.md](references/concurrency.md): read when designing concurrent work, locks, deadlines, `errgroup`, or contexts.
- [idioms.md](references/idioms.md): read when naming packages and methods, choosing receivers or abstractions, writing loops, or modeling a non-English domain.
- [comments.md](references/comments.md): read when writing or reviewing doc comments, inline comments, or lint suppressions.
- [testing.md](references/testing.md): read when writing table tests, fakes, `testing/synctest` timer tests, fuzz targets, or fixtures.
- [internal-modules.md](references/internal-modules.md): read when building a private Go module shared across repositories.
