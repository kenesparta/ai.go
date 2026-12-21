# HTTP with `chi/v5`

The same adapter rules as `http-stdlib.md` and `errors.md` (ADP-01..ADP-09, ADP-28, ADP-29), using `github.com/go-chi/chi/v5`. Every DTO, `DecodeJSON`, `toPlaceOrderCommand`, `APIError`, `Problem`, `FromOrderError` and `WriteProblem` stays identical across `net/http` and `chi`; only routing, parameter extraction and middleware wiring change.

Contents:

1. [Handlers and route tables](#handlers-and-route-tables)
2. [Body limits, path params and rejections](#body-limits-path-params-and-rejections)
3. [Authentication and fail-closed permissions](#authentication-and-fail-closed-permissions)
4. [Testing chi routes in process](#testing-chi-routes-in-process)
5. [Differences at a glance](#differences-at-a-glance)
6. [Pitfalls](#pitfalls)

---

## Handlers and route tables

Register all routes for a module in one `chi.Router` function, literal segments before `{id}` parameters (ADP-08). Keep public routes separate from the authenticated group, and wire pre-built use cases from `Dependencies` once at startup (ADP-01, ADP-22).

**Bad**: scattering `r.Post` across `main.go` and skipping `NotFound`/`MethodNotAllowed` overrides so `chi` returns plain text.

```go
r := chi.NewRouter()
r.Post("/orders", placeOrderHandler) // no auth group, no permission middleware, plain-text 404/405
```

**Good**

```go
func NewChiRouter(deps Dependencies) http.Handler {
	r := chi.NewRouter()
	h := &ordersHandler{deps: deps}

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		WriteProblem(w, req, deps.Logger, &APIError{
			Status: http.StatusNotFound, Code: "route.not_found", Title: "Not Found",
		})
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		WriteProblem(w, req, deps.Logger, &APIError{
			Status: http.StatusMethodNotAllowed, Code: "http.method_not_allowed", Title: "Method Not Allowed",
		})
	})

	// Public routes.
	r.Get("/health/live", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Protected routes: authenticate installs Caller; per-route require promotes Actor.
	r.Group(func(pr chi.Router) {
		pr.Use(h.authenticate)
		pr.Route("/orders", func(or chi.Router) {
			or.With(h.require(auth.PermOrderPlace)).Post("/", h.placeOrder)
			or.With(h.require(auth.PermOrderReadOwn)).Get("/", h.listOrders)
			or.With(h.require(auth.PermOrderReadOwn)).Get("/{id}", h.getOrder)
			or.With(h.require(auth.PermOrderCancel)).Post("/{id}/cancel", h.cancelOrder)
			or.With(h.require(auth.PermOrderConfirm)).Post("/{id}/confirm", h.confirmOrder)
		})
	})
	return r
}
```

## Body limits, path params and rejections

Extract path parameters with `chi.URLParam(r, "id")` and validate immediately through `domain.ParseOrderID`. Keep `DecodeJSON(w, r, &req, BodyLimit)` (which enforces `Content-Type`, `http.MaxBytesReader`, `DisallowUnknownFields` and single-value JSON) and `WriteProblem` so every rejection emits RFC 9457 `application/problem+json` (ADP-03, ADP-06, ADP-28).

```go
func (h *ordersHandler) getOrder(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorFromContext(r.Context())
	if !ok {
		WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrUnauthenticated))
		return
	}
	id, err := domain.ParseOrderID(chi.URLParam(r, "id"))
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, &APIError{
			Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request",
		})
		return
	}
	view, err := h.deps.OrderQueries.FindView(r.Context(), id, actor.ID)
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, FromOrderError(err))
		return
	}
	if view == nil {
		WriteProblem(w, r, h.deps.Logger, FromOrderError(domain.ErrOrderNotFound))
		return
	}
	writeJSON(w, http.StatusOK, toOrderResponse(view))
}
```

Do not use `chi/middleware.Logger` alongside a custom `log/slog` access log (ADP-25): `middleware.Logger` prints unstructured text and can log query strings. Keep one outermost `slog` middleware in `internal/api/startup.go`.

## Authentication and fail-closed permissions

Store the verified identity from `authenticate` under an unexported `callerContextKey`, and promote it to `actorContextKey` only inside `require(perm)`. If a developer registers a new route under the authenticated group and forgets `or.With(h.require(...))`, `ActorFromContext(r.Context())` returns `false` and the handler fails closed with 401 instead of serving an unauthorized caller (SEC-02, SEC-03).

```go
type callerContextKey struct{}

func (h *ordersHandler) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, err := h.deps.Auth.Authenticate(r.Context(), r)
		if err != nil {
			WriteProblem(w, r, h.deps.Logger, AuthError(err))
			return
		}
		ctx := context.WithValue(r.Context(), callerContextKey{}, actor)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *ordersHandler) require(perm auth.Permission) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			caller, ok := r.Context().Value(callerContextKey{}).(sharedkernel.Actor)
			if !ok || caller.IsZero() {
				WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrUnauthenticated))
				return
			}
			if !auth.Allowed(caller.Role, perm) {
				WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrForbidden))
				return
			}
			next.ServeHTTP(w, r.WithContext(WithActor(r.Context(), caller)))
		})
	}
}
```

## Testing chi routes in process

Test the real `chi.Router` with `httptest.NewRecorder()` over `InMemory*` fakes. Cover anonymous 401, forbidden role 403, authorized 201, unknown route 404 `application/problem+json`, and a regression test verifying that a route missing `require` fails closed.

```go
func TestChiPlaceOrderPermissions(t *testing.T) {
	customer := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleCustomer}
	staff := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleStaff}
	repo := fakes.NewInMemoryOrderRepository()
	cat := fakes.NewInMemoryCatalog(map[domain.SKU]domain.Money{mustSKU(t, "BOOK-1"): mustMoney(t, 1200)})

	router := httpapi.NewChiRouter(httpapi.Dependencies{
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:         headerAuth{actors: map[string]sharedkernel.Actor{"cust": customer, "staff": staff}},
		PlaceOrder:   application.NewPlaceOrder(repo, cat),
		CancelOrder:  application.NewCancelOrder(repo),
		ConfirmOrder: application.NewConfirmOrder(repo),
		OrderQueries: repo,
	})

	body := `{"address":{"street":"123 Main St","city":"Lima","postal_code":"15001"},"lines":[{"sku":"BOOK-1","quantity":1}]}`
	if rec := doJSON(t, router, http.MethodPost, "/orders", "", body); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous POST /orders = %d, want 401", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodPost, "/orders", "cust", body); rec.Code != http.StatusCreated {
		t.Errorf("customer POST /orders = %d, want 201", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodGet, "/does-not-exist", "cust", ""); rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("404 Content-Type = %q, want application/problem+json", rec.Header().Get("Content-Type"))
	}
}
```

## Differences at a glance

| Concern | stdlib `net/http` `ServeMux` | `chi/v5` |
|---|---|---|
| Route registration | `mux.Handle("POST /orders/{id}/cancel", ...)` | `r.Route("/orders", func(or chi.Router) { or.Post("/{id}/cancel", ...) })` |
| Path parameter | `r.PathValue("id")` | `chi.URLParam(r, "id")` |
| Route-scoped middleware | `h.protect(perm, handler)` wrapper | `pr.Use(h.authenticate)` + `or.With(h.require(perm))` |
| Unknown route / 405 | Wrap mux or custom fallback handler | `r.NotFound(...)` + `r.MethodNotAllowed(...)` |
| Body limit & JSON decode | Same `DecodeJSON` (`http.MaxBytesReader`) | Same `DecodeJSON` (`http.MaxBytesReader`) |
| Error mapping & Problem | Same `APIError` + `WriteProblem` | Same `APIError` + `WriteProblem` |
| In-process test | `httptest.NewRecorder` + `router.ServeHTTP` | `httptest.NewRecorder` + `router.ServeHTTP` |

## Pitfalls

- Populating `actorContextKey` directly inside `authenticate` lets any route registered without `require(perm)` run for every authenticated user (SEC-02).
- Leaving `chi`'s default `NotFound` and `MethodNotAllowed` handlers returns `text/plain` instead of RFC 9457 `application/problem+json` (ADP-06).
- Adding `chi/middleware.Logger` prints unstructured text and leaks query-string PII alongside your `slog` access log (ADP-25).
- Calling `r.PathValue("id")` inside a `chi` route returns `""` unless also wired on Go's `ServeMux`; use `chi.URLParam(r, "id")` consistently in `chi` handlers (ADP-08).
