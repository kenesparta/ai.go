package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"example.com/model/internal/api/auth"
	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

type actorContextKey struct{}

// ActorFromContext extracts the authenticated Actor installed by authentication middleware.
func ActorFromContext(ctx context.Context) (sharedkernel.Actor, bool) {
	a, ok := ctx.Value(actorContextKey{}).(sharedkernel.Actor)
	return a, ok && !a.IsZero()
}

// WithActor attaches an authenticated Actor to ctx.
func WithActor(ctx context.Context, actor sharedkernel.Actor) context.Context {
	return context.WithValue(ctx, actorContextKey{}, actor)
}

// AddressRequest is the HTTP DTO for delivery addresses (ADP-02).
type AddressRequest struct {
	Street     string `json:"street"`
	City       string `json:"city"`
	PostalCode string `json:"postal_code"`
}

// LineRequest is the HTTP DTO for requested order lines; unit prices are never accepted from clients.
type LineRequest struct {
	SKU      string `json:"sku"`
	Quantity int32  `json:"quantity"`
}

// PlaceOrderRequest is the HTTP request DTO for POST /orders (ADP-02, ADP-03).
type PlaceOrderRequest struct {
	Address AddressRequest `json:"address"`
	Lines   []LineRequest  `json:"lines"`
}

// CreatedResponse returns the ID of a newly created resource alongside Location (ADP-07).
type CreatedResponse struct {
	ID string `json:"id"`
}

// OrderLineResponse serializes exact minor-unit cents as strings for safe JS precision (UI-01).
type OrderLineResponse struct {
	SKU            string `json:"sku"`
	Quantity       int32  `json:"quantity"`
	UnitPriceCents string `json:"unit_price_cents"`
	Currency       string `json:"currency"`
}

// OrderResponse is the HTTP response DTO for GET /orders/{id} (ADP-02).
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

// OrderSummaryResponse is the HTTP response DTO for list pages.
type OrderSummaryResponse struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	TotalCents string `json:"total_cents"`
	Currency   string `json:"currency"`
	LineCount  int32  `json:"line_count"`
	PlacedAt   string `json:"placed_at"`
}

// PageResponse wraps paginated list DTOs.
type PageResponse[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
}

// Authenticator resolves the live Actor (role and active status) for a request (SEC-22).
type Authenticator interface {
	Authenticate(ctx context.Context, r *http.Request) (sharedkernel.Actor, error)
}

// Dependencies wires pre-built use cases, queries and auth into the router (ADP-22).
type Dependencies struct {
	Logger       *slog.Logger
	Auth         Authenticator
	PlaceOrder   *application.PlaceOrder
	CancelOrder  *application.CancelOrder
	ConfirmOrder *application.ConfirmOrder
	OrderQueries application.OrderQueries
}

// NewRouter registers public and protected routes explicitly on a dedicated http.ServeMux (ADP-08, SEC-01, SEC-03).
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

type ordersHandler struct {
	deps Dependencies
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

func (h *ordersHandler) placeOrder(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorFromContext(r.Context())
	if !ok {
		WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrUnauthenticated))
		return
	}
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
	id, err := h.deps.PlaceOrder.Execute(r.Context(), cmd)
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, FromOrderError(err))
		return
	}
	w.Header().Set("Location", "/orders/"+id.String())
	writeJSON(w, http.StatusCreated, CreatedResponse{ID: id.String()})
}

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

func (h *ordersHandler) listOrders(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorFromContext(r.Context())
	if !ok {
		WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrUnauthenticated))
		return
	}
	limit, err := parseOptionalInt32(r.URL.Query().Get("limit"))
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"})
		return
	}
	offset, err := parseOptionalInt32(r.URL.Query().Get("offset"))
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"})
		return
	}
	pageReq, err := sharedkernel.NewPageRequest(limit, offset)
	if err != nil {
		var ve sharedkernel.ValidationError
		if errors.As(err, &ve) {
			WriteProblem(w, r, h.deps.Logger, ValidationAPIError([]sharedkernel.ValidationError{ve}))
			return
		}
		WriteProblem(w, r, h.deps.Logger, FromOrderError(err))
		return
	}
	var filter application.OrderFilter
	if rawStatus := strings.TrimSpace(r.URL.Query().Get("status")); rawStatus != "" {
		st, err := domain.ParseOrderStatus(rawStatus)
		if err != nil {
			var ve sharedkernel.ValidationError
			if errors.As(err, &ve) {
				WriteProblem(w, r, h.deps.Logger, ValidationAPIError([]sharedkernel.ValidationError{ve}))
				return
			}
		}
		filter.Status = &st
	}
	page, err := h.deps.OrderQueries.ListForCustomer(r.Context(), actor.ID, filter, pageReq)
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, FromOrderError(err))
		return
	}
	items := make([]OrderSummaryResponse, len(page.Items))
	for i, s := range page.Items {
		items[i] = OrderSummaryResponse{
			ID:         s.ID.String(),
			Status:     s.Status.String(),
			TotalCents: domain.FormatCents(s.TotalCents),
			Currency:   s.Currency.String(),
			LineCount:  s.LineCount,
			PlacedAt:   s.PlacedAt.UTC().Format(time.RFC3339),
		}
	}
	writeJSON(w, http.StatusOK, PageResponse[OrderSummaryResponse]{Items: items, Total: page.Total})
}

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

func (h *ordersHandler) confirmOrder(w http.ResponseWriter, r *http.Request) {
	actor, ok := ActorFromContext(r.Context())
	if !ok {
		WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrUnauthenticated))
		return
	}
	staff, err := sharedkernel.NewStaff(actor)
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, AuthError(auth.ErrForbidden))
		return
	}
	id, err := domain.ParseOrderID(r.PathValue("id"))
	if err != nil {
		WriteProblem(w, r, h.deps.Logger, &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"})
		return
	}
	if err := h.deps.ConfirmOrder.Execute(r.Context(), application.ConfirmOrderCommand{Actor: staff, OrderID: id}); err != nil {
		WriteProblem(w, r, h.deps.Logger, FromOrderError(err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// toPlaceOrderCommand validates every field and collects all ValidationErrors (ADP-29).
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
		item := req.Lines[i]
		sku, skuErr := domain.ParseSKU(item.SKU)
		if skuErr != nil {
			errs = appendValidation(errs, skuErr)
		}
		qty, qtyErr := domain.NewQuantity(item.Quantity)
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

func appendValidation(errs []sharedkernel.ValidationError, err error) []sharedkernel.ValidationError {
	var ve sharedkernel.ValidationError
	if errors.As(err, &ve) {
		return append(errs, ve)
	}
	return append(errs, sharedkernel.ValidationError{Field: "request", Reason: "invalid_value"})
}

func parseOptionalInt32(raw string) (int32, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, err
	}
	return int32(n), nil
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
		ID:         view.ID.String(),
		Status:     view.Status.String(),
		Street:     view.Street,
		City:       view.City,
		PostalCode: view.PostalCode,
		TotalCents: domain.FormatCents(view.TotalCents),
		Currency:   view.Currency.String(),
		Lines:      lines,
		PlacedAt:   view.PlacedAt.UTC().Format(time.RFC3339),
		ShippedAt:  shippedAt,
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
