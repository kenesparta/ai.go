package manifest_test

import (
	"errors"
	"strings"
	"testing"

	"example.com/model/internal/api/manifest"
	"example.com/model/internal/orders/domain"
)

func TestCarrierKeyMatchesConstantTime(t *testing.T) {
	key := []byte("carrier-secret-32-bytes-minimum!")
	if !manifest.CarrierKeyMatches([]byte("carrier-secret-32-bytes-minimum!"), key) {
		t.Error("matching key rejected")
	}
	if manifest.CarrierKeyMatches([]byte("wrong"), key) {
		t.Error("mismatched key accepted")
	}
	if manifest.CarrierKeyMatches(nil, nil) {
		t.Error("empty key accepted")
	}
}

func TestReadManifestBoundsPhysicalRecordsEvenWhenDuplicated(t *testing.T) {
	id := domain.NewOrderID().String()
	var b strings.Builder
	for range manifest.MaxIDs + 1 {
		b.WriteString(id)
		b.WriteByte('\n')
	}
	if _, err := manifest.ReadManifest(strings.NewReader(b.String())); !errors.Is(err, manifest.ErrTooManyRecords) {
		t.Errorf("ReadManifest(MaxIDs+1 duplicates) err = %v, want ErrTooManyRecords", err)
	}
}
