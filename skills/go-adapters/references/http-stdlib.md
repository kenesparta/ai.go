# HTTP with stdlib `net/http`

Handlers, DTOs, payload bounds, success statuses, route tables and in-process `httptest` coverage using the standard library `http.ServeMux` (method + `{id}` patterns). Error mapping, RFC 9457 `Problem` rendering and field-error collection are in `errors.md`; `chi/v5` equivalents are in `http-chi.md`.

Contents:

1. [ADP-01 Handlers are thin](#adp-01-handlers-are-thin)
2. [ADP-02 DTOs live in the app package](#adp-02-dtos-live-in-the-app-package)
3. [ADP-03 Cap lengths and the body](#adp-03-cap-lengths-and-the-body)
4. [ADP-07 Success statuses](#adp-07-success-statuses)
5. [ADP-08 One route table per module](#adp-08-one-route-table-per-module)
6. [ADP-09 No hand-typed links](#adp-09-no-hand-typed-links)
7. [Testing handlers in process](#testing-handlers-in-process)
8. [Pitfalls](#pitfalls)

---

## ADP-01 Handlers are thin

A handler extracts the verified `Actor` from context, decodes bounded input, builds a command, executes a use case constructed at startup, and writes a response DTO. Ownership checks, existence checks and lifecycle transitions belong to the use case and aggregate.

**Bad**: handler constructs a repository, checks ownership manually, and guesses the revision.

```go
func cancelOrder(pool *pgxpool.Pool, w http.ResponseWriter, r *http.Request) {
	actor, _ := ActorFromContext(r.Context())
	repo := pgstore.NewPgOrderRepository(pool) // rebuilt per request (ADP-22)
	id, _ := domain.ParseOrderID(r.PathValue("id"))
	loaded, err := repo.FindByIDUnscoped(r.Context(), id)
	if err != nil || loaded == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if loaded.Order.CustomerID() != actor.ID {
		http.Error(w, "forbidden", http.StatusForbidden) // leaks existence; business rule in handler
		return
	}
	_ = loaded.Order.Cancel(time.Now().UTC())
	_ = repo.Update(r.Context(), loaded.Order, 0, loaded.Order.TakeEvents()) // hardcoded revision
	w.WriteHeader(http.StatusNoContent)
}
```

**Good**: `CancelOrder` owns the scoped load, transition and conditional update.

```go
func (h *ordersHandler) cancelOrder(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorFromContext(r.Context())
	if !ok {
		WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrUnauthenticated))
		return
	}
	id, err := domain.ParseOrderID(r.PathValue("id"))
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"})
		return
	}
	if err := h.deps.CancelOrder.Execute(r.Context(), application.CancelOrderCommand{Actor: actor.ID, OrderID: id}); err != nil {
		WriteProblem(w, r, h.deps.Logger, FromOrderError(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
```

## ADP-02 DTOs live in the app package

`*Request` and `*Response` carry `json:"..."` struct tags only inside `internal/api/httpapi/` (`tools/checkrules` forbids `json` tags in `domain/` and `sharedkernel/`). Serialize monetary minor units (`TotalCents`, `UnitPriceCents`) as exact decimal strings (`domain.FormatCents`) for JavaScript precision (UI-01) and timestamps as RFC 3339 UTC strings. When roles see different fields, define separate audience-specific response structs (`OrderResponse`, `StaffOrderResponse`).

**Bad**: marshaling a BC view or domain struct directly couples the wire format to internal names.

```go
// internal/orders/application/views.go — json tags in BC package
type OrderView struct {
	ID         domain.OrderID `json:"id"` // renaming a field breaks clients
	TotalCents int64          `json:"total_cents"`
}
```

**Good**: map `*application.OrderView` to an `internal/api/httpapi` response DTO.

```go
type OrderResponse struct {
	ID         string              `json:"id"`
	Status     string              `json:"status"`
	Street     string              `json:"street"`
	City       string              `json:"city"`
	PostalCode string              `json:"postal_code"`
	TotalCents string              `json:"total_cents"`
	Currency   string              `json:"currency"`
	Lines      []OrderLineResponse `json:"lines"`
	PlacedAt   string              `json:"placed_at"`
	ShippedAt  *string             `json:"shipped_at,omitempty"`
}

func toOrderResponse(view *application.OrderView) OrderResponse {
	lines := make([]OrderLineResponse, len(view.Lines))
	for i, l := range view.Lines {
		lines[i] = OrderLineResponse{
			SKU:            l.SKU.String(),
			Quantity:       l.Quantity,
			UnitPriceCents: domain.FormatCents(l.UnitPriceCents),
			Currency:       l.Currency.String(),
		}
	}
	var shippedAt *string
	if view.ShippedAt != nil {
		s := view.ShippedAt.UTC().Format(time.RFC3339)
		shippedAt = &s
	}
	return OrderResponse{
		ID: view.ID.String(), Status: view.Status.String(),
		Street: view.Street, City: view.City, PostalCode: view.PostalCode,
		TotalCents: domain.FormatCents(view.TotalCents), Currency: view.Currency.String(),
		Lines: lines, PlacedAt: view.PlacedAt.UTC().Format(time.RFC3339), ShippedAt: shippedAt,
	}
}
```

## ADP-03 Cap lengths and the body

Apply `http.MaxBytesReader` explicitly (`BodyLimit = 64 << 10`), enforce `Content-Type`, call `dec.DisallowUnknownFields()`, and reject trailing tokens after the first JSON object (`DecodeJSON` in `errors.md`). Cap every slice (`domain.MaxOrderLines`) and rune count (`sharedkernel.BoundedText`, VO constructors) during Request-to-Command conversion so a hostile client cannot force unbounded work or smuggle `customer_id`.

**Bad**: raw `json.NewDecoder(r.Body).Decode(&req)` accepts multi-gigabyte bodies, unknown fields and trailing payloads.

```go
var req PlaceOrderRequest
if err := json.NewDecoder(r.Body).Decode(&req); err != nil { // unbounded body; unknown fields ignored
	http.Error(w, err.Error(), http.StatusBadRequest)
	return
}
```

**Good**: bounded decode plus explicit slice and rune limits in `toPlaceOrderCommand`.

```go
var req PlaceOrderRequest
if apiErr := DecodeJSON(w, r, &req, BodyLimit); apiErr != nil {
	WriteProblem(w, r, h.deps.Logger, apiErr)
	return
}
cmd, fieldErrs := toPlaceOrderCommand(actor.ID, req)
if len(fieldErrs) > 0 {
	WriteProblem(w, r, h.deps.Logger, ValidationAPIError(fieldErrs))
	return
}
```

## ADP-07 Success statuses

A create returns `201 Created` with the new ID in the JSON body and a `Location` header. Never return 2xx when nothing changed (a second cancel fails with `ErrOrderInvalidTransition` → 409). Use `PUT` only for idempotent replacements; use `POST` for appends and lifecycle transitions.

**Bad**: returning 200 OK when the order was already cancelled hides the failed transition.

```go
if errors.Is(err, domain.ErrOrderInvalidTransition) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true}) // silent lie to client
	return
}
```

**Good**

```go
id, err := h.deps.PlaceOrder.Execute(r.Context(), cmd)
if err != nil {
	WriteProblem(w, r, h.deps.Logger, FromOrderError(err))
	return
}
w.Header().Set("Location", "/orders/"+id.String())
writeJSON(w, http.StatusCreated, CreatedResponse{ID: id.String()})
```

## ADP-08 One route table per module

Register all routes for a module in one function (`NewRouter` or `registerOrderRoutes(mux, h)`) using explicit method + path patterns on a dedicated `http.NewServeMux()` (never `http.DefaultServeMux`), placing literal segments before `{id}` parameters. Put resource IDs in path segments, never PII (such as email addresses) in query strings that land in access logs or browser history. Keep a short, explicit list of public routes (`/health/live`, `/health/ready`, login) and wrap every protected route with `h.protect(perm, handler)` so authentication and RBAC fail closed (SEC-01, SEC-03).

**Bad**: scattering routes across `http.DefaultServeMux` and putting an email in the query string.

```go
http.HandleFunc("/orders/", handleOrders)    // global mux, manual path splitting, no auth boundary
http.HandleFunc("/users", findUserByEmail)   // GET /users?email=ana@example.com puts PII in logs
```

**Good**

```go
func NewRouter(deps Dependencies) http.Handler {
	mux := http.NewServeMux()
	h := &ordersHandler{deps: deps}

	// Explicit public routes.
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Protected routes: every route declares its required Permission.
	mux.Handle("POST /orders", h.protect(auth.PermOrderPlace, h.placeOrder))
	mux.Handle("GET /orders", h.protect(auth.PermOrderReadOwn, h.listOrders))
	mux.Handle("GET /orders/{id}", h.protect(auth.PermOrderReadOwn, h.getOrder))
	mux.Handle("POST /orders/{id}/cancel", h.protect(auth.PermOrderCancel, h.cancelOrder))
	mux.Handle("POST /orders/{id}/confirm", h.protect(auth.PermOrderConfirm, h.confirmOrder))

	return mux
}
```

Wrap the `ServeMux` with an unknown-route/method-not-allowed responder (see `errors.md`) if unmatched requests must also emit `application/problem+json`.

## ADP-09 No hand-typed links

Hand-typed link strings drift from route registrations. Either omit hypermedia links or build them from the exact route constant registered on the mux and assert in a contract test that every generated link resolves on the real router.

**Bad**

```go
links["cancel"] = "/api/v1/orders/" + id.String() + "/cancellation" // actual route is /orders/{id}/cancel
```

**Good**

```go
const routeOrderCancel = "/orders/{id}/cancel"

// Registered on mux: mux.Handle("POST "+routeOrderCancel, h.protect(auth.PermOrderCancel, h.cancelOrder))
func orderCancelLink(id domain.OrderID) string {
	return strings.Replace(routeOrderCancel, "{id}", id.String(), 1)
}
```

## Testing handlers in process

Exercise the real router over `internal/orders/application/fakes` using `httptest.NewRecorder()` and `httptest.NewRequest()` with no database or socket. Keep real authentication and permission checks active so tests verify anonymous 401, owner 200/201, non-owner 404, staff 403/204 and multi-field 422 responses.

```go
func TestAnotherCustomersOrderIs404(t *testing.T) {
	owner := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleCustomer}
	other := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleCustomer}
	repo := fakes.NewInMemoryOrderRepository()
	cat := fakes.NewInMemoryCatalog(map[domain.SKU]domain.Money{mustSKU(t, "BOOK-1"): mustMoney(t, 1200)})

	router := httpapi.NewRouter(httpapi.Dependencies{
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:         headerAuth{actors: map[string]sharedkernel.Actor{"owner": owner, "other": other}},
		PlaceOrder:   application.NewPlaceOrder(repo, cat),
		CancelOrder:  application.NewCancelOrder(repo),
		ConfirmOrder: application.NewConfirmOrder(repo),
		OrderQueries: repo,
	})

	// Place order as owner, then assert other customer gets 404 and anonymous gets 401.
	createRec := doJSON(t, router, http.MethodPost, "/orders", "owner",
		`{"address":{"street":"123 Main St","city":"Lima","postal_code":"15001"},"lines":[{"sku":"BOOK-1","quantity":2}]}`)
	if createRec.Code != http.StatusCreated || createRec.Header().Get("Location") == "" {
		t.Fatalf("POST /orders status=%d location=%q", createRec.Code, createRec.Header().Get("Location"))
	}
	var created httpapi.CreatedResponse
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}

	otherRec := doJSON(t, router, http.MethodGet, "/orders/"+created.ID, "other", "")
	if otherRec.Code != http.StatusNotFound {
		t.Errorf("other customer GET status = %d, want 404", otherRec.Code)
	}
}
```

## Pitfalls

- Putting `customer_id` or `id` on `PlaceOrderRequest` lets callers spoof ownership (SEC-05); derive the actor from auth context and use `DisallowUnknownFields()`.
- Returning 403 instead of 404 when another customer requests an order ID lets callers enumerate existing IDs (ADP-05).
- Calling `application.NewPlaceOrder(...)` inside `placeOrder` rebuilds use cases on every request (ADP-22).
- Registering routes on `http.DefaultServeMux` leaks test routes and pprof/debug handlers registered by imported packages (ADP-08).
- Returning `http.Error` plain text on bad JSON or invalid path UUIDs breaks clients expecting RFC 9457 `Problem` bodies (ADP-06, ADP-28).
