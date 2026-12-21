package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/model/internal/api/auth"
	"example.com/model/internal/api/httpapi"
	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/application/fakes"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

type headerAuth struct {
	actors map[string]sharedkernel.Actor
}

func (a headerAuth) Authenticate(_ context.Context, r *http.Request) (sharedkernel.Actor, error) {
	actor, ok := a.actors[r.Header.Get("X-Test-Actor")]
	if !ok {
		return sharedkernel.Actor{}, auth.ErrUnauthenticated
	}
	return actor, nil
}

func TestAnotherCustomersOrderIs404AndValidationCollectsFields(t *testing.T) {
	owner := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleCustomer}
	other := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleCustomer}

	sku, _ := domain.ParseSKU("BOOK-1")
	price, _ := domain.NewMoney(1200, domain.CurrencyUSD)
	repo := fakes.NewInMemoryOrderRepository()
	cat := fakes.NewInMemoryCatalog(map[domain.SKU]domain.Money{sku: price})

	router := httpapi.NewRouter(httpapi.Dependencies{
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:         headerAuth{actors: map[string]sharedkernel.Actor{"owner": owner, "other": other}},
		PlaceOrder:   application.NewPlaceOrder(repo, cat),
		CancelOrder:  application.NewCancelOrder(repo),
		ConfirmOrder: application.NewConfirmOrder(repo),
		OrderQueries: repo,
	})

	// Multi-field 422 collects all failures (ADP-29).
	badReq := httptest.NewRequest(http.MethodPost, "/orders", bytes.NewBufferString(`{"address":{"street":"","city":"","postal_code":""},"lines":[]}`))
	badReq.Header.Set("Content-Type", "application/json")
	badReq.Header.Set("X-Test-Actor", "owner")
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad POST /orders status = %d, want 422", badRec.Code)
	}
	var prob httpapi.Problem
	if err := json.Unmarshal(badRec.Body.Bytes(), &prob); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if prob.Code != "validation" || len(prob.Fields) < 3 {
		t.Errorf("problem = %+v, want code=validation with >=3 fields", prob)
	}

	// Valid POST /orders returns 201 + Location.
	req := httptest.NewRequest(http.MethodPost, "/orders", bytes.NewBufferString(
		`{"address":{"street":"123 Main St","city":"Lima","postal_code":"15001"},"lines":[{"sku":"BOOK-1","quantity":2}]}`,
	))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-Actor", "owner")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || rec.Header().Get("Location") == "" {
		t.Fatalf("POST /orders status=%d location=%q", rec.Code, rec.Header().Get("Location"))
	}
	var created httpapi.CreatedResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}

	// Another customer gets 404 (ADP-05, SEC-04).
	getReq := httptest.NewRequest(http.MethodGet, "/orders/"+created.ID, nil)
	getReq.Header.Set("X-Test-Actor", "other")
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusNotFound {
		t.Errorf("other customer GET status = %d, want 404", getRec.Code)
	}
}
