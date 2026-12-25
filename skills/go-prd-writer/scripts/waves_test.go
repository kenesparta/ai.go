package main

import (
	"strings"
	"testing"
)

const examplePRD = `# Spec 0001 — Orders
### 6.1 Summary

| Feature | Capability | Source stories |
|---|---|---|
| FR-0001 | Place | US-0001 |
| FR-0002 | Confirm | US-0002 |
| FR-0003 | Staff | US-0003 |
| FR-0005 | Ship | US-0005 |
| FR-0006 | Cancel | US-0006 |

## 8. Dependency graph

| Order | Feature | Priority | Dependencies |
|---|---|---|---|
| 1 | FR-0006 | 1 | FR-0001 |
| 2 | FR-0005 | 1 | FR-0003, FR-0002 |
| 3 | FR-0002 | 1 | FR-0001 |
| 4 | FR-0001 | 2 | None |
| 5 | FR-0003 | 1 | None |
`

func TestSchedule(t *testing.T) {
	const want = `Dependency order — FR-0001, FR-0002, FR-0003, FR-0005, FR-0006
- Wave 1 — FR-0003, FR-0001
- Wave 2 — FR-0002, FR-0006
- Wave 3 — FR-0005
`
	got, err := schedule(strings.NewReader(examplePRD))
	if err != nil || got != want {
		t.Fatalf("schedule() = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestRejectInvalidGraph(t *testing.T) {
	for _, tc := range []struct{ name, old, replacement, problem string }{
		{"cycle", "2 | None", "2 | FR-0002", "dependency cycle blocks"},
		{"missing prerequisite", "FR-0003, FR-0002", "FR-0003, FR-0004", "depends on unknown feature FR-0004"},
		{"self edge", "2 | None", "2 | FR-0001", "invalid or repeated dependency"},
		{"duplicate edge", "FR-0003, FR-0002", "FR-0003, FR-0003", "invalid or repeated dependency"},
		{"orphan summary", "5 | FR-0003", "5 | FR-0004", "FR-0003 is missing its dependency row"},
		{"orphan dependency", "| FR-0003 | Staff | US-0003 |\n", "", "FR-0003 is missing from the feature summary"},
		{"duplicate summary", "FR-0003 | Staff", "FR-0001 | Staff", "duplicate summary"},
		{"duplicate dependency", "5 | FR-0003", "5 | FR-0001", "duplicate dependency row"},
		{"invalid priority", "2 | None", "5 | None", "needs priority"},
		{"invalid table", "Order | Feature", "Other | Feature", "populated summary and dependency tables"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := strings.Replace(examplePRD, tc.old, tc.replacement, 1)
			got, err := schedule(strings.NewReader(doc))
			if got != "" || err == nil || !strings.Contains(err.Error(), tc.problem) {
				t.Fatalf("schedule() = (%q, %v), want empty output and %q", got, err, tc.problem)
			}
		})
	}
}
