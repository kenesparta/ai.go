package desktop

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

// ErrorKind maps domain errors into stable IPC categories without HTTP status coupling (DSK-04).
type ErrorKind string

const (
	ErrKindInvalid   ErrorKind = "invalid"
	ErrKindForbidden ErrorKind = "forbidden"
	ErrKindNotFound  ErrorKind = "not_found"
	ErrKindConflict  ErrorKind = "conflict"
	ErrKindInternal  ErrorKind = "internal"
)

// FieldError reports one field validation code to the desktop UI.
type FieldError struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

// CommandError is the single JSON-serializable error envelope for Wails bindings (DSK-04).
type CommandError struct {
	Kind   ErrorKind    `json:"kind"`
	Code   string       `json:"code"`
	Fields []FieldError `json:"fields,omitempty"`
	cause  error
}

// Error implements error without serializing internal causes.
func (e *CommandError) Error() string { return e.Code }

// Unwrap exposes the underlying cause for logging.
func (e *CommandError) Unwrap() error { return e.cause }

// HelpTopic is the closed set of allowed external help destinations (DSK-07, DSK-10).
type HelpTopic string

const (
	HelpTopicOrders  HelpTopic = "orders"
	HelpTopicPrivacy HelpTopic = "privacy"
)

// AddressRequest is the desktop IPC DTO for delivery addresses (DSK-03).
type AddressRequest struct {
	Street     string `json:"street"`
	City       string `json:"city"`
	PostalCode string `json:"postal_code"`
}

// LineRequest is the desktop IPC DTO for requested lines.
type LineRequest struct {
	SKU      string `json:"sku"`
	Quantity int32  `json:"quantity"`
}

// PlaceOrderRequest is the desktop IPC DTO for placing an order.
type PlaceOrderRequest struct {
	Address AddressRequest `json:"address"`
	Lines   []LineRequest  `json:"lines"`
}

// CreatedResponse carries the new order ID.
type CreatedResponse struct {
	ID string `json:"id"`
}

// OrderLineResponse serializes exact minor-unit cents as strings (UI-01).
type OrderLineResponse struct {
	SKU            string `json:"sku"`
	Quantity       int32  `json:"quantity"`
	UnitPriceCents string `json:"unit_price_cents"`
	Currency       string `json:"currency"`
}

// OrderResponse is the desktop IPC response DTO for a single order.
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

// OrderSummaryResponse is the desktop IPC response DTO for paged lists.
type OrderSummaryResponse struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	TotalCents string `json:"total_cents"`
	Currency   string `json:"currency"`
	LineCount  int32  `json:"line_count"`
	PlacedAt   string `json:"placed_at"`
}

// PageResponse carries one page of desktop list items.
type PageResponse[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
}

// ListOrdersRequest holds pagination and filter arguments from the webview.
type ListOrdersRequest struct {
	Status string `json:"status,omitempty"`
	Limit  int32  `json:"limit"`
	Offset int32  `json:"offset"`
}

// ExportProgress reports streaming export progress via Wails events/callbacks (DSK-08).
type ExportProgress struct {
	Written int64 `json:"written"`
	Total   int64 `json:"total"`
}

// ExportResponse summarizes a completed atomic CSV export.
type ExportResponse struct {
	Written int64 `json:"written"`
}

// StateDeps supplies pre-built use cases and session lookup to NewState (DSK-02).
type StateDeps struct {
	Logger       *slog.Logger
	CurrentActor func() sharedkernel.Actor
	PlaceOrder   *application.PlaceOrder
	CancelOrder  *application.CancelOrder
	ConfirmOrder *application.ConfirmOrder
	OrderQueries application.OrderQueries
}

// State holds pre-built use cases and the local authenticated session (DSK-02).
type State struct {
	logger       *slog.Logger
	currentActor func() sharedkernel.Actor
	placeOrder   *application.PlaceOrder
	cancelOrder  *application.CancelOrder
	confirmOrder *application.ConfirmOrder
	orderQueries application.OrderQueries
}

