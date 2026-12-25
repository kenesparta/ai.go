#!/usr/bin/env bash
# Verifies that published Go skill examples stay in sync with model/ and compile + pass tests.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd -P)"
export GOCACHE="${GOCACHE:-/tmp/gocache}"

python3 - "$ROOT" <<'PY'
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

root = Path(sys.argv[1])
model = root / "model"
skills = root / "skills"

def snippet(path, marker, lang="go"):
    skill, topic = path.split("/")
    src = (skills / f"go-{skill}" / "references" / f"{topic}.md").read_text(encoding="utf-8")
    blocks = re.findall(rf"^```{lang}\n(.*?)^```$", src, re.M | re.S)
    matches = [b for b in blocks if marker in b]
    if len(matches) != 1:
        raise SystemExit(f"{path}: expected one {lang} block containing {marker!r}, found {len(matches)}")
    return matches[0]

def norm(s):
    return " ".join(s.split())

# 1. Verify published excerpts stay in sync with model/ implementations.
for topic, marker, rel in [
    ("performance/layout-and-growth", "func cloneView(", "internal/api/cache/cache.go"),
    ("performance/io", "func ExportCSV(", "internal/api/export/export.go"),
    ("performance/io", "func ReadManifest(", "internal/api/manifest/manifest.go"),
    ("adapters/errors", "func FromOrderError(", "internal/api/httpapi/problem.go"),
    ("domain/ledger", "func Balance(", "internal/inventory/domain/stock.go"),
    ("desktop/commands", "func HelpURL(", "internal/desktop/commands.go"),
    ("desktop/commands", "start of SaveExport", "internal/desktop/commands.go"),
    ("desktop/commands", "end of SaveExport", "internal/desktop/commands.go"),
    ("vuln-code/classes", "func CarrierKeyMatches(", "internal/api/manifest/manifest.go"),
]:
    ex = norm(snippet(topic, marker))
    impl = norm((model / rel).read_text(encoding="utf-8"))
    if ex not in impl:
        # Strip leading file-path comment line if present in skill example
        lines = [ln for ln in snippet(topic, marker).splitlines() if not ln.strip().startswith("// internal/")]
        if norm("\n".join(lines)) not in impl:
            raise SystemExit(f"{topic}: refresh {marker!r} from model/{rel}")

# 2. Extract standalone Good Go examples and compile + test them inside a temp copy of model/.
bp_types_export = snippet("best-practices/types", "func ExportFilename(format ExportFormat")
bp_types_ship = snippet("best-practices/types", "func FindLine(o *domain.Order")
dsk_origin = snippet("desktop/security", "func IsAllowedOrigin(")
dsk_test = snippet("desktop/commands", "func TestCustomerCannotConfirmAndExportPreservesPreviousFile(")
vuln_reduce_test = snippet("vuln-scope-reduction/reduction", "func TestBodyOverLimitIs413(")

