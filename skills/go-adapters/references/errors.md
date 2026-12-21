# Errors on the wire

One `APIError` and `WriteProblem` mapper per app in `internal/api/httpapi/problem.go`, mapping every aggregate error exhaustively into RFC 9457 `application/problem+json` with a stable `code` and, on 422 validation failures, every field error collected in one pass.

Contents:

1. [ADP-04 One APIError, matched exhaustively](#adp-04-one-apierror-matched-exhaustively)
2. [ADP-05 Status categories](#adp-05-status-categories)
3. [ADP-28 Problem details with a stable code](#adp-28-problem-details-with-a-stable-code)
4. [ADP-06 Decode and routing rejections use the same shape](#adp-06-decode-and-routing-rejections-use-the-same-shape)
5. [ADP-29 Collect every field error](#adp-29-collect-every-field-error)
6. [Pitfalls](#pitfalls)

---

## ADP-04 One APIError, matched exhaustively

The app package owns `APIError` and one `From<Agg>Error(err error) *APIError` function per aggregate. Switch over `oe.Kind` with **no `default:` arm inside the `switch`** so `golangci-lint`'s `exhaustive` linter rejects any new `OrderErrorKind` until its HTTP status is explicitly decided. Bounded-context packages never import `net/http`.

**Bad**: per-handler ad-hoc switches with a silent `default` catch-all.

```go
var oe *ordersdomain.OrderError
if errors.As(err, &oe) {
	switch oe.Kind {
	case ordersdomain.OrderErrNotFound:
		http.Error(w, "not found", http.StatusNotFound)
	default:
		http.Error(w, err.Error(), http.StatusBadRequest) // new kinds silently become 400 + prose
	}
}
```

**Good**: one exhaustive mapper per aggregate in `internal/api/httpapi/problem.go`.

```go
func FromOrderError(err error) *APIError {
	var oe *ordersdomain.OrderError
	if !errors.As(err, &oe) {
		return &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: err}
	}
	switch oe.Kind {
	case ordersdomain.OrderErrValidation:
		return ValidationAPIError([]sharedkernel.ValidationError{oe.Validation})
	case ordersdomain.OrderErrEmptyOrder, ordersdomain.OrderErrTooManyLines,
		ordersdomain.OrderErrDuplicateLine, ordersdomain.OrderErrUnknownSKU:
		return &APIError{Status: http.StatusUnprocessableEntity, Code: oe.Code(), Title: "Unprocessable Entity"}
	case ordersdomain.OrderErrNotFound, ordersdomain.OrderErrLineNotFound:
		return &APIError{Status: http.StatusNotFound, Code: oe.Code(), Title: "Not Found"}
	case ordersdomain.OrderErrConflict, ordersdomain.OrderErrNotEditable, ordersdomain.OrderErrInvalidTransition:
		return &APIError{Status: http.StatusConflict, Code: oe.Code(), Title: "Conflict"}
	case ordersdomain.OrderErrCorrupt, ordersdomain.OrderErrInfrastructure:
		return &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: oe}
	}
	return &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error", cause: oe}
}
```

`FromUserError` and `AuthError` follow the same pattern (`sharedkernel.ErrNotStaff` → 403 `auth.forbidden`, `auth.ErrRateLimitExceeded` → 429 `auth.rate_limited`).

## ADP-05 Status categories

| Category | Status | Examples |
|---|---|---|
| Malformed request | 400 | invalid JSON syntax, unknown field, trailing tokens, bad UUID path param |
| Well-formed but invalid | 422 | `OrderErrValidation` (`code: "validation"` + `fields`), `OrderErrEmptyOrder` (`order.empty`), `OrderErrUnknownSKU` (`order.unknown_sku`) |
| Unauthenticated | 401 | `UserErrInvalidCredentials`, missing/expired token (`WWW-Authenticate: Bearer`) |
| Forbidden | 403 | `auth.ErrForbidden`, `sharedkernel.ErrNotStaff`, `UserErrRoleNotHeld` |
| Missing or not yours | 404 | `OrderErrNotFound`, `OrderErrLineNotFound`, `UserErrNotFound` |
| Wrong state / conflict / unique | 409 | `OrderErrConflict`, `OrderErrNotEditable`, `OrderErrInvalidTransition`, `UserErrEmailTaken`, `UserErrRoleUnchanged` |
| Payload too large / wrong media | 413 / 415 | `*http.MaxBytesError`, unsupported `Content-Type` |
| Rate limit exceeded | 429 | `auth.ErrRateLimitExceeded` (`Retry-After` header, SEC-09) |
| Data corruption / infra failure | 500 | `OrderErrCorrupt`, `OrderErrInfrastructure`, unexpected `error` |

A non-owner receives 404 so IDs cannot be probed. A 500 never exposes driver messages or stack details; `WriteProblem` logs `apiErr.cause` once via `slog` (BP-04). Stored rows violating invariants (`OrderErrCorrupt`) are 500 server bugs, never 422.

**Bad**: leaking internal `pgx` text and mapping `NotFound` to 500.

```go
if err != nil {
	http.Error(w, err.Error(), http.StatusInternalServerError) // leaks SQL constraint names and hides 404/409
	return
}
```

**Good**: log 5xx causes once inside `WriteProblem` and send a generic `"internal"` body.

```go
func WriteProblem(w http.ResponseWriter, r *http.Request, logger *slog.Logger, apiErr *APIError) {
	if apiErr == nil {
		apiErr = &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error"}
	}
	if apiErr.Status >= http.StatusInternalServerError && logger != nil {
		logger.ErrorContext(r.Context(), "request failed",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", apiErr.Status),
			slog.Any("err", apiErr.cause),
		)
	}
	if apiErr.Status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	if apiErr.Status == http.StatusTooManyRequests && apiErr.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(apiErr.RetryAfter))
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(Problem{
		Type: "about:blank", Title: apiErr.Title, Status: apiErr.Status,
		Code: apiErr.Code, Fields: apiErr.Fields,
	})
}
```

## ADP-28 Problem details with a stable code

Every error response uses `Content-Type: application/problem+json` and includes `code` (sourced from `<Agg>Error.Code()`, fixed `http.*`/`auth.*`/`route.*` codes, or `"internal"`). Validation 422 responses use `code: "validation"` with `fields: [{"field":"...","reason":"..."}]`; whole-request domain 422s keep their own code (`"order.empty"`, `"order.unknown_sku"`). Clients switch on `code`; `title` is not part of the API contract. Never derive `code` from `err.Error()` or wrapped causes.

```json
{"type":"about:blank","title":"Unprocessable Entity","status":422,"code":"validation","fields":[{"field":"city","reason":"required"},{"field":"quantity","reason":"out_of_range"}]}
{"type":"about:blank","title":"Unprocessable Entity","status":422,"code":"order.empty"}
```

**Bad**: building JSON from `err.Error()` or echoing invalid input values.

```go
_ = json.NewEncoder(w).Encode(map[string]string{
	"error": err.Error(),                    // unstable prose; may contain driver text
	"value": req.Password,                   // echoes secret back to caller
})
```

**Good**: `Problem` and `FieldError` hold only static machine-readable codes.

```go
type FieldError struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

type Problem struct {
	Type   string       `json:"type"`
	Title  string       `json:"title"`
	Status int          `json:"status"`
	Code   string       `json:"code"`
	Fields []FieldError `json:"fields,omitempty"`
}
```

## ADP-06 Decode and routing rejections use the same shape

Bad JSON, unknown fields, trailing tokens, body overflow (`*http.MaxBytesError` → 413), wrong `Content-Type` (415), invalid path/query params (400), unknown routes (404) and wrong methods (405) all pass through `WriteProblem` so clients always parse one `Problem` envelope.

**Bad**: relying on `http.Error` or `http.NotFound` sends `text/plain` and exposes `json.SyntaxError` details.

```go
if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
	http.Error(w, err.Error(), http.StatusBadRequest) // plain text, inconsistent envelope
	return
}
```

**Good**: `DecodeJSON` translates every decode failure into `*APIError`.

```go
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) *APIError {
	if maxBytes <= 0 {
		maxBytes = BodyLimit
	}
	if ct := r.Header.Get("Content-Type"); ct != "" && ct != "application/json" && ct != "application/json; charset=utf-8" {
		return &APIError{Status: http.StatusUnsupportedMediaType, Code: "http.unsupported_media_type", Title: "Unsupported Media Type"}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return &APIError{Status: http.StatusRequestEntityTooLarge, Code: "http.payload_too_large", Title: "Payload Too Large"}
		}
		return &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"}
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"}
	}
	return nil
}
```

## ADP-29 Collect every field error

Individual domain VO constructors (`ParseSKU`, `NewQuantity`, `NewDeliveryAddress`) fail fast on their own invariant. Request-to-Command conversion (`toPlaceOrderCommand`) validates every field — including nested address components (`street`, `city`, `postal_code`), line-count cap, and each line's `sku` and `quantity` — collecting every `sharedkernel.ValidationError` into one slice for a single 422 response.

**Bad**: returning immediately on the first invalid field hides all remaining errors from the form.

```go
addr, err := domain.NewDeliveryAddress(req.Address.Street, req.Address.City, req.Address.PostalCode)
if err != nil {
	return application.PlaceOrderCommand{}, err // stops at blank street; city, postal_code, lines hidden
}
```

**Good**: check every component and line up to `domain.MaxOrderLines`, appending each `ValidationError`.

```go
func toPlaceOrderCommand(actor sharedkernel.UserID, req PlaceOrderRequest) (application.PlaceOrderCommand, []sharedkernel.ValidationError) {
	var errs []sharedkernel.ValidationError

	street, err := sharedkernel.BoundedText("street", req.Address.Street, domain.MaxStreetRunes)
	if err != nil {
		errs = appendValidation(errs, err)
	}
	city, err := sharedkernel.BoundedText("city", req.Address.City, domain.MaxCityRunes)
	if err != nil {
		errs = appendValidation(errs, err)
	}
	postal, err := sharedkernel.BoundedText("postal_code", req.Address.PostalCode, domain.MaxPostalRunes)
	if err != nil {
		errs = appendValidation(errs, err)
	}
	var addr domain.DeliveryAddress
	if len(errs) == 0 {
		addr, err = domain.NewDeliveryAddress(street, city, postal)
		if err != nil {
			errs = appendValidation(errs, err)
		}
	}
	if len(req.Lines) > domain.MaxOrderLines {
		errs = append(errs, sharedkernel.ValidationError{Field: "lines", Reason: "too_many"})
	}
	lines := make([]application.RequestedLine, 0, min(len(req.Lines), domain.MaxOrderLines))
	for i := 0; i < len(req.Lines) && i < domain.MaxOrderLines; i++ {
		sku, skuErr := domain.ParseSKU(req.Lines[i].SKU)
		if skuErr != nil {
			errs = appendValidation(errs, skuErr)
		}
		qty, qtyErr := domain.NewQuantity(req.Lines[i].Quantity)
		if qtyErr != nil {
			errs = appendValidation(errs, qtyErr)
		}
		if skuErr == nil && qtyErr == nil {
			lines = append(lines, application.RequestedLine{SKU: sku, Quantity: qty})
		}
	}
	if len(errs) > 0 {
		return application.PlaceOrderCommand{}, errs
	}
	return application.PlaceOrderCommand{Actor: actor, Address: addr, Lines: lines}, nil
}
```

## Pitfalls

- Adding `default:` inside `switch oe.Kind` disables `exhaustive` and turns future domain errors into unexpected statuses (ADP-04).
- Logging an error in the handler and again in `WriteProblem` writes duplicate error logs per failure (ADP-05, BP-04).
- Returning distinct 401 codes for "unknown email" and "wrong password" creates an account enumeration oracle; use `user.invalid_credentials` for both (SEC-09).
- Stopping after the first blank address field in `toPlaceOrderCommand` forces users through multiple form submissions (ADP-29).
- Deriving `Problem.Code` from `err.Error()` leaks wrapped Postgres error text to clients (ADP-28).
