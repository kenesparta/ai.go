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

    subprocess.run(["go", "vet", "./internal/skillexamples", "./internal/desktop", "./internal/api/httpapi"], cwd=work, check=True)
    subprocess.run(["go", "test", "-race", "-count=1", "./internal/skillexamples", "./internal/desktop", "./internal/api/httpapi"], cwd=work, check=True)
    print("ok    Go skill examples sync, compile and pass -race tests against model/")
PY
