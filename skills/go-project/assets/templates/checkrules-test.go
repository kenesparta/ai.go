package main

import (
	"context"
	"go/parser"
	"go/token"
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

func TestCoreImports(t *testing.T) {
	const module = "example.com/shop"
	for _, tc := range []struct {
		from, target, want string
	}{
		{"internal/orders/application", "example.com/shop/internal/orders/domain", ""},
		{"internal/orders/application/fakes", "example.com/shop/internal/orders/application", ""},
		{"internal/orders/domain", "example.com/shop/internal/sharedkernel", ""},
		{"internal/orders/domain", "example.com/shop/internal/orders/application", "DOM-01"},
		{"internal/orders/domain", "example.com/shop/internal/accounts/domain", "DOM-24"},
		{"internal/sales/orders/application", "example.com/shop/internal/other/orders/domain", "DOM-24"},
		{"internal/sales/orders/application", "github.com/jackc/pgx/v5/pgxpool", "PRJ-06"},
		{"internal/orders/application", "net/http/httptest", "PRJ-06"},
		{"internal/orders/domain", "database/sql/driver", "DOM-01"},
		{"internal/sharedkernel", "example.com/shop/internal/api", "HEX-01"},
		{"internal/sharedkernel", "example.com/shop/internal/accounts/domain", "HEX-01"},
		{"internal/orders/application", "example.com/shop/internal/bridge", "HEX-01"},
		{"internal/orders/application", "example.com/shop/internal/orders/domainextra", "HEX-01"},
		{"internal/orders/application", "example.com/shop/internal/api/pgstore", "DOM-01"},
		{"internal/api", "example.com/shop/internal/worker/consumer", "ARC-04"},
		{"internal/api", "github.com/jackc/pgx/v5/pgxpool", ""},
		{"internal/api", "example.com/shop/internal/orders/application", ""},
	} {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "edge.go", "package p\nimport `"+tc.target+"`", parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		got := checkImports(fset, file, tc.from+"/edge.go", module)
		if tc.want == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].Rule != tc.want {
			t.Errorf("%s imports %s: got %v, want %q", tc.from, tc.target, got, tc.want)
		}
	}
}

func TestWorkflowDocs(t *testing.T) {
	for _, file := range []string{".github/pull_request_template.md", "docs/plans/FR-0001-orders/spec.md", "docs/plans/FR-0001-orders/plan.md"} {
		if !allowedMarkdown(file) {
			t.Errorf("expected %s to be allowed", file)
		}
	}
	if allowedMarkdown(".github/notes.md") {
		t.Error("unrelated GitHub markdown passed the allowlist")
	}
}
