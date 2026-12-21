package storage_test

import (
	"bytes"
	"errors"
	"testing"

	"example.com/model/internal/api/storage"
	"example.com/model/internal/orders/domain"
)

func TestInvoiceStoreRoundTripAndReadLimit(t *testing.T) {
	store, err := storage.OpenInvoiceStore(t.TempDir())
	if err != nil {
		t.Fatalf("OpenInvoiceStore() err = %v", err)
	}
	defer func() { _ = store.Close() }()

	id := domain.NewInvoiceID()
	payload := []byte("%PDF-1.7 sample invoice")
	if err := store.WriteInvoice(id, payload); err != nil {
		t.Fatalf("WriteInvoice() err = %v", err)
	}
	got, err := store.ReadBounded(id, 1024)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("ReadBounded() = (%q, %v), want %q", got, err, payload)
	}
	if _, err := store.ReadBounded(id, 4); !errors.Is(err, storage.ErrFileTooLarge) {
		t.Errorf("ReadBounded(over limit) err = %v, want ErrFileTooLarge", err)
	}
}
