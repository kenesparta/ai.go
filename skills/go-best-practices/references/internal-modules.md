# Internal Go modules

Guidance, not rules, for private Go modules shared across multiple repositories (such as an internal `sharedkernel` or service client). Application packages favor directness and simplicity; apply this guide only to exported APIs consumed outside one repo.

Contents:

- [Zero values and constructors](#zero-values-and-constructors)
- [Shape the exported API](#shape-the-exported-api)
- [Error contracts](#error-contracts)
- [Package layout and internal hiding](#package-layout-and-internal-hiding)
- [Doc comments and examples](#doc-comments-and-examples)
- [Versioning and go mod hygiene](#versioning-and-go-mod-hygiene)

## Zero values and constructors

State clearly how each exported struct behaves at its zero value:

- **Useful zero values** work for stateless options, filters (`OrderFilter{}`), buffers, and sync-bearing structs when no invariant can be violated.
- **Invalid zero values** are required for domain VOs, typed IDs (`OrderID{}`), and capability tokens (`Staff{}`): keep fields unexported, provide `IsZero() bool`, and document that callers must construct values with `Parse*` or `New*` (DOM-02, DOM-07, APP-19).
- Never accept a zero ID or zero capability and silently invent a fresh value.

## Shape the exported API

- Keep the exported surface minimal: unexported helpers can change freely, while every exported struct field, method signature, and constant is a compatibility promise.
- Prefer concrete types over exported interfaces unless callers need polymorphism or test substitution; accept small standard interfaces (`io.Reader`, `context.Context`) and return concrete structs (BP-22).
- Use an options struct (`type ClientConfig struct { ... }`) or functional options only when a constructor genuinely has several optional knobs; for three parameters or fewer, pass them directly (BP-21).
- Avoid package-level `init()` side effects and global mutable state (`http.DefaultClient`, package-global caches). Wire dependencies explicitly through constructors.
- Implement standard library interfaces where natural: `fmt.Stringer` for canonical text, `fmt.GoStringer` and `slog.LogValuer` with redaction for secret types (SEC-13), and `error` / `Unwrap() error` / `Is(error) bool` for error types.

## Error contracts

- Export either typed errors (`*OrderError` with `Kind` and `Code()`) or sentinel errors (`ErrNotStaff`, `ErrOverflow`) for every failure condition callers are expected to branch on (BP-01).
- Document which sentinels or error types a function returns and guarantee that wrapped causes remain inspectable through `errors.Is` and `errors.As` (BP-03).
- Treat `Code()` strings as permanent wire contracts once downstream services depend on them (DOM-15).

## Package layout and internal hiding

- Put implementation details that consumers must not import under `internal/` inside the module: the Go compiler enforces `internal/` boundaries automatically.
- Keep package names short, lowercase, and non-stuttering (`sharedkernel`, `orders`), avoiding root grab-bags (`utils`, `common`, `types`).
- Never introduce a dependency cycle between exported packages; split shared primitives into a dedicated leaf package only when two packages need them.

## Doc comments and examples

- Every exported package, type, function, method, and constant in a cross-repo module gets a `go doc` comment starting with its name, stating preconditions, zero-value semantics, concurrency safety, and error cases (BP-31).
- Add a package doc comment (`// Package ...`) in `doc.go` describing what belongs in the package and what does not.
- Add testable `Example*` functions in `*_test.go` so `go test` verifies usage snippets stay up to date.

## Versioning and go mod hygiene

- Follow Go module semantic versioning (`v1.x.y` for backwards-compatible additions; `/v2` module path suffix for breaking changes).
- Removing or renaming an exported symbol, adding a method to an exported interface, changing a struct's field type, or altering an error code are all breaking changes; record every change in a short changelog.
- Keep `go.mod` dependencies lean—every transitive dependency leaks into every consumer's build graph and `govulncheck` surface—and run `go mod tidy` and `govulncheck ./...` in CI.
- Set the `go` directive in `go.mod` to the lowest Go version consumers need to support; do not bump it casually without coordinating with downstream repos.