// NewState constructs State once during desktop startup (DSK-02).
func NewState(deps StateDeps) *State {
	return &State{
		logger:       deps.Logger,
		currentActor: deps.CurrentActor,
		placeOrder:   deps.PlaceOrder,
		cancelOrder:  deps.CancelOrder,
		confirmOrder: deps.ConfirmOrder,
		orderQueries: deps.OrderQueries,
	}
}

// MapOrderError maps OrderError exhaustively into CommandError (DSK-04).
func MapOrderError(logger *slog.Logger, err error) *CommandError {
	var oe *domain.OrderError
	if !errors.As(err, &oe) {
		if logger != nil {
			logger.Error("desktop command failed", slog.Any("err", err))
		}
		return &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	switch oe.Kind {
	case domain.OrderErrValidation:
		return &CommandError{
			Kind:   ErrKindInvalid,
			Code:   "validation",
			Fields: []FieldError{{Field: oe.Validation.Field, Reason: oe.Validation.Reason}},
		}
	case domain.OrderErrEmptyOrder, domain.OrderErrTooManyLines,
		domain.OrderErrDuplicateLine, domain.OrderErrUnknownSKU:
		return &CommandError{Kind: ErrKindInvalid, Code: oe.Code()}
	case domain.OrderErrNotFound, domain.OrderErrLineNotFound:
		return &CommandError{Kind: ErrKindNotFound, Code: oe.Code()}
	case domain.OrderErrConflict, domain.OrderErrNotEditable, domain.OrderErrInvalidTransition:
		return &CommandError{Kind: ErrKindConflict, Code: oe.Code()}
	case domain.OrderErrCorrupt, domain.OrderErrInfrastructure:
		if logger != nil {
			logger.Error("desktop command failed", slog.String("code", oe.Code()), slog.Any("err", oe.Unwrap()))
		}
		return &CommandError{Kind: ErrKindInternal, Code: "internal", cause: oe}
	}
	return &CommandError{Kind: ErrKindInternal, Code: "internal", cause: oe}
}

// PlaceOrder validates webview input and executes the PlaceOrder use case with caller from State (DSK-03, DSK-06).
func (s *State) PlaceOrder(ctx context.Context, req PlaceOrderRequest) (CreatedResponse, error) {
	actor := s.currentActor()
	if actor.IsZero() {
		return CreatedResponse{}, &CommandError{Kind: ErrKindForbidden, Code: "auth.forbidden"}
	}
	var fields []FieldError
	street, err := sharedkernel.BoundedText("street", req.Address.Street, domain.MaxStreetRunes)
	if err != nil {
		fields = appendField(fields, err)
	}
	city, err := sharedkernel.BoundedText("city", req.Address.City, domain.MaxCityRunes)
	if err != nil {
		fields = appendField(fields, err)
	}
	postal, err := sharedkernel.BoundedText("postal_code", req.Address.PostalCode, domain.MaxPostalRunes)
	if err != nil {
		fields = appendField(fields, err)
	}
	var addr domain.DeliveryAddress
	if len(fields) == 0 {
		addr, err = domain.NewDeliveryAddress(street, city, postal)
		if err != nil {
			fields = appendField(fields, err)
		}
	}
	if len(req.Lines) > domain.MaxOrderLines {
		fields = append(fields, FieldError{Field: "lines", Reason: "too_many"})
	}
	lines := make([]application.RequestedLine, 0, min(len(req.Lines), domain.MaxOrderLines))
	for i := 0; i < len(req.Lines) && i < domain.MaxOrderLines; i++ {
		sku, skuErr := domain.ParseSKU(req.Lines[i].SKU)
		if skuErr != nil {
			fields = appendField(fields, skuErr)
		}
		qty, qtyErr := domain.NewQuantity(req.Lines[i].Quantity)
		if qtyErr != nil {
			fields = appendField(fields, qtyErr)
		}
		if skuErr == nil && qtyErr == nil {
			lines = append(lines, application.RequestedLine{SKU: sku, Quantity: qty})
		}
	}
	if len(fields) > 0 {
		return CreatedResponse{}, &CommandError{Kind: ErrKindInvalid, Code: "validation", Fields: fields}
	}
	id, err := s.placeOrder.Execute(ctx, application.PlaceOrderCommand{
		Actor:   actor.ID,
		Address: addr,
		Lines:   lines,
	})
	if err != nil {
		return CreatedResponse{}, MapOrderError(s.logger, err)
	}
	return CreatedResponse{ID: id.String()}, nil
}

// GetOrder loads one owner-scoped order for the current desktop session (DSK-03).
func (s *State) GetOrder(ctx context.Context, rawID string) (OrderResponse, error) {
	actor := s.currentActor()
	if actor.IsZero() {
		return OrderResponse{}, &CommandError{Kind: ErrKindForbidden, Code: "auth.forbidden"}
	}
	id, err := domain.ParseOrderID(rawID)
	if err != nil {
		return OrderResponse{}, &CommandError{Kind: ErrKindInvalid, Code: "validation", Fields: []FieldError{{Field: "order_id", Reason: "invalid_format"}}}
	}
	view, err := s.orderQueries.FindView(ctx, id, actor.ID)
	if err != nil {
		return OrderResponse{}, MapOrderError(s.logger, err)
	}
	if view == nil {
		return OrderResponse{}, &CommandError{Kind: ErrKindNotFound, Code: "order.not_found"}
	}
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
		str := view.ShippedAt.UTC().Format(time.RFC3339)
		shippedAt = &str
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
	}, nil
}

