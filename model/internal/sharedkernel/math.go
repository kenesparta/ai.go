package sharedkernel

import (
	"errors"
	"math"
)

// ErrOverflow indicates signed integer arithmetic exceeded int64 bounds.
var ErrOverflow = errors.New("integer overflow")

// CheckedAddInt64 returns a + b or ErrOverflow if the sum overflows int64.
func CheckedAddInt64(a, b int64) (int64, error) {
	if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
		return 0, ErrOverflow
	}
	return a + b, nil
}

// CheckedSubInt64 returns a - b or ErrOverflow if the difference overflows int64.
func CheckedSubInt64(a, b int64) (int64, error) {
	if (b < 0 && a > math.MaxInt64+b) || (b > 0 && a < math.MinInt64+b) {
		return 0, ErrOverflow
	}
	return a - b, nil
}

// CheckedMulInt64 returns a * b or ErrOverflow if the product overflows int64.
func CheckedMulInt64(a, b int64) (int64, error) {
	if a == 0 || b == 0 {
		return 0, nil
	}
	if a == math.MinInt64 && b == -1 || b == math.MinInt64 && a == -1 {
		return 0, ErrOverflow
	}
	product := a * b
	if product/a != b {
		return 0, ErrOverflow
	}
	return product, nil
}
