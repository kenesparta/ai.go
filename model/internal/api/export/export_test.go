package export_test

import (
	"bytes"
	"io"
	"testing"
	"time"

	"example.com/model/internal/api/export"
	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/domain"
)

func sampleSummary() application.OrderSummary {
	return application.OrderSummary{
		ID:         domain.NewOrderID(),
		Status:     domain.StatusConfirmed,
		TotalCents: 1500,
		Currency:   domain.CurrencyEUR,
		LineCount:  2,
		PlacedAt:   time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC),
	}
}

func TestWriteCSVRowBoundedAllocs(t *testing.T) {
	row := sampleSummary()
	var buf bytes.Buffer
	buf.Grow(128)
	allocs := testing.AllocsPerRun(100, func() {
		export.WriteCSVRow(&buf, row)
	})
	if allocs > 1 {
		t.Errorf("WriteCSVRow allocs/op = %.1f, want <= 1 (PRF-03, PRF-06)", allocs)
	}
}

func BenchmarkExportCSV(b *testing.B) {
	rows := make([]application.OrderSummary, 100)
	for i := range rows {
		rows[i] = sampleSummary()
	}
	seq := func(yield func(application.OrderSummary, error) bool) {
		for _, r := range rows {
			if !yield(r, nil) {
				return
			}
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := export.ExportCSV(seq, io.Discard); err != nil {
			b.Fatalf("ExportCSV() err = %v", err)
		}
	}
}