// ListOrders returns one bounded page of the current session's orders (DSK-16).
func (s *State) ListOrders(ctx context.Context, req ListOrdersRequest) (PageResponse[OrderSummaryResponse], error) {
	actor := s.currentActor()
	if actor.IsZero() {
		return PageResponse[OrderSummaryResponse]{}, &CommandError{Kind: ErrKindForbidden, Code: "auth.forbidden"}
	}
	pageReq, err := sharedkernel.NewPageRequest(req.Limit, req.Offset)
	if err != nil {
		return PageResponse[OrderSummaryResponse]{}, &CommandError{Kind: ErrKindInvalid, Code: "validation", Fields: appendField(nil, err)}
	}
	var filter application.OrderFilter
	if req.Status != "" {
		st, err := domain.ParseOrderStatus(req.Status)
		if err != nil {
			return PageResponse[OrderSummaryResponse]{}, &CommandError{Kind: ErrKindInvalid, Code: "validation", Fields: appendField(nil, err)}
		}
		filter.Status = &st
	}
	page, err := s.orderQueries.ListForCustomer(ctx, actor.ID, filter, pageReq)
	if err != nil {
		return PageResponse[OrderSummaryResponse]{}, MapOrderError(s.logger, err)
	}
	items := make([]OrderSummaryResponse, len(page.Items))
	for i, item := range page.Items {
		items[i] = OrderSummaryResponse{
			ID:         item.ID.String(),
			Status:     item.Status.String(),
			TotalCents: domain.FormatCents(item.TotalCents),
			Currency:   item.Currency.String(),
			LineCount:  item.LineCount,
			PlacedAt:   item.PlacedAt.UTC().Format(time.RFC3339),
		}
	}
	return PageResponse[OrderSummaryResponse]{Items: items, Total: page.Total}, nil
}

// CancelOrder cancels an order owned by the current desktop session.
func (s *State) CancelOrder(ctx context.Context, rawID string) error {
	actor := s.currentActor()
	if actor.IsZero() {
		return &CommandError{Kind: ErrKindForbidden, Code: "auth.forbidden"}
	}
	id, err := domain.ParseOrderID(rawID)
	if err != nil {
		return &CommandError{Kind: ErrKindInvalid, Code: "validation", Fields: []FieldError{{Field: "order_id", Reason: "invalid_format"}}}
	}
	if err := s.cancelOrder.Execute(ctx, application.CancelOrderCommand{Actor: actor.ID, OrderID: id}); err != nil {
		return MapOrderError(s.logger, err)
	}
	return nil
}

