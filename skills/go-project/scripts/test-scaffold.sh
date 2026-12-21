#!/usr/bin/env bash
# Scaffolds sample Go modules into a temporary directory and runs the full offline Go gate
# on each, plus add-mode, refusal and rule-injection checks. Exits non-zero on any failure.
#
# Usage: test-scaffold.sh [--keep]
#   --keep   leave the temporary directory for inspection
#
# Runs under bash 3.2 (macOS) and Linux with zero network access.

set -u

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd -P)"
SCAFFOLD="$SCRIPT_DIR/scaffold.sh"
KEEP=0
[ "${1:-}" = "--keep" ] && KEEP=1

export GOCACHE="${GOCACHE:-/tmp/gocache}"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/go-project-test.XXXXXX")" || exit 1
failures=0

cleanup() {
  if [ "$KEEP" -eq 1 ]; then
    printf 'kept %s\n' "$WORK"
  else
    rm -rf "$WORK"
  fi
}
trap cleanup EXIT

pass() { printf 'ok    %s\n' "$*"; }
fail() { printf 'FAIL  %s\n' "$*" >&2; failures=$((failures + 1)); }

step() { # step <dir> <description> <command...>
  local dir="$1" what="$2" log="$WORK/step.log"
  shift 2
  if (cd "$dir" && "$@") > "$log" 2>&1; then
    pass "$(basename "$dir"): $what"
  else
    fail "$(basename "$dir"): $what"
    tail -n 40 "$log" >&2
  fi
}

check_gofmt() {
  local dir="$1" unformatted
  unformatted="$(cd "$dir" && gofmt -l .)"
  if [ -z "$unformatted" ]; then
    pass "$(basename "$dir"): gofmt -l"
  else
    fail "$(basename "$dir"): gofmt -l found unformatted files: $unformatted"
  fi
}

gate() { # gate <dir>
  local dir="$1"
  if grep -rnE '\{\{[a-z_]+\}\}' "$dir" --exclude-dir=.git >/dev/null 2>&1; then
    fail "$(basename "$dir"): unreplaced template placeholders"
    grep -rnE '\{\{[a-z_]+\}\}' "$dir" --exclude-dir=.git >&2
  else
    pass "$(basename "$dir"): no placeholders left"
  fi
  check_gofmt "$dir"
  step "$dir" "go vet ./..." go vet -mod=readonly ./...
  step "$dir" "go run ./tools/checkrules" go run -mod=readonly ./tools/checkrules
  step "$dir" "go test -race ./..." go test -mod=readonly -race ./...
  if command -v golangci-lint >/dev/null 2>&1; then
    step "$dir" "golangci-lint run" golangci-lint run
  else
    printf 'skip  %s: golangci-lint (not installed)\n' "$(basename "$dir")"
  fi
}

scaffold() { # scaffold <description> <args...>
  local what="$1"
  shift
  if "$SCAFFOLD" "$@" > "$WORK/scaffold.log" 2>&1; then
    pass "scaffold: $what"
    return 0
  fi
  fail "scaffold: $what"
  cat "$WORK/scaffold.log" >&2
  return 1
}

refuses() { # refuses <description> <args...>
  local what="$1"
  shift
  if "$SCAFFOLD" "$@" > "$WORK/refuse.log" 2>&1; then
    fail "refuses: $what (it succeeded)"
  else
    pass "refuses: $what"
  fi
}

checksum() {
  (cd "$1" && find . -type f | LC_ALL=C sort | while IFS= read -r file; do cksum "$file"; done)
}

# (a) Single-BC + api + cli (in a path with spaces to verify quoting).
SHOP="$WORK/go shop"
if scaffold "single-BC + api + cli" \
  --create "$SHOP" --module example.com/shop --bc orders --app api --app cli; then
  gate "$SHOP"
  [ ! -d "$SHOP/internal/sharedkernel" ] \
    && pass "shop: no sharedkernel for single BC (PRJ-07)" \
    || fail "shop: sharedkernel created for single BC"
  [ -f "$SHOP/docs/domain/orders.md" ] && [ -f "$SHOP/CLAUDE.md" ] && [ -f "$SHOP/AGENTS.md" ] \
    && [ -f "$SHOP/go.sum" ] && [ -f "$SHOP/migrations/.gitkeep" ] \
    && pass "shop: expected docs, go.sum and migrations" \
    || fail "shop: missing expected files"
  grep -q '^toolchain go' "$SHOP/go.mod" \
    && pass "shop: go.mod pins exact toolchain (PRJ-02)" \
    || fail "shop: go.mod missing toolchain pin"
fi

# (b) Multi-BC with subdomains (sales/orders, identity/accounts) + api + worker + desktop.
COMMERCE="$WORK/commerce"
if scaffold "subdomains + api + worker + desktop" \
  --create "$COMMERCE" --module example.com/commerce \
  --bc sales/orders --bc identity/accounts \
  --app api --app worker --app desktop; then
  gate "$COMMERCE"
  [ -d "$COMMERCE/internal/sharedkernel" ] \
    && [ -d "$COMMERCE/internal/sales/orders/domain" ] \
    && [ -d "$COMMERCE/internal/identity/accounts/domain" ] \
    && [ -f "$COMMERCE/docs/domain/orders.md" ] \
    && [ -f "$COMMERCE/docs/domain/accounts.md" ] \
    && [ -f "$COMMERCE/cmd/desktop/migrations/.gitkeep" ] \
    && pass "commerce: grouped subdomain BCs, sharedkernel, docs and desktop migrations" \
    || fail "commerce: missing expected subdomain layout files"
