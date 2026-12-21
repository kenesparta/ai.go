package manifest

import (
	"bufio"
	"crypto/subtle"
	"errors"
	"io"
	"strings"

	"example.com/model/internal/orders/domain"
)

const (
	MaxIDs       = 1000
	MaxLineBytes = 128
	MaxReadBytes = MaxIDs * MaxLineBytes
)

var (
	ErrTooManyRecords = errors.New("manifest exceeds maximum record count")
	ErrRecordTooLong  = errors.New("manifest line exceeds maximum byte length")
	ErrManifestLimit  = errors.New("manifest exceeds maximum byte size")
)

// CarrierKeyMatches compares carrier upload keys in constant time (VUL-37).
func CarrierKeyMatches(provided, expected []byte) bool {
	if len(expected) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare(provided, expected) == 1
}

// ReadManifest streams order IDs with independent caps on bytes, line length and physical records (PRF-05, VUL-38).
func ReadManifest(r io.Reader) ([]domain.OrderID, error) {
	limited := &io.LimitedReader{R: r, N: MaxReadBytes + 1}
	scanner := bufio.NewScanner(limited)
	scanner.Buffer(make([]byte, 0, MaxLineBytes), MaxLineBytes)

	seen := make(map[domain.OrderID]struct{})
	var ids []domain.OrderID
	records := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		records++
		if records > MaxIDs {
			return nil, ErrTooManyRecords
		}
		id, err := domain.ParseOrderID(line)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return nil, ErrRecordTooLong
		}
		return nil, err
	}
	if limited.N == 0 {
		return nil, ErrManifestLimit
	}
	return ids, nil
}

// OrdersToShip returns IDs from manifest that are not already in shipped (PRF-10: map membership).
func OrdersToShip(manifestIDs []domain.OrderID, shipped map[domain.OrderID]struct{}) []domain.OrderID {
	pending := make([]domain.OrderID, 0, len(manifestIDs))
	for _, id := range manifestIDs {
		if _, done := shipped[id]; !done {
			pending = append(pending, id)
		}
	}
	return pending
}
