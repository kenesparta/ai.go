package main

import (
	"context"
	"strings"
	"testing"
)

func TestBaseThatLooksLikeOptionIsRejected(t *testing.T) {
	_, err := checkAppliedMigrations(context.Background(), ".", "--output=/tmp/pwned")
	if err == nil {
		t.Fatal("expected option-like --base ref to fail (VUL-35)")
	}
	if !strings.Contains(err.Error(), "invalid base revision") {
		t.Errorf("err = %v, want invalid base revision", err)
	}
}
