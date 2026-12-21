# Errors

The aggregate's typed error struct and the shared `ValidationError`.

Contents:

- [DOM-15 One typed aggregate error with Kind and stable Code](#dom-15-one-typed-aggregate-error-with-kind-and-stable-code)
- [Pitfalls](#pitfalls)

## DOM-15 One typed aggregate error with Kind and stable Code

Define one `*<Agg>Error` struct per aggregate paired with a closed `<Agg>ErrorKind` string enum and exported sentinel pointers (`ErrOrderNotFound`, `ErrOrderConflict`, `ErrOrderInvalidTransition`), shared across the domain, application ports and use cases. A compound aggregate name may shorten to the context noun (`StockError` for `StockItem`).

- `Code() string` switches exhaustively over `e.Kind` (no hidden default handling domain variants) and returns stable `<agg>.<reason>` codes (`"order.invalid_transition"`, `"order.empty"`). Wire responses key on `Code()` and never change once clients depend on them. `OrderErrValidation` maps to HTTP 422 with wire code `"validation"` and `fields` (ADP-28, ADP-29); whole-request domain 422s keep their own code (`"order.empty"`).
- `Error() string` returns lowercase messages with no trailing punctuation and never formats wrapped causes with `%#v` or `%+v`.
- `Unwrap() error` exposes wrapped causes (`*sharedkernel.InfraError` or `sharedkernel.ValidationError`).
- `Is(target error) bool` matches sentinel `*<Agg>Error` values by `Kind`, so callers write `errors.Is(err, domain.ErrOrderNotFound)`.
- VOs return `sharedkernel.ValidationError{Field, Reason}` using static machine-readable codes only; it never stores the rejected input, which may be a password or PII (SEC-14).

**Bad**: untyped prose strings, separate error layers that drop causes, and echoed input values.

```go
type DomainError string

func (e DomainError) Error() string { return string(e) }

func ParseEmail(raw string) (string, error) {
	return "", DomainError("invalid email: " + raw) // leaks input; callers must match strings
}
```

**Good**: `*OrderError` with closed `OrderErrorKind`, sentinels, exhaustive `Code()`, `Unwrap()` and `Is()` (`internal/orders/domain/errors.go`).

```go
type OrderErrorKind string

const (
	OrderErrValidation        OrderErrorKind = "validation"
	OrderErrEmptyOrder        OrderErrorKind = "order.empty"
	OrderErrInvalidTransition OrderErrorKind = "order.invalid_transition"
	OrderErrNotFound          OrderErrorKind = "order.not_found"
	OrderErrCorrupt           OrderErrorKind = "order.corrupt"
	OrderErrInfrastructure    OrderErrorKind = "order.infrastructure"
)

type OrderError struct {
	Kind       OrderErrorKind
	Validation sharedkernel.ValidationError
	From, To   OrderStatus
	Detail     string
	cause      error
}

var (
	ErrOrderNotFound          = &OrderError{Kind: OrderErrNotFound}
	ErrOrderInvalidTransition = &OrderError{Kind: OrderErrInvalidTransition}
)

func (e *OrderError) Code() string {
	switch e.Kind {
	case OrderErrValidation:
		return "validation"
	case OrderErrEmptyOrder:
		return "order.empty"
	case OrderErrInvalidTransition:
		return "order.invalid_transition"
	case OrderErrNotFound:
		return "order.not_found"
	case OrderErrCorrupt:
		return "order.corrupt"
	case OrderErrInfrastructure:
		return "order.infrastructure"
	}
	return "order.infrastructure"
}

func (e *OrderError) Unwrap() error { return e.cause }

func (e *OrderError) Is(target error) bool {
	var other *OrderError
	return errors.As(target, &other) && e.Kind == other.Kind
}
```

## Pitfalls

- Defining separate `DomainError`, `RepositoryError` and `UseCaseError` types forces noisy translation and drops driver causes (DOM-15, BP-03).
- Formatting `err.Error()` from a database driver into the client-visible error code or message exposes schema details (DOM-15, ADP-28).
- Returning `OrderError` by value in one place and `*OrderError` by pointer in another breaks `errors.As(err, &oe)` (DOM-15, BP-01).
- Embedding user input in `ValidationError.Reason` leaks secrets or PII into 422 responses and logs (DOM-15, SEC-14).