fi

# (c) Adding a BC / app into an existing module without overwriting files, and refusing duplicates (PRJ-15).
if [ -d "$SHOP" ]; then
  before="$(checksum "$SHOP")"
  refuses "create into existing directory" --create "$SHOP" --module example.com/shop --bc orders --app api
  refuses "add existing BC" --add-bc orders --dir "$SHOP"
  refuses "add existing app" --add-app api --dir "$SHOP"
  refuses "add Go keyword BC" --add-bc type --dir "$SHOP"
  refuses "add grab-bag BC" --add-bc utils --dir "$SHOP"
  [ "$before" = "$(checksum "$SHOP")" ] \
    && pass "shop: refusals left every existing file unchanged (PRJ-15)" \
    || fail "shop: a refusal modified files"

  if scaffold "add second BC (payments) + worker app" --add-bc payments --add-app worker --dir "$SHOP"; then
    after_existing="$(checksum "$SHOP" | grep -v -e '/payments/' -e '/sharedkernel/' -e '/worker/' -e 'payments.md')"
    [ "$before" = "$after_existing" ] \
      && pass "shop: add mode did not overwrite any existing file (PRJ-15)" \
      || fail "shop: add mode modified an existing file"
    [ -d "$SHOP/internal/sharedkernel" ] \
      && pass "shop: adding second BC created internal/sharedkernel (PRJ-07)" \
      || fail "shop: missing internal/sharedkernel after adding second BC"
    check_gofmt "$SHOP"
    step "$SHOP" "go vet after add" go vet -mod=readonly ./...
    step "$SHOP" "checkrules after add" go run -mod=readonly ./tools/checkrules
    step "$SHOP" "go test -race after add" go test -mod=readonly -race ./...
  fi

  if scaffold "add BC with --subdomain into commerce" --add-bc invoices --subdomain sales --dir "$COMMERCE"; then
    [ -f "$COMMERCE/internal/sales/invoices/domain/invoice_id.go" ] \
      && [ -f "$COMMERCE/docs/domain/invoices.md" ] \
      && pass "commerce: --add-bc --subdomain created internal/sales/invoices" \
      || fail "commerce: missing internal/sales/invoices"
    check_gofmt "$COMMERCE"
    step "$COMMERCE" "go vet after subdomain add" go vet -mod=readonly ./...
    step "$COMMERCE" "checkrules after subdomain add" go run -mod=readonly ./tools/checkrules
    step "$COMMERCE" "go test -race after subdomain add" go test -mod=readonly -race ./...
  fi
fi

# Additional create-mode refusal checks (no partial directory left behind).
refuses "single subdomain only" --create "$WORK/bad1" --module example.com/bad1 --bc sales/orders
refuses "missing module" --create "$WORK/bad2" --bc orders
refuses "unknown app" --create "$WORK/bad3" --module example.com/bad3 --bc orders --app mobile
refuses "missing mode" --module example.com/bad4 --bc orders
for d in bad1 bad2 bad3 bad4; do
  [ ! -e "$WORK/$d" ] || fail "refusal $d left a directory behind"
done
pass "create refusals left no partial directories"

# (d) Inject an illegal BC-to-BC import and a grab-bag internal/utils directory and verify
# go run ./tools/checkrules fails with [DOM-24] and [BP-16].
if [ -d "$COMMERCE" ]; then
  bad_import="$COMMERCE/internal/sales/orders/domain/bad_import.go"
  cat > "$bad_import" <<'EOF'
package domain

import _ "example.com/commerce/internal/identity/accounts/domain"
EOF
  mkdir -p "$COMMERCE/internal/utils"

  if (cd "$COMMERCE" && go run -mod=readonly ./tools/checkrules) > "$WORK/inject.log" 2>&1; then
    fail "checkrules: missed injected [DOM-24] and [BP-16] violations"
  else
    if grep -Fq '[DOM-24]' "$WORK/inject.log"; then
      pass "checkrules: rejected BC-to-BC import with [DOM-24]"
    else
      fail "checkrules: expected [DOM-24] in output"
      cat "$WORK/inject.log" >&2
    fi
    if grep -Fq '[BP-16]' "$WORK/inject.log"; then
      pass "checkrules: rejected internal/utils grab-bag with [BP-16]"
    else
      fail "checkrules: expected [BP-16] in output"
      cat "$WORK/inject.log" >&2
    fi
  fi

  rm -f "$bad_import"
  rmdir "$COMMERCE/internal/utils"
  step "$COMMERCE" "checkrules green after removing injected violations" go run -mod=readonly ./tools/checkrules
fi

if [ "$failures" -eq 0 ]; then
  printf '\nall checks passed\n'
else
  printf '\n%d check(s) failed\n' "$failures" >&2
  exit 1
fi
