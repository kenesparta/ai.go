package sharedkernel

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"time"
)

// UUID is a 128-bit universally unique identifier (RFC 9562).
type UUID [16]byte

// NilUUID is the zero UUID.
var NilUUID UUID

// NewUUIDv7 returns a time-ordered UUIDv7 using the current UTC timestamp and crypto/rand.
func NewUUIDv7() UUID {
	var u UUID
	ms := time.Now().UTC().UnixMilli()
	if ms < 0 {
		ms = 0
	}
	// RFC 9562: 48-bit big-endian Unix timestamp in milliseconds.
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(ms))
	copy(u[0:6], ts[2:8])
	_, err := rand.Read(u[6:])
	if err != nil {
		panic("sharedkernel: crypto/rand failed: " + err.Error())
	}
	u[6] = (u[6] & 0x0f) | 0x70
	u[8] = (u[8] & 0x3f) | 0x80
	return u
}

// ParseUUID parses a canonical 36-character hyphenated UUID string.
func ParseUUID(raw string) (UUID, error) {
	if len(raw) != 36 || raw[8] != '-' || raw[13] != '-' || raw[18] != '-' || raw[23] != '-' {
		return NilUUID, ValidationError{Field: "id", Reason: "invalid_uuid"}
	}
	var compact [32]byte
	copy(compact[0:8], raw[0:8])
	copy(compact[8:12], raw[9:13])
	copy(compact[12:16], raw[14:18])
	copy(compact[16:20], raw[19:23])
	copy(compact[20:32], raw[24:36])

	var u UUID
	if _, err := hex.Decode(u[:], compact[:]); err != nil {
		return NilUUID, ValidationError{Field: "id", Reason: "invalid_uuid"}
	}
	return u, nil
}

// IsZero reports whether u is the nil UUID.
func (u UUID) IsZero() bool {
	return u == NilUUID
}

// String formats u in canonical hyphenated lowercase hex.
func (u UUID) String() string {
	var dst [36]byte
	hex.Encode(dst[0:8], u[0:4])
	dst[8] = '-'
	hex.Encode(dst[9:13], u[4:6])
	dst[13] = '-'
	hex.Encode(dst[14:18], u[6:8])
	dst[18] = '-'
	hex.Encode(dst[19:23], u[8:10])
	dst[23] = '-'
	hex.Encode(dst[24:36], u[10:16])
	return string(dst[:])
}

// Compare orders two UUIDs lexicographically.
func (u UUID) Compare(other UUID) int {
	for i := range u {
		if u[i] < other[i] {
			return -1
		}
		if u[i] > other[i] {
			return 1
		}
	}
	return 0
}

// Format implements fmt.Formatter with safe lowercase output.
func (u UUID) Format(f fmt.State, _ rune) {
	_, _ = f.Write([]byte(u.String()))
}
