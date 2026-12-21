# Access control

Authentication, route-declared RBAC, ownership, role delegation and live store lookups. The Good examples come from the shared model (`internal/api/httpapi/orders.go`, `internal/api/auth/auth.go`, `internal/accounts/domain/user.go`, `internal/accounts/application/usecases.go`). `APIError`, `WriteProblem` and `DecodeJSON` belong to `internal/api/httpapi` (see the `go-adapters` skill).

Contents:

- [The shape](#the-shape)
- [SEC-01 Authenticate everything except an explicit public list](#sec-01-authenticate-everything-except-an-explicit-public-list)
- [SEC-02 Authorization fails closed](#sec-02-authorization-fails-closed)
- [SEC-03 Declare the policy where the route is registered](#sec-03-declare-the-policy-where-the-route-is-registered)
- [SEC-04 Two layers: RBAC at the route, ownership in the use case and query](#sec-04-two-layers-rbac-at-the-route-ownership-in-the-use-case-and-query)
- [SEC-05 The caller's identity comes from the token](#sec-05-the-callers-identity-comes-from-the-token)
- [SEC-06 A small typed permission matrix, fully tested](#sec-06-a-small-typed-permission-matrix-fully-tested)
- [SEC-21 Check role delegation](#sec-21-check-role-delegation)
- [SEC-22 Role and status come from the store on every request](#sec-22-role-and-status-come-from-the-store-on-every-request)
- [Pitfalls](#pitfalls)

## The shape

1. `httpapi.NewRouter` registers a short, explicit list of public routes (health probes, login) on a dedicated `http.ServeMux`.
2. Every protected route wraps its handler in `h.protect(perm, handler)`.
3. `protect` calls `Authenticator.Authenticate(ctx, r)` (valid JWT, not revoked, user active in the store → 401 on failure), checks `auth.Allowed(actor.Role, perm)` (403 on failure), and is the **only** middleware that calls `WithActor(r.Context(), actor)`.
4. Handlers read `actor, ok := ActorFromContext(r.Context())` and reject `!ok` with 401, so a route registered without `protect` cannot serve.
5. Ownership lives below the route: the use case passes `actor.ID` to every port call, and Postgres filters every read and `UPDATE` by `customer_id` (APP-06, ADP-11).

## SEC-01 Authenticate everything except an explicit public list

**Bad**: one flat mux where each handler is expected to remember to authenticate.

```go
func NewRouter(deps Dependencies) http.Handler {
	mux := http.NewServeMux()
	h := &ordersHandler{deps: deps}
	mux.HandleFunc("GET /health/live", live)
	mux.HandleFunc("POST /auth/login", h.logIn)
	mux.HandleFunc("GET /orders", h.listOrders)
	mux.HandleFunc("POST /orders/{id}/confirm", h.confirmOrder) // auth check forgotten
	return mux
}
```

**Good**: public routes are a short explicit list; every other route goes through `h.protect` (`internal/api/httpapi/orders.go`).

```go
func NewRouter(deps Dependencies) http.Handler {
	mux := http.NewServeMux()
	h := &ordersHandler{deps: deps}

	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("POST /orders", h.protect(auth.PermOrderPlace, h.placeOrder))
	mux.Handle("GET /orders", h.protect(auth.PermOrderReadOwn, h.listOrders))
	mux.Handle("GET /orders/{id}", h.protect(auth.PermOrderReadOwn, h.getOrder))
	mux.Handle("POST /orders/{id}/cancel", h.protect(auth.PermOrderCancel, h.cancelOrder))
	mux.Handle("POST /orders/{id}/confirm", h.protect(auth.PermOrderConfirm, h.confirmOrder))

	return mux
}
```

Add a route table test that sends an unauthenticated request to every protected route and asserts 401.

## SEC-02 Authorization fails closed

If the resource, action or method cannot be classified, deny.

**Bad**: a map lookup that lets unmapped paths pass through.

```go
func rbac(policy map[string]sharedkernel.Role, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		required, ok := policy[r.URL.Path]
		if !ok {
			next.ServeHTTP(w, r) // unmapped path, new route or typo: waved through
			return
		}
		_ = required
		next.ServeHTTP(w, r)
	})
}
```

**Good**: `protect` refuses unknown roles/permissions and is the sole installer of the private context key (`internal/api/httpapi/orders.go`).

```go
type actorContextKey struct{}

func ActorFromContext(ctx context.Context) (sharedkernel.Actor, bool) {
	a, ok := ctx.Value(actorContextKey{}).(sharedkernel.Actor)
	return a, ok && !a.IsZero()
}

func (h *ordersHandler) protect(perm auth.Permission, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, err := h.deps.Auth.Authenticate(r.Context(), r)
		if err != nil {
			WriteProblem(w, r, h.deps.Logger, AuthError(err))
			return
		}
		if !auth.Allowed(actor.Role, perm) {
			WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrForbidden))
			return
		}
		next(w, r.WithContext(WithActor(r.Context(), actor)))
	})
}
```

An unexported `actorContextKey` ensures external packages cannot forge an actor on `r.Context()`.

## SEC-03 Declare the policy where the route is registered

Never classify authorization by inspecting `r.URL.RawPath`, `r.RequestURI` or string prefixes in middleware: `/%61dmin`, `//admin` and `/admin/../orders` reach handlers while bypassing naive string checks.

**Bad**

```go
func adminGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, ok := ActorFromContext(r.Context())
		if strings.HasPrefix(r.URL.RawPath, "/admin") && (!ok || actor.Role != sharedkernel.RoleAdmin) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
```

**Good**: attach the permission directly to the `http.ServeMux` `"METHOD /path/{id}"` registration (two methods on one path each carry their own `protect` call).

```go
mux.Handle("POST /orders", h.protect(auth.PermOrderPlace, h.placeOrder))
mux.Handle("GET /orders", h.protect(auth.PermOrderReadOwn, h.listOrders))
mux.Handle("PUT /users/{id}/role", h.protect(auth.PermRoleGrant, h.grantRole))
```

## SEC-04 Two layers: RBAC at the route, ownership in the use case and query

The route answers whether the role may perform the action; the use case and query port answer whether the row belongs to the caller. Random or UUIDv7 IDs are never access control.

**Bad**: RBAC ran, but the query takes no owner, enabling cross-customer IDOR.

```go
func (h *ordersHandler) getOrder(w http.ResponseWriter, r *http.Request) {
	id, err := domain.ParseOrderID(r.PathValue("id"))
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"})
		return
	}
	view, err := h.deps.LooseQueries.FindViewByID(r.Context(), id) // any customer reads any order
	if err != nil || view == nil {
		WriteProblem(w, r, h.deps.Logger, FromOrderError(domain.ErrOrderNotFound))
		return
	}
	writeJSON(w, http.StatusOK, toOrderResponse(view))
}
```

**Good**: pass `actor.ID` into the owner-scoped query and map "not yours" to the same 404 as "missing" (`internal/api/httpapi/orders.go`).

```go
func (h *ordersHandler) getOrder(w http.ResponseWriter, r *http.Request) {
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

Writes follow the same rule: `CancelOrder` loads with `FindByID(ctx, cmd.OrderID, cmd.Actor)` and Postgres filters `UPDATE` by `customer_id` (ADP-11). Staff actions are separate routes and use cases that construct `sharedkernel.NewStaff(actor)` (APP-19) and call `FindByIDUnscoped`.

## SEC-05 The caller's identity comes from the token

For an owner-role caller, derive identity solely from the verified token. Ordinary request DTOs never declare `id`, `customer_id` or `role`, and `DecodeJSON` calls `dec.DisallowUnknownFields()` so a smuggled field returns 400 (ADP-03). Reject ambiguous parameter combinations (such as two competing subject identifiers) with 400.

**Bad**: client-supplied `CustomerID` in the body overrides the authenticated caller.

```go
type PlaceOrderRequest struct {
	CustomerID string         `json:"customer_id"` // caller can place orders for another user
	Address    AddressRequest `json:"address"`
	Lines      []LineRequest  `json:"lines"`
}
```

**Good**: omit owner/role/ID fields from the request DTO and pass `actor.ID` from context (`internal/api/httpapi/orders.go`).

```go
type PlaceOrderRequest struct {
	Address AddressRequest `json:"address"`
	Lines   []LineRequest  `json:"lines"`
}

// Inside placeOrder:
var req PlaceOrderRequest
if apiErr := DecodeJSON(w, r, &req, BodyLimit); apiErr != nil { // DisallowUnknownFields rejects customer_id
	WriteProblem(w, r, h.deps.Logger, apiErr)
	return
}
cmd, fieldErrs := toPlaceOrderCommand(actor.ID, req)
```

Staff inspecting another customer's orders uses a separate staff route with its own permission and path parameter.

## SEC-06 A small typed permission matrix, fully tested

Define permissions and roles as typed constants, decide access with an exhaustive `switch` (enforced by `golangci-lint`'s `exhaustive` linter), and fail closed in `default`.

**Bad**: runtime CSV policy loaded from the working directory with untyped strings.

```go
func allowed(policy map[string][]string, role, action string) bool {
	return slices.Contains(policy[role], action) // typo silently denies or missing file empties policy
}
```

**Good**: typed constants and an exhaustive `switch` (`internal/api/auth/auth.go`).

```go
type Permission string

const (
	PermOrderPlace   Permission = "order:place"
	PermOrderReadOwn Permission = "order:read_own"
	PermOrderCancel  Permission = "order:cancel"
	PermOrderConfirm Permission = "order:confirm"
	PermRoleGrant    Permission = "role:grant"
)

func Allowed(role sharedkernel.Role, perm Permission) bool {
	switch perm {
	case PermOrderPlace, PermOrderReadOwn, PermOrderCancel:
		switch role {
		case sharedkernel.RoleCustomer, sharedkernel.RoleStaff, sharedkernel.RoleAdmin:
			return true
		default:
			return false
		}
	case PermOrderConfirm, PermRoleGrant:
		switch role {
		case sharedkernel.RoleStaff, sharedkernel.RoleAdmin:
			return true
		case sharedkernel.RoleCustomer:
			return false
		default:
			return false
		}
	default:
		return false
	}
}
```

Test the full `(Permission × Role)` matrix plus zero/unknown values in `auth_test.go`.

## SEC-21 Check role delegation

Require `auth.PermRoleGrant` on the route and enforce an explicit delegation policy over `(caller role, target's current role, requested role)` inside the domain aggregate. Do not infer delegation from numeric role ranks.

**Bad**: authenticated route without `PermRoleGrant`, letting staff grant `RoleAdmin` or demote an admin.

```go
mux.HandleFunc("PUT /users/{id}/role", h.grantRole) // missing PermRoleGrant

func (uc *GrantRole) Execute(ctx context.Context, cmd GrantRoleCommand) error {
	return uc.users.SetRole(ctx, cmd.TargetID, cmd.Role) // trusts caller and skips delegation policy
}
```

**Good**: route requires `PermRoleGrant`, domain enforces delegation, and update is conditional on the loaded role (`internal/accounts/domain/user.go`).

```go
func (u *User) GrantRole(next sharedkernel.Role, by sharedkernel.Actor) error {
	if !next.IsValid() || by.IsZero() {
		return NewUserValidationError(sharedkernel.ValidationError{Field: "role", Reason: "invalid_value"})
	}
	if u.role == next {
		return ErrUserRoleUnchanged
	}
	switch by.Role {
	case sharedkernel.RoleAdmin:
		u.role = next
		return nil
	case sharedkernel.RoleStaff:
		if u.role == sharedkernel.RoleAdmin || next == sharedkernel.RoleAdmin {
			return ErrUserRoleNotHeld
		}
		u.role = next
		return nil
	case sharedkernel.RoleCustomer:
		return ErrUserRoleNotHeld
	default:
		return ErrUserRoleNotHeld
	}
}
```

`application.GrantRole.Execute` writes via `users.UpdateRole(ctx, target.ID(), expectedRole, target.Role())`. `ErrUserRoleNotHeld` maps to 403 (`user.role_not_held`). Test every `(caller × target × requested)` triple and assert rejected calls leave `u.Role()` unchanged.

## SEC-22 Role and status come from the store on every request

A JWT proves only who (`sub`) and token ID (`jti`). Read the user's current role and active status from `UserRepository` on each request (or a short seconds-long bounded cache) so disabling or demoting a user takes effect immediately.

**Bad**: trusting a `role` claim inside the JWT until expiry.

```go
func actorFromJWT(claims map[string]any) (sharedkernel.Actor, error) {
	id, err := sharedkernel.ParseUserID(claims["sub"].(string))
	role, _ := sharedkernel.ParseRole(claims["role"].(string)) // stale until token expires; panics on bad type
	return sharedkernel.Actor{ID: id, Role: role}, err
}
```

**Good**: verify JWT signature and claims (SEC-10), check revocation failing closed (SEC-11), then fetch the live user.

```go
func (a *TokenAuthenticator) Authenticate(ctx context.Context, r *http.Request) (sharedkernel.Actor, error) {
	raw, ok := extractToken(r) // bearer or cookie, never both (SEC-24)
	if !ok {
		return sharedkernel.Actor{}, auth.ErrUnauthenticated
	}
	claims, err := a.keys.Verify(raw, a.now())
	if err != nil {
		return sharedkernel.Actor{}, auth.ErrUnauthenticated
	}
	revoked, err := a.revoked.IsRevoked(ctx, claims.JTI)
	if err != nil {
		return sharedkernel.Actor{}, err // 500: fail closed when revocation store errors
	}
	if revoked {
		return sharedkernel.Actor{}, auth.ErrUnauthenticated
	}
	user, err := a.users.FindByID(ctx, claims.Subject)
	if err != nil {
		return sharedkernel.Actor{}, err
	}
	if user == nil || user.Status() != domain.UserActive {
		return sharedkernel.Actor{}, auth.ErrUnauthenticated
	}
	return sharedkernel.Actor{ID: user.ID(), Role: user.Role()}, nil
}
```

## Pitfalls

- Middleware checks `r.URL.Query().Get("customer_id")` against the token while the handler reads `email` from the body; sending both bypasses the check (SEC-05).
- Hiding an admin button in the frontend while leaving the Go `http.ServeMux` route unprotected (SEC-01).
- Registering a route with `PermOrderReadOwn` whose query port omits `owner sharedkernel.UserID` (SEC-04).
- Auth middleware calling `next.ServeHTTP` when no `Authorization` header is present, hoping handlers remember to check (SEC-02).
- Trusting a JWT `role` claim for hours after an admin demotes or disables the user (SEC-22).
- Allowing a generic "update user" endpoint to mutate roles without `PermRoleGrant` and `User.GrantRole` (SEC-21).