with tempfile.TemporaryDirectory(prefix="go-skill-examples-") as tmp:
    work = Path(tmp) / "model"
    shutil.copytree(model, work)

    ex_dir = work / "internal" / "skillexamples"
    ex_dir.mkdir(parents=True)
    (ex_dir / "examples.go").write_text(
        """package skillexamples

import (
	"net/url"
	"strings"
	"time"

	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

""" + bp_types_export + "\n" + bp_types_ship + "\n" + dsk_origin,
        encoding="utf-8",
    )
    (ex_dir / "examples_test.go").write_text(
        """package skillexamples

import (
	"testing"
	"time"

	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

func TestExportFilenameAndFindLineAndOrigin(t *testing.T) {
	got, err := ExportFilename(FormatCSV, CompressionGzip)
	if err != nil || got != "orders.csv.gz" {
		t.Fatalf("ExportFilename() = (%q, %v), want orders.csv.gz", got, err)
	}
	sku, _ := domain.ParseSKU("BOOK-1")
	qty, _ := domain.NewQuantity(1)
	price, _ := domain.NewMoney(500, domain.CurrencyEUR)
	addr, _ := domain.NewDeliveryAddress("1 Main St", "Lima", "15001")
	line, _ := domain.NewOrderLine(sku, qty, price)
	o, err := domain.PlaceOrder(domain.NewOrderID(), sharedkernel.NewUserID(), addr, []domain.OrderLine{line}, time.Now().UTC())
	if err != nil {
		t.Fatalf("PlaceOrder() err = %v", err)
	}
	found, ok := FindLine(o, sku)
	if !ok || found.SKU() != sku {
		t.Fatalf("FindLine() = (%v, %v), want found", found, ok)
	}
	if !IsAllowedOrigin("wails://wails.localhost", false) {
		t.Error("bundled wails origin rejected")
	}
	if IsAllowedOrigin("http://localhost:5173", false) {
		t.Error("dev origin accepted in production mode")
	}
	if !IsAllowedOrigin("http://localhost:5173", true) {
		t.Error("dev origin rejected in dev mode")
	}
	if IsAllowedOrigin("http://localhost:5173.evil.test", true) {
		t.Error("lookalike evil origin accepted")
	}
}
""",
        encoding="utf-8",
    )

    (work / "internal" / "desktop" / "skill_example_test.go").write_text(
        """package desktop_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"example.com/model/internal/desktop"
	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/application/fakes"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

""" + dsk_test,
        encoding="utf-8",
    )

    (work / "internal" / "api" / "httpapi" / "skill_example_test.go").write_text(
        """package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/model/internal/api/httpapi"
	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/application/fakes"
	"example.com/model/internal/sharedkernel"
)

""" + vuln_reduce_test,
        encoding="utf-8",
    )

    (work / "internal" / "api" / "httpapi" / "contract_example_test.go").write_text(
        """package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/model/internal/api/httpapi"
	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/application/fakes"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

""" + snippet("api-design/routes", "func orderURL(") + "\n" + snippet("api-design/routes", "func TestCreatedOrderLocation("),
        encoding="utf-8",
    )

    # Authenticate original carrier bytes before parsing order IDs.
    (ex_dir / "webhook_test.go").write_text(
        r"""package skillexamples

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/model/internal/api/auth"
	"example.com/model/internal/api/manifest"
	"example.com/model/internal/orders/domain"
)

""" + snippet("security/data-and-events", "func verifiedManifest(") + r"""
func TestVerifiedManifest(t *testing.T) {
	key := bytes.Repeat([]byte{7}, sha256.Size)
	id, err := domain.ParseOrderID("019040cd-8be5-7bee-aed1-af12124c962f")
	if err != nil {
		t.Fatal(err)
	}
	body := id.String() + "\n"
	mac := hmac.New(sha256.New, key)
	if _, err := mac.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	tag := hex.EncodeToString(mac.Sum(nil))
	verify := func(body string, values ...string) ([]domain.OrderID, error) {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		for _, value := range values {
			r.Header.Add("X-Carrier-MAC", value)
		}
		return verifiedManifest(httptest.NewRecorder(), r, key)
	}
	ids, err := verify(body, tag)
	if err != nil || len(ids) != 1 || ids[0] != id {
		t.Fatalf("verifiedManifest = (%v, %v), want ([%v], nil)", ids, err, id)
	}
	for _, tc := range []struct {
		body   string
		values []string
	}{
		{body + "\n", []string{tag}},
		{body, nil},
		{body, []string{tag, tag}},
		{body, []string{strings.Repeat("x", len(tag))}},
	} {
		if ids, err := verify(tc.body, tc.values...); !errors.Is(err, auth.ErrUnauthenticated) || ids != nil {
			t.Errorf("verifiedManifest = (%v, %v), want (nil, unauthenticated)", ids, err)
		}
	}
	var tooLarge *http.MaxBytesError
	if _, err := verify(strings.Repeat("x", manifest.MaxReadBytes+1), tag); !errors.As(err, &tooLarge) {
		t.Errorf("oversized manifest error = %v, want MaxBytesError", err)
	}
}
""",
        encoding="utf-8",
    )

    (ex_dir / "quantities_test.go").write_text(
        """package skillexamples

import (
	"testing"

	inventory "example.com/model/internal/inventory/domain"
	orders "example.com/model/internal/orders/domain"
)

""" + snippet("ddd/context-map", "func TestQuantityBoundary("),
        encoding="utf-8",
    )
    (ex_dir / "boundaries_test.go").write_text(
        """package skillexamples

import (
	"errors"
	"slices"
	"testing"
	"time"

	"example.com/model/internal/api/auth"
	"example.com/model/internal/api/cache"
	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/application/fakes"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

""" + "\n".join([
            snippet("api-design/links", "func ownerActions("),
            snippet("hexagonal/slice", "func wired("),
            snippet("hexagonal/slice", "func checkStaleWriter("),
            snippet("design-patterns/construction", "func placementAt("),
            snippet("design-patterns/behavior", "func quote("),
            snippet("design-patterns/composition", "func checkScopedCache("),
        ]) + """
func TestOrderBoundaries(t *testing.T) {
	ctx := t.Context()
	now := time.Unix(1000, 0).UTC()
	repo := fakes.NewInMemoryOrderRepository()
	sku, _ := domain.ParseSKU("BOOK-1")
	qty, _ := domain.NewQuantity(1)
	unit, _ := domain.NewMoney(501, domain.CurrencyEUR)
	addr, _ := domain.NewDeliveryAddress("1 Main St", "Lima", "15001")
	catalog := fakes.NewInMemoryCatalog(map[domain.SKU]domain.Money{sku: unit})
	owner := sharedkernel.NewUserID()
	id, err := placementAt(repo, catalog, now).Execute(ctx, application.PlaceOrderCommand{
		Actor: owner, Address: addr, Lines: []application.RequestedLine{{SKU: sku, Quantity: qty}},
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := repo.FindByID(ctx, id, owner)
	if err != nil || loaded == nil || !loaded.Order.PlacedAt().Equal(now) {
		t.Fatalf("load placed order = (%v, %v), want order at %v", loaded, err, now)
	}
	o := loaded.Order
	checkScopedCache(t, o, sharedkernel.NewUserID())
	actor := sharedkernel.Actor{ID: owner, Role: sharedkernel.RoleCustomer}
	detail := &application.OrderView{ID: id, CustomerID: owner, Status: domain.StatusPlaced}
	if got := ownerActions(actor, detail); !slices.Equal(got, []auth.Permission{auth.PermOrderCancel}) {
		t.Errorf("customer actions = %v, want cancel", got)
	}
	actor.Role = sharedkernel.RoleStaff
	if got := ownerActions(actor, detail); !slices.Equal(got, []auth.Permission{auth.PermOrderCancel, auth.PermOrderConfirm}) {
		t.Errorf("staff actions = %v, want cancel and confirm", got)
	}
	actor.ID = sharedkernel.NewUserID()
	if got := ownerActions(actor, detail); len(got) != 0 {
		t.Errorf("actions for another owner = %v, want none", got)
	}
	checkStaleWriter(t, repo, o)
	events := repo.RecordedEvents()
	if len(events) != 2 {
		t.Fatalf("events = %v, want placement and cancellation only", events)
	}
	if _, ok := events[1].(domain.OrderCancelled); !ok {
		t.Errorf("last event = %T, want OrderCancelled", events[1])
	}

	cancel, queries := wired(o)
	if err := cancel.Execute(ctx, application.CancelOrderCommand{Actor: owner, OrderID: id}); err != nil {
		t.Fatal(err)
	}
	view, err := queries.FindView(ctx, id, owner)
	if err != nil || view == nil || view.Status != domain.StatusCancelled {
		t.Errorf("read after cancel = (%v, %v), want cancelled", view, err)
	}

	schedule := []domain.LineDiscount{{SKU: sku, Percent: 50}}
	price := promotion(schedule)
	schedule[0].Percent = 100
	if got, err := quote(o, regular); err != nil || got != unit {
		t.Errorf("regular = (%v, %v), want %v", got, err, unit)
	}
	if got, err := quote(o, price); err != nil || got.Cents() != 250 || got.Currency() != unit.Currency() {
		t.Errorf("promotion = (%v, %v), want 250 EUR cents", got, err)
	}
	if _, err := quote(o, promotion(append(schedule, schedule[0]))); !errors.Is(err, domain.ErrOrderDuplicateLine) {
		t.Errorf("duplicate = %v, want ErrOrderDuplicateLine", err)
	}
}
""",
        encoding="utf-8",
    )

    (ex_dir / "outbound_test.go").write_text(
        r"""package skillexamples

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

""" + "\n".join([
            snippet("adapters/runtime", "func NewHTTPClient("),
            snippet("adapters/runtime", "func catalogResponse("),
            snippet("adapters/runtime", "func doIdempotentGet("),
        ]) + r"""
func TestCatalogResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/valid", http.StatusFound)
			return
		case "/empty":
			w.WriteHeader(http.StatusNoContent)
			return
		case "/html":
			w.Header().Set("Content-Type", "text/html")
		case "/trailing":
			_, _ = io.WriteString(w, "{}")
		case "/gzip":
			w.Header().Set("Content-Encoding", "gzip")
			z := gzip.NewWriter(w)
			if _, err := io.WriteString(z, "{}"+strings.Repeat(" ", 1<<20)); err != nil {
				t.Error(err)
			}
			if err := z.Close(); err != nil {
				t.Error(err)
			}
			return
		}
		_, _ = io.WriteString(w, "{}")
	}))
	defer server.Close()
	client := NewHTTPClient(5 * time.Second)
	defer client.CloseIdleConnections()
	for _, path := range []string{"/valid", "/redirect", "/empty", "/html", "/trailing", "/gzip"} {
		body, err := doIdempotentGet(t.Context(), client, server.URL+path)
		if path == "/valid" {
			if string(body) != "{}" || err != nil {
				t.Errorf("valid response = %q, %v", body, err)
			}
		} else if err == nil || body != nil {
			t.Errorf("%s returned %d bytes, %v, want rejection", path, len(body), err)
		}
	}
}
""",
        encoding="utf-8",
    )

    subprocess.run(["go", "vet", "./internal/skillexamples", "./internal/desktop", "./internal/api/httpapi"], cwd=work, check=True)
    subprocess.run(["go", "test", "-race", "-count=1", "./internal/skillexamples", "./internal/desktop", "./internal/api/httpapi"], cwd=work, check=True)
    print("ok    Go skill examples sync, compile and pass -race tests against model/")
PY
