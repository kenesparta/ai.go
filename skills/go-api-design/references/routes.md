# Orders over HTTP

- [Boundary](#api-01-choose-by-caller)
- [Maturity](#api-02-choose-the-http-surface)
- [Route catalog and test](#api-03-share-one-catalog)
- [Intents](#api-04-model-the-intent)
- [Representations](#api-05-size-the-representation)

## API-01 Choose by caller

**Bad** — The dashboard performs a separate `GET` for each line and account. A generated RPC request doubles as the aggregate.

**Good** — Write one decision for each boundary, including its failure mode.

| Caller | Contract | What the Go app owns |
|---|---|---|
| Customer managing orders | Resource HTTP | Convert `PlaceOrderRequest` to `PlaceOrderCommand` and project `OrderView` to `OrderResponse` |
| Internal service reserving stock | Typed RPC if both sides coordinate schema changes | Translate transport errors and cancellation into the caller's port contract |
| Dashboard | A bounded summary projection, a query language only if field combinations demand it | Compose read models in the app, respecting scope and independent snapshot times |
| Shipment subscriber | Server-sent events for connected clients or signed webhooks for durable integration | Specify replay position, duplicate delivery, retention and resync |

Keep the choice of allowed actions, field selection and pagination inputs testable with ordinary Go values. Keep generated RPC stubs, HTTP headers and JSON tags in adapters. No new package is needed for one small contract.

## API-02 Choose the HTTP surface

**Bad** — Call `POST /action` with an operation name, return a boolean in every 200 and call it a resource API.

**Good** — Identify the change clients actually need.

| Richardson level | Order example |
|---|---|
| 0 | One RPC endpoint dispatches all operations |
| 1 | Separate order addresses, still one operation tunnel per resource |
| 2 | `GET /orders/{id}`, `POST /orders`, 201 with Location, 409 for a state conflict, stable problem codes |
| 3 | A placed order advertises actions valid for this caller, a page advertises the next page when one exists |

Start at Level 2 for resource HTTP. Keep a deliberately RPC-shaped API separate. Use Level 3 when clients should discover the next step at runtime.

## API-03 Share one catalog

**Bad** — Registration, OpenAPI and the create response independently format the same path. Testing only that Location is nonempty lets a dead URL ship.

**Good** — Use these entries in the app's catalog. Register the read pattern with the permission wrapper and use the typed expansion for Location and links. The UUID spelling is safe in one segment. For other values escape individual segments and encode query parameters with `url.Values`.

```go
const (
	ordersPath   = "/orders"
	orderPath    = ordersPath + "/{id}"
	orderPattern = "GET " + orderPath
)

func orderURL(id domain.OrderID) (string, error) {
	if id.IsZero() {
		return "", sharedkernel.ValidationError{Field: "order_id", Reason: "required"}
	}
	return strings.Replace(orderPath, "{id}", id.String(), 1), nil
}

// Test fixture in httpapi_test
func orderRouter(t *testing.T, actor sharedkernel.Actor) http.Handler {
	t.Helper()
	repo := fakes.NewInMemoryOrderRepository()
	sku, err := domain.ParseSKU("BOOK-1")
	if err != nil {
		t.Fatal(err)
	}
	price, err := domain.NewMoney(1200, domain.CurrencyUSD)
	if err != nil {
		t.Fatal(err)
	}
	catalog := fakes.NewInMemoryCatalog(map[domain.SKU]domain.Money{sku: price})
	return httpapi.NewRouter(httpapi.Dependencies{
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:         headerAuth{actors: map[string]sharedkernel.Actor{"owner": actor}},
		PlaceOrder:   application.NewPlaceOrder(repo, catalog),
		OrderQueries: repo,
	})
}
```

This contract test runs in `httpapi_test` with the model's `headerAuth` test double. It follows the actual Location through `NewRouter` and checks which pattern matched. Test doubles that accept headers stay in test files.

```go
func TestCreatedOrderLocation(t *testing.T) {
	actor := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleCustomer}
	router := orderRouter(t, actor)
	body := `{"address":{"street":"123 Main St","city":"Lima","postal_code":"15001"},"lines":[{"sku":"BOOK-1","quantity":2}]}`
	post := httptest.NewRequest(http.MethodPost, ordersPath, bytes.NewBufferString(body))
	post.Header.Set("Content-Type", "application/json")
	post.Header.Set("X-Test-Actor", "owner")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, post)
	var created httpapi.CreatedResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != 201 {
		t.Fatalf("POST = %d, %v, want 201 with JSON", rec.Code, err)
	}
	id, err := domain.ParseOrderID(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	want, err := orderURL(id)
	got := rec.Header().Get("Location")
	if err != nil || got != want {
		t.Fatalf("Location = %q, want %q, err = %v", got, want, err)
	}
	get := httptest.NewRequest(http.MethodGet, got, nil)
	get.Header.Set("X-Test-Actor", "owner")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, get)
	if rec.Code != 200 || get.Pattern != orderPattern {
		t.Errorf("GET = %d %q, want 200 %q", rec.Code, get.Pattern, orderPattern)
	}
}
```

## API-04 Model the intent

**Bad** — A customer writes `status=confirmed` through a general update endpoint.

**Good** — On a new surface, use `POST /orders/{id}/cancellation` for the owner and `POST /orders/{id}/confirmation` for staff. Translate these into `CancelOrderCommand` and `ConfirmOrderCommand`. Distinguish a newly created resource (201 with Location) from a completed transition with no body (204). The existing Go model serves `/cancel` and `/confirm` suffixes. Keep those names until a migration is agreed.

## API-05 Size the representation

**Bad** — Each list item includes the entire customer account and delivery address. Reading an order needs one round trip per line.

**Good** — List `OrderSummaryResponse` values including line count and total. Include the lines and delivery snapshot in the owner's `OrderResponse`. Refer to an independent resource only by an authorized public ID and an optional reachable link. Keep minor units exact as decimal strings and timestamps in UTC.