// ConfirmOrder verifies the Staff capability before confirming an order (APP-19, DSK-03).
func (s *State) ConfirmOrder(ctx context.Context, rawID string) error {
	staff, err := sharedkernel.NewStaff(s.currentActor())
	if err != nil {
		return &CommandError{Kind: ErrKindForbidden, Code: "auth.forbidden"}
	}
	id, err := domain.ParseOrderID(rawID)
	if err != nil {
		return &CommandError{Kind: ErrKindInvalid, Code: "validation", Fields: []FieldError{{Field: "order_id", Reason: "invalid_format"}}}
	}
	if err := s.confirmOrder.Execute(ctx, application.ConfirmOrderCommand{Actor: staff, OrderID: id}); err != nil {
		return MapOrderError(s.logger, err)
	}
	return nil
}

// SaveExport writes rows to a private temp sibling (0o600), flushes and atomically replaces destination (DSK-08).
// The destination path must come from a Go-opened OS file dialog, never from webview payload (DSK-07).
func SaveExport(ctx context.Context, destination string, rows []application.OrderSummary, onProgress func(ExportProgress)) (ExportResponse, error) {
	if err := ctx.Err(); err != nil {
		return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	dir := filepath.Dir(destination)
	tmp, err := os.CreateTemp(dir, ".export-*.tmp")
	if err != nil {
		return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}

	bw := bufio.NewWriterSize(tmp, 32*1024)
	if _, err := bw.WriteString("id,status,total_cents,currency,line_count,placed_at\n"); err != nil {
		_ = tmp.Close()
		return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	var lineBuf bytes.Buffer
	lineBuf.Grow(128)
	total := int64(len(rows))
	var written int64
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			_ = tmp.Close()
			return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
		}
		lineBuf.Reset()
		lineBuf.WriteString(row.ID.String())
		lineBuf.WriteByte(',')
		lineBuf.WriteString(row.Status.String())
		lineBuf.WriteByte(',')
		lineBuf.WriteString(strconv.FormatInt(row.TotalCents, 10))
		lineBuf.WriteByte(',')
		lineBuf.WriteString(row.Currency.String())
		lineBuf.WriteByte(',')
		lineBuf.WriteString(strconv.FormatInt(int64(row.LineCount), 10))
		lineBuf.WriteByte(',')
		lineBuf.WriteString(row.PlacedAt.UTC().Format(time.RFC3339))
		lineBuf.WriteByte('\n')
		if _, err := bw.Write(lineBuf.Bytes()); err != nil {
			_ = tmp.Close()
			return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
		}
		written++
		if onProgress != nil {
			onProgress(ExportProgress{Written: written, Total: total})
		}
	}
	if err := bw.Flush(); err != nil {
		_ = tmp.Close()
		return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	if err := tmp.Close(); err != nil {
		return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	if err := ctx.Err(); err != nil {
		return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	if err := os.Rename(tmpPath, destination); err != nil {
		return ExportResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	cleanup = false
	return ExportResponse{Written: written}, nil
}

// HelpURL resolves a closed HelpTopic to a fixed HTTPS URL (DSK-07, DSK-10).
func HelpURL(topic HelpTopic) (string, error) {
	switch topic {
	case HelpTopicOrders:
		return "https://example.com/help/orders", nil
	case HelpTopicPrivacy:
		return "https://example.com/help/privacy", nil
	default:
		return "", &CommandError{Kind: ErrKindInvalid, Code: "validation", Fields: []FieldError{{Field: "topic", Reason: "invalid_value"}}}
	}
}

func appendField(fields []FieldError, err error) []FieldError {
	var ve sharedkernel.ValidationError
	if errors.As(err, &ve) {
		return append(fields, FieldError{Field: ve.Field, Reason: ve.Reason})
	}
	return append(fields, FieldError{Field: "request", Reason: "invalid_value"})
}
