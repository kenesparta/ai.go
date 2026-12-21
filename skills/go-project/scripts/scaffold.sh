#!/usr/bin/env bash
# Generates a Go module with DDD/hexagonal layout from ../assets/templates, or adds
# bounded contexts and apps to an existing Go module.
#
# Create a new module (refuses if <dir> already exists, PRJ-15):
#   scaffold.sh --create <dir> --module <module-path>
#               --bc <name> [--bc <subdomain>/<name>[:<Aggregate>]]...
#               [--app <api|worker|cli|desktop>]... [--no-apps]
#               [--go-version <x.y.z>]
#
# Add to an existing Go module (never overwrites existing files, PRJ-15):
#   scaffold.sh --add-bc <name> [--subdomain <sub>] [--dir <dir>]
#   scaffold.sh --add-app <api|worker|cli|desktop> [--dir <dir>]
#
# Flags:
#   --create <dir>        create a new Go module in <dir> (must not exist)
#   --module <path>       Go module path for --create (e.g. example.com/shop)
#   --bc <spec>           repeatable bounded context: <bc>, <bc>:<Agg>, <sub>/<bc>, <sub>/<bc>:<Agg>
#   --app <kind>          repeatable app for --create: api, worker, cli, desktop (default: api)
#   --no-apps             create a domain-only module with no app packages
#   --add-bc <spec>       repeatable bounded context to add to an existing module
#   --subdomain <sub>     optional subdomain for --add-bc when <spec> omits <sub>/
#   --add-app <kind>      repeatable app to add to an existing module: api, worker, cli, desktop
#   --dir <dir>           target module directory for --add-bc / --add-app (default: .)
#   --go-version <x.y.z>  Go toolchain version to pin (default: from `go version`)
#   -h, --help            show this help text
#
# Runs under bash 3.2 (macOS) and Linux. Never overwrites an existing file.

set -uf

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd -P)"
TEMPLATES="$SCRIPT_DIR/../assets/templates"

MODE=""
DIR=""
MODULE=""
PROJECT=""
GO_VERSION=""
GO_LANG_VERSION=""
GO_TOOLCHAIN_VERSION=""
NO_APPS=0
APPS=""
APPS_GIVEN=0
ADD_SUBDOMAIN=""
RAW_ADD_BCS=""
BC_LINES=""       # one "subdomain|bc|Aggregate" per line; subdomain empty when flat
SUBDOMAINS=""     # space-separated unique subdomains in order of appearance
DEFAULT_APP=""
CREATED_DIR=""

BLOCK_DIR="$(mktemp -d "${TMPDIR:-/tmp}/go-scaffold.XXXXXX")" || exit 1
cleanup() {
  rm -rf "$BLOCK_DIR"
}
trap cleanup EXIT

block() { printf '%s/%s' "$BLOCK_DIR" "$1"; }

die() {
  printf 'scaffold: %s\n' "$*" >&2
  if [ -n "$CREATED_DIR" ] && [ -d "$CREATED_DIR" ]; then
    rm -rf "$CREATED_DIR"
    printf 'scaffold: removed partial %s\n' "$CREATED_DIR" >&2
  fi
  exit 1
}

usage() {
  awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"
}

# ---------------------------------------------------------------- helpers

pascal() {
  printf '%s' "$1" | awk -F'[-_]' '{
    out = ""
    for (i = 1; i <= NF; i++) {
      if ($i != "") {
        out = out toupper(substr($i, 1, 1)) substr($i, 2)
      }
    }
    print out
  }'
}

snake() {
  printf '%s' "$1" | sed -e 's/\([a-z0-9]\)\([A-Z]\)/\1_\2/g' -e 's/\([A-Z]\)\([A-Z][a-z]\)/\1_\2/g' | tr '[:upper:]' '[:lower:]'
}

title_case() {
  local t
  t="$(printf '%s' "$1" | tr '_-' '  ')"
  printf '%s%s' "$(printf '%s' "${t%"${t#?}"}" | tr '[:lower:]' '[:upper:]')" "${t#?}"
}

default_agg() {
  local bc="$1" base="$1"
  case "$bc" in
    *[a-z]ies)
      if [ "${#bc}" -gt 3 ]; then base="${bc%ies}y"; fi
      ;;
    *sses | *shes | *ches | *xes)
      if [ "${#bc}" -gt 4 ]; then base="${bc%es}"; fi
      ;;
    *ss | *us | *is)
      base="$bc"
      ;;
    *s)
      if [ "${#bc}" -gt 1 ]; then base="${bc%s}"; fi
      ;;
  esac
  pascal "$base"
}

is_go_keyword_or_reserved() {
  case "$1" in
    break | case | chan | const | continue | default | defer | else | fallthrough | for | func | go | goto | if | import | interface | map | package | range | return | select | struct | switch | type | var)
      return 0 ;;
    api | worker | cli | desktop | sharedkernel | tools | cmd | internal | pkg | utils | util | helpers | helper | common | types | misc | models | domain | application)
      return 0 ;;
  esac
  return 1
}

validate_ident_segment() { # validate_ident_segment <kind> <value>
  local kind="$1" val="$2"
  printf '%s' "$val" | grep -qE '^[a-z][a-z0-9]*$' \
    || die "$kind '$val' must be a short lowercase single-word Go package name (BP-16)"
  if is_go_keyword_or_reserved "$val"; then
    die "$kind '$val' is a Go keyword, reserved directory, or grab-bag package name (PRJ-01, BP-16)"
  fi
}

add_bc_spec() { # add_bc_spec <spec> [forced_subdomain]
  local raw="$1" forced_sub="${2:-}" sub="" bc_part="" bc="" agg=""
  case "$raw" in
    */*/*) die "bounded context '$raw' may have at most one subdomain level (<subdomain>/<bc>)" ;;
    */*)
      [ -n "$forced_sub" ] && die "cannot combine --subdomain '$forced_sub' with already-qualified '$raw'"
      sub="${raw%%/*}"
      bc_part="${raw#*/}"
      ;;
    *)
      sub="$forced_sub"
      bc_part="$raw"
      ;;
  esac
  case "$bc_part" in
    *:*)
      bc="${bc_part%%:*}"
      agg="${bc_part#*:}"
      ;;
    *)
      bc="$bc_part"
      agg="$(default_agg "$bc")"
      ;;
  esac
  [ -n "$sub" ] && validate_ident_segment "subdomain" "$sub"
  validate_ident_segment "bounded context" "$bc"
  printf '%s' "$agg" | grep -qE '^[A-Z][A-Za-z0-9]*$' \
    || die "aggregate '$agg' must be PascalCase"
  case "$agg" in
    Infra | Validation | API | Api | Command)
      die "'${agg}Error' conflicts with a generated error type (PRJ-01)" ;;
  esac
  if printf '%s' "$BC_LINES" | cut -d'|' -f2 | grep -Fxq "$bc"; then
    die "bounded context '$bc' is listed twice"
  fi
  if printf '%s' "$BC_LINES" | cut -d'|' -f3 | grep -Fxq "$agg"; then
    die "aggregate '$agg' is listed twice; each bounded context names its own root"
  fi
  if [ -n "$sub" ]; then
    case " $SUBDOMAINS " in
      *" $sub "*) ;;
      *) SUBDOMAINS="$SUBDOMAINS $sub" ;;
    esac
  fi
  BC_LINES="${BC_LINES}${sub}|${bc}|${agg}
"
}

add_app_name() {
  local app="$1"
  case "$app" in
    api | worker | cli | desktop) ;;
    *) die "unknown app '$app' (expected one of: api, worker, cli, desktop)" ;;
  esac
  case " $APPS " in
    *" $app "*) die "app '$app' is listed twice" ;;
    *) APPS="${APPS:+$APPS }$app" ;;
  esac
  APPS_GIVEN=1
}

has_app() { case " $APPS " in *" $1 "*) return 0 ;; *) return 1 ;; esac; }
bc_count() { printf '%s' "$BC_LINES" | grep -c '|' || true; }
sub_count() { set -- $SUBDOMAINS; echo "$#"; }

bc_rel_dir() { # bc_rel_dir <sub> <bc>
  if [ -n "$1" ]; then printf 'internal/%s/%s' "$1" "$2"; else printf 'internal/%s' "$2"; fi
}

write_file_new() { # write_file_new <dest> (reads content from stdin)
  local dest="$1"
  [ -e "$dest" ] && die "refusing to overwrite $dest"
  mkdir -p "$(dirname "$dest")" || die "cannot create $(dirname "$dest")"
  cat > "$dest" || die "cannot write $dest"
  case "$dest" in
    *.go) gofmt -w "$dest" || die "gofmt failed on $dest" ;;
  esac
  printf '  created %s\n' "${dest#"$DIR"/}"
}

render_template() { # render_template <template_rel> <dest> [sed args...]
  local src="$TEMPLATES/$1" dest="$2"
  shift 2
  [ -f "$src" ] || die "missing template $1"
  [ -e "$dest" ] && die "refusing to overwrite $dest"
  mkdir -p "$(dirname "$dest")" || die "cannot create $(dirname "$dest")"
  sed -e "s|{{project}}|$PROJECT|g" \
      -e "s|{{module}}|$MODULE|g" \
      -e "s|{{go_lang_version}}|$GO_LANG_VERSION|g" \
      -e "s|{{go_toolchain_version}}|$GO_TOOLCHAIN_VERSION|g" \
      -e "s|{{default_app}}|$DEFAULT_APP|g" \
      "$@" "$src" > "$dest" || die "cannot write $dest"
  case "$dest" in
    *.go) gofmt -w "$dest" || die "gofmt failed on $dest" ;;
  esac
  printf '  created %s\n' "${dest#"$DIR"/}"
}

render_template_if_missing() {
  if [ -e "$2" ]; then
    printf '  kept    %s (exists)\n' "${2#"$DIR"/}"
  else
    render_template "$@"
  fi
}

insert_block() { # insert_block <file> <marker> <content_file>
  local target="$1" marker="$2" content="$3" tmp
  tmp="$(mktemp "${TMPDIR:-/tmp}/go-scaffold-ins.XXXXXX")" || die "mktemp failed"
  awk -v marker="$marker" -v content="$content" '
    $0 == marker {
      while ((getline line < content) > 0) print line
      close(content)
      next
    }
    { print }
  ' "$target" > "$tmp" && cat "$tmp" > "$target"
  rm -f "$tmp"
}

detect_go_version() {
  if [ -z "$GO_VERSION" ]; then
    local raw ver
    raw="$(go version 2>/dev/null)" || die "go not found on PATH; install Go or pass --go-version x.y.z"
    ver="$(printf '%s' "$raw" | awk '{print $3}')"
    case "$ver" in
      go[0-9]*) GO_VERSION="${ver#go}" ;;
      *) die "unexpected go version output: $raw" ;;
    esac
  fi
  if printf '%s' "$GO_VERSION" | grep -qE '^[0-9]+\.[0-9]+\.[0-9]+$'; then
    GO_TOOLCHAIN_VERSION="$GO_VERSION"
    GO_LANG_VERSION="$(printf '%s' "$GO_VERSION" | awk -F. '{print $1 "." $2}')"
  elif printf '%s' "$GO_VERSION" | grep -qE '^[0-9]+\.[0-9]+$'; then
    GO_TOOLCHAIN_VERSION="${GO_VERSION}.0"
    GO_LANG_VERSION="$GO_VERSION"
  else
    die "invalid Go version '$GO_VERSION' (expected e.g. 1.25.0)"
  fi
}

# ---------------------------------------------------------------- generators

generate_sharedkernel() {
  local p="$DIR/internal/sharedkernel"
  [ -e "$p" ] && die "refusing to overwrite $p"

  write_file_new "$p/uuid.go" <<'EOF'
// Package sharedkernel holds domain primitives shared by two or more bounded contexts.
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
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(ms))
	copy(u[0:6], ts[2:8])
	if _, err := rand.Read(u[6:]); err != nil {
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
func (u UUID) IsZero() bool { return u == NilUUID }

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

// Format implements fmt.Formatter with safe lowercase output.
func (u UUID) Format(f fmt.State, _ rune) {
	_, _ = f.Write([]byte(u.String()))
}
EOF

  write_file_new "$p/errors.go" <<'EOF'
package sharedkernel

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidationError carries a field name and a stable machine-readable reason code.
// It never holds the rejected input value so secrets or PII cannot leak into responses.
type ValidationError struct {
	Field  string
	Reason string
}

// Error returns a lowercase summary using codes only.
func (e ValidationError) Error() string {
	return e.Field + ": " + e.Reason
}

// InfraError wraps an infrastructure failure while keeping its cause in Unwrap.
type InfraError struct {
	cause error
}

// NewInfraError constructs an InfraError preserving cause for logging and errors.As/Is.
func NewInfraError(cause error) *InfraError {
	if cause == nil {
		cause = errors.New("unspecified infrastructure error")
	}
	return &InfraError{cause: cause}
}

// Error returns a generic lowercase message without leaking internal driver text.
func (e *InfraError) Error() string { return "infrastructure failure" }

// Unwrap exposes the underlying infrastructure cause.
func (e *InfraError) Unwrap() error { return e.cause }

// BoundedText trims surrounding whitespace, validates UTF-8, rejects control and bidi
// format runes, and verifies that rune length is within 1..=maxRunes.
func BoundedText(field, raw string, maxRunes int) (string, error) {
	if !utf8.ValidString(raw) {
		return "", ValidationError{Field: field, Reason: "invalid_utf8"}
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ValidationError{Field: field, Reason: "required"}
	}
	count := 0
	for _, r := range trimmed {
		if unicode.IsControl(r) || isBidiFormat(r) {
			return "", ValidationError{Field: field, Reason: "invalid_characters"}
		}
		count++
		if count > maxRunes {
			return "", ValidationError{Field: field, Reason: "too_long"}
		}
	}
	return trimmed, nil
}

func isBidiFormat(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F || r == 0x061C
}
EOF

  write_file_new "$p/page.go" <<'EOF'
package sharedkernel

const (
	DefaultPageLimit int32 = 50
	MaxPageLimit     int32 = 100
)

// PageRequest bounds offset pagination with validated Limit and Offset.
type PageRequest struct {
	limit  int32
	offset int32
}

// NewPageRequest validates and caps limit (default 50, max 100) and non-negative offset.
func NewPageRequest(limit, offset int32) (PageRequest, error) {
	if limit < 0 {
		return PageRequest{}, ValidationError{Field: "limit", Reason: "must_be_positive"}
	}
	if limit == 0 {
		limit = DefaultPageLimit
	}
	if limit > MaxPageLimit {
		limit = MaxPageLimit
	}
	if offset < 0 {
		return PageRequest{}, ValidationError{Field: "offset", Reason: "must_be_non_negative"}
	}
	return PageRequest{limit: limit, offset: offset}, nil
}

// Limit returns the bounded page size.
func (p PageRequest) Limit() int32 {
	if p.limit == 0 {
		return DefaultPageLimit
	}
	return p.limit
}

// Offset returns the non-negative starting offset.
func (p PageRequest) Offset() int32 { return p.offset }

// Page carries one snapshot page of items along with the total count.
type Page[T any] struct {
	Items []T
	Total int64
}
EOF

  write_file_new "$p/actor.go" <<'EOF'
package sharedkernel

import (
	"errors"
	"strings"
)

// ErrNotStaff indicates an actor lacks staff or admin privileges.
var ErrNotStaff = errors.New("actor is not staff")

// UserID identifies a user across bounded contexts without importing another context.
type UserID struct {
	value UUID
}

// NewUserID generates a new UUIDv7-backed UserID.
func NewUserID() UserID { return UserID{value: NewUUIDv7()} }

// UserIDFromUUID wraps a non-nil UUID as a UserID.
func UserIDFromUUID(u UUID) (UserID, error) {
	if u.IsZero() {
		return UserID{}, ValidationError{Field: "user_id", Reason: "required"}
	}
	return UserID{value: u}, nil
}

// ParseUserID parses a canonical UUID string into a UserID.
func ParseUserID(raw string) (UserID, error) {
	u, err := ParseUUID(strings.TrimSpace(raw))
	if err != nil {
		return UserID{}, ValidationError{Field: "user_id", Reason: "invalid_format"}
	}
	return UserIDFromUUID(u)
}

// UUID returns the underlying UUID value.
func (id UserID) UUID() UUID { return id.value }

// String returns the canonical UUID string.
func (id UserID) String() string { return id.value.String() }

// IsZero reports whether id is unset.
func (id UserID) IsZero() bool { return id.value.IsZero() }

// Role is the closed set of authorization roles.
type Role string

const (
	RoleCustomer Role = "customer"
	RoleStaff    Role = "staff"
	RoleAdmin    Role = "admin"
)

// ParseRole parses a canonical role spelling.
func ParseRole(raw string) (Role, error) {
	switch Role(strings.ToLower(strings.TrimSpace(raw))) {
	case RoleCustomer:
		return RoleCustomer, nil
	case RoleStaff:
		return RoleStaff, nil
	case RoleAdmin:
		return RoleAdmin, nil
	default:
		return "", ValidationError{Field: "role", Reason: "invalid_value"}
	}
}

// IsValid reports whether r is one of the known roles.
func (r Role) IsValid() bool {
	switch r {
	case RoleCustomer, RoleStaff, RoleAdmin:
		return true
	default:
		return false
	}
}

// String returns the canonical snake_case spelling.
func (r Role) String() string { return string(r) }

// Actor represents the authenticated caller passed from adapters to use cases.
type Actor struct {
	ID   UserID
	Role Role
}

// IsZero reports whether the actor lacks an identity or valid role.
func (a Actor) IsZero() bool { return a.ID.IsZero() || !a.Role.IsValid() }

// Staff is a capability token proving the actor holds RoleStaff or RoleAdmin.
type Staff struct {
	actor Actor
}

// NewStaff verifies that actor holds RoleStaff or RoleAdmin before granting Staff capability.
func NewStaff(actor Actor) (Staff, error) {
	if actor.IsZero() {
		return Staff{}, ErrNotStaff
	}
	switch actor.Role {
	case RoleStaff, RoleAdmin:
		return Staff{actor: actor}, nil
	case RoleCustomer:
		return Staff{}, ErrNotStaff
	default:
		return Staff{}, ErrNotStaff
	}
}

// Actor returns the underlying verified Actor.
func (s Staff) Actor() Actor { return s.actor }

// ID returns the verified staff member's UserID.
func (s Staff) ID() UserID { return s.actor.ID }

// IsZero reports whether the Staff capability is uninitialized.
func (s Staff) IsZero() bool { return s.actor.IsZero() }
EOF

  write_file_new "$p/sharedkernel_test.go" <<'EOF'
package sharedkernel_test

import (
	"errors"
	"testing"

	"MODULE_PLACEHOLDER/internal/sharedkernel"
)

func TestUUIDAndBoundedText(t *testing.T) {
	id := sharedkernel.NewUUIDv7()
	if id.IsZero() {
		t.Fatal("NewUUIDv7() returned zero UUID")
	}
	parsed, err := sharedkernel.ParseUUID(id.String())
	if err != nil {
		t.Fatalf("ParseUUID(%q) err = %v, want nil", id.String(), err)
	}
	if parsed != id {
		t.Errorf("ParseUUID() = %v, want %v", parsed, id)
	}
	if _, err := sharedkernel.BoundedText("name", "  café  ", 4); err != nil {
		t.Errorf("BoundedText() err = %v, want nil for 4 runes", err)
	}
	if _, err := sharedkernel.BoundedText("name", "café!", 4); err == nil {
		t.Error("BoundedText() err = nil, want too_long for 5 runes")
	}
}

func TestPageRequestAndStaff(t *testing.T) {
	pr, err := sharedkernel.NewPageRequest(500, 0)
	if err != nil {
		t.Fatalf("NewPageRequest() err = %v, want nil", err)
	}
	if pr.Limit() != sharedkernel.MaxPageLimit {
		t.Errorf("Limit() = %d, want %d", pr.Limit(), sharedkernel.MaxPageLimit)
	}
	customer := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleCustomer}
	if _, err := sharedkernel.NewStaff(customer); !errors.Is(err, sharedkernel.ErrNotStaff) {
		t.Errorf("NewStaff(customer) err = %v, want ErrNotStaff", err)
	}
	staffActor := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleStaff}
	staff, err := sharedkernel.NewStaff(staffActor)
	if err != nil || staff.IsZero() {
		t.Errorf("NewStaff(staff) = (%v, %v), want valid Staff", staff, err)
	}
}
EOF
  sed -e "s|MODULE_PLACEHOLDER|$MODULE|g" "$p/sharedkernel_test.go" > "$(block sktest)" && cat "$(block sktest)" > "$p/sharedkernel_test.go"
  gofmt -w "$p/sharedkernel_test.go"
}

generate_bc() { # generate_bc <sub> <bc> <Agg> <single|multi>
  local sub="$1" bc="$2" agg="$3" style="$4" rel p agg_snake bc_title
  rel="$(bc_rel_dir "$sub" "$bc")"
  p="$DIR/$rel"
  agg_snake="$(snake "$agg")"
  bc_title="$(title_case "$bc")"

  [ -e "$p" ] && die "refusing to overwrite $p"
  [ -e "$DIR/docs/domain/$bc.md" ] && die "refusing to overwrite $DIR/docs/domain/$bc.md"

  local uuid_type="UUID" new_uuid="NewUUIDv7()" parse_uuid="ParseUUID"
  local val_err="ValidationError" new_infra="NewInfraError" kernel_import=""
  if [ "$style" = multi ]; then
    uuid_type="sharedkernel.UUID"
    new_uuid="sharedkernel.NewUUIDv7()"
    parse_uuid="sharedkernel.ParseUUID"
    val_err="sharedkernel.ValidationError"
    new_infra="sharedkernel.NewInfraError"
    kernel_import="\"$MODULE/internal/sharedkernel\""
  fi

  if [ "$style" = single ]; then
    write_file_new "$p/domain/uuid.go" <<'EOF'
package domain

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
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(ms))
	copy(u[0:6], ts[2:8])
	if _, err := rand.Read(u[6:]); err != nil {
		panic("domain: crypto/rand failed: " + err.Error())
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
func (u UUID) IsZero() bool { return u == NilUUID }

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

// Format implements fmt.Formatter with safe lowercase output.
func (u UUID) Format(f fmt.State, _ rune) {
	_, _ = f.Write([]byte(u.String()))
}
EOF

    write_file_new "$p/domain/validation.go" <<'EOF'
package domain

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ValidationError carries a field name and a stable machine-readable reason code.
// It never embeds the rejected input value so secrets or PII cannot leak into responses.
type ValidationError struct {
	Field  string
	Reason string
}

// Error returns a lowercase summary using codes only.
func (e ValidationError) Error() string {
	return e.Field + ": " + e.Reason
}

// InfraError wraps an infrastructure failure while keeping its cause in Unwrap.
type InfraError struct {
	cause error
}

// NewInfraError constructs an InfraError preserving cause for logging and errors.As/Is.
func NewInfraError(cause error) *InfraError {
	if cause == nil {
		cause = errors.New("unspecified infrastructure error")
	}
	return &InfraError{cause: cause}
}

// Error returns a generic lowercase message without leaking internal driver text.
func (e *InfraError) Error() string { return "infrastructure failure" }

// Unwrap exposes the underlying infrastructure cause.
func (e *InfraError) Unwrap() error { return e.cause }

// BoundedText trims surrounding whitespace, validates UTF-8, rejects control and bidi
// format runes, and verifies that rune length is within 1..=maxRunes.
func BoundedText(field, raw string, maxRunes int) (string, error) {
	if !utf8.ValidString(raw) {
		return "", ValidationError{Field: field, Reason: "invalid_utf8"}
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ValidationError{Field: field, Reason: "required"}
	}
	count := 0
	for _, r := range trimmed {
		if unicode.IsControl(r) || isBidiFormat(r) {
			return "", ValidationError{Field: field, Reason: "invalid_characters"}
		}
		count++
		if count > maxRunes {
			return "", ValidationError{Field: field, Reason: "too_long"}
		}
	}
	return trimmed, nil
}

func isBidiFormat(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F || r == 0x061C
}
EOF
  fi

  write_file_new "$p/domain/${agg_snake}_id.go" <<EOF
// Package domain models invariants, value objects and typed errors for the $bc bounded context.
package domain

import (
	"strings"
	$kernel_import
)

// ${agg}ID identifies a $agg aggregate. Its zero value is invalid (DOM-07).
type ${agg}ID struct {
	value $uuid_type
}

// New${agg}ID generates a time-ordered UUIDv7 ${agg}ID.
func New${agg}ID() ${agg}ID {
	return ${agg}ID{value: $new_uuid}
}

// ${agg}IDFromUUID wraps a non-nil UUID as a ${agg}ID.
func ${agg}IDFromUUID(u $uuid_type) (${agg}ID, error) {
	if u.IsZero() {
		return ${agg}ID{}, $val_err{Field: "${agg_snake}_id", Reason: "required"}
	}
	return ${agg}ID{value: u}, nil
}

// Parse${agg}ID parses a canonical UUID string into a ${agg}ID.
func Parse${agg}ID(raw string) (${agg}ID, error) {
	u, err := $parse_uuid(strings.TrimSpace(raw))
	if err != nil {
		return ${agg}ID{}, $val_err{Field: "${agg_snake}_id", Reason: "invalid_format"}
	}
	return ${agg}IDFromUUID(u)
}

// UUID returns the underlying UUID value.
func (id ${agg}ID) UUID() $uuid_type { return id.value }

// String returns the canonical UUID string.
func (id ${agg}ID) String() string { return id.value.String() }

// IsZero reports whether id is unset.
func (id ${agg}ID) IsZero() bool { return id.value.IsZero() }
EOF

  write_file_new "$p/domain/errors.go" <<EOF
package domain

import (
	"errors"
	$kernel_import
)

// ${agg}ErrorKind is the closed set of $agg domain, port and use-case errors (DOM-15).
type ${agg}ErrorKind string

const (
	${agg}ErrValidation     ${agg}ErrorKind = "validation"
	${agg}ErrNotFound       ${agg}ErrorKind = "${agg_snake}.not_found"
	${agg}ErrConflict       ${agg}ErrorKind = "${agg_snake}.conflict"
	${agg}ErrCorrupt        ${agg}ErrorKind = "${agg_snake}.corrupt"
	${agg}ErrInfrastructure ${agg}ErrorKind = "${agg_snake}.infrastructure"
)

// ${agg}Error is the single typed error shared by the $bc domain, ports and use cases.
type ${agg}Error struct {
	Kind       ${agg}ErrorKind
	Validation $val_err
	Detail     string
	cause      error
}

// Sentinel errors for matching with errors.Is.
var (
	Err${agg}Validation     = &${agg}Error{Kind: ${agg}ErrValidation}
	Err${agg}NotFound       = &${agg}Error{Kind: ${agg}ErrNotFound}
	Err${agg}Conflict       = &${agg}Error{Kind: ${agg}ErrConflict}
	Err${agg}Corrupt        = &${agg}Error{Kind: ${agg}ErrCorrupt}
	Err${agg}Infrastructure = &${agg}Error{Kind: ${agg}ErrInfrastructure}
)

// New${agg}ValidationError wraps a ValidationError as a ${agg}Error.
func New${agg}ValidationError(v $val_err) *${agg}Error {
	return &${agg}Error{Kind: ${agg}ErrValidation, Validation: v, cause: v}
}

// New${agg}CorruptError reports a persisted row that violates a structural invariant.
func New${agg}CorruptError(detail string) *${agg}Error {
	return &${agg}Error{Kind: ${agg}ErrCorrupt, Detail: detail}
}

// New${agg}InfraError wraps an infrastructure failure in ${agg}Error.
func New${agg}InfraError(cause error) *${agg}Error {
	return &${agg}Error{Kind: ${agg}ErrInfrastructure, cause: $new_infra(cause)}
}

// Code returns the stable machine-readable error code for wire responses.
func (e *${agg}Error) Code() string {
	switch e.Kind {
	case ${agg}ErrValidation:
		return "validation"
	case ${agg}ErrNotFound:
		return "${agg_snake}.not_found"
	case ${agg}ErrConflict:
		return "${agg_snake}.conflict"
	case ${agg}ErrCorrupt:
		return "${agg_snake}.corrupt"
	case ${agg}ErrInfrastructure:
		return "${agg_snake}.infrastructure"
	}
	return "${agg_snake}.infrastructure"
}

// Error returns a lowercase message without trailing punctuation or wrapped cause text.
func (e *${agg}Error) Error() string {
	switch e.Kind {
	case ${agg}ErrValidation:
		return e.Validation.Error()
	case ${agg}ErrNotFound:
		return "${agg_snake} not found"
	case ${agg}ErrConflict:
		return "${agg_snake} conflict"
	case ${agg}ErrCorrupt:
		if e.Detail != "" {
			return "stored ${agg_snake} is inconsistent: " + e.Detail
		}
		return "stored ${agg_snake} is inconsistent"
	case ${agg}ErrInfrastructure:
		return "infrastructure failure"
	}
	return "infrastructure failure"
}

// Unwrap returns the underlying cause when present.
func (e *${agg}Error) Unwrap() error { return e.cause }

// Is matches sentinel ${agg}Error values by Kind.
func (e *${agg}Error) Is(target error) bool {
	var other *${agg}Error
	if !errors.As(target, &other) {
		return false
	}
	return e.Kind == other.Kind
}
EOF

  write_file_new "$p/domain/${agg_snake}_test.go" <<EOF
package domain_test

import (
	"errors"
	"testing"

	"$MODULE/$rel/domain"
)

func Test${agg}ID(t *testing.T) {
	var zero domain.${agg}ID
	if !zero.IsZero() {
		t.Fatal("zero ${agg}ID must report IsZero() == true")
	}
	id := domain.New${agg}ID()
	if id.IsZero() {
		t.Fatal("New${agg}ID() returned zero ID")
	}
	parsed, err := domain.Parse${agg}ID(id.String())
	if err != nil {
		t.Fatalf("Parse${agg}ID(%q) err = %v, want nil", id.String(), err)
	}
	if parsed != id {
		t.Errorf("Parse${agg}ID() = %v, want %v", parsed, id)
	}
	if _, err := domain.Parse${agg}ID("00000000-0000-0000-0000-000000000000"); err == nil {
		t.Error("Parse${agg}ID(nil uuid) err = nil, want validation error")
	}
	if _, err := domain.Parse${agg}ID("not-a-uuid"); err == nil {
		t.Error("Parse${agg}ID(invalid) err = nil, want validation error")
	}
}

func Test${agg}ErrorCodesAndUnwrap(t *testing.T) {
	if got, want := domain.Err${agg}NotFound.Code(), "${agg_snake}.not_found"; got != want {
		t.Errorf("Code() = %q, want %q", got, want)
	}
	rootCause := errors.New("connection refused")
	infraErr := domain.New${agg}InfraError(rootCause)
	if !errors.Is(infraErr, domain.Err${agg}Infrastructure) {
		t.Errorf("errors.Is(infraErr, Err${agg}Infrastructure) = false, want true")
	}
	if !errors.Is(infraErr, rootCause) {
		t.Errorf("errors.Is(infraErr, rootCause) = false, want true")
	}
}
EOF

  write_file_new "$p/application/ports.go" <<EOF
// Package application defines use cases, commands, read models and consumer-owned port
// interfaces for the $bc bounded context.
//
// Add repository, query and cross-context port interfaces in this file (APP-02) using
// domain types and *domain.${agg}Error (APP-03), with ctx context.Context first.
package application
EOF

  render_template domain-doc.md "$DIR/docs/domain/$bc.md" \
    -e "s|{{bc}}|$bc|g" \
    -e "s|{{bc_dir}}|$rel|g" \
    -e "s|{{bc_title}}|$bc_title|g" \
    -e "s|{{agg}}|$agg|g"
}

generate_api_app() { # generate_api_app <kernel_import_path> <kernel_pkg> <wire_bcs:0|1>
  local kernel_import="$1" kernel_pkg="$2" wire_bcs="$3"
  [ -e "$DIR/internal/api" ] && die "refusing to overwrite $DIR/internal/api"
  [ -e "$DIR/cmd/api" ] && die "refusing to overwrite $DIR/cmd/api"

  local bc_imports="" bc_mappers="" sub bc agg rel alias
  if [ "$wire_bcs" -eq 1 ]; then
    local total_bcs
    total_bcs="$(bc_count)"
    while IFS='|' read -r sub bc agg; do
      [ -n "$bc" ] || continue
      rel="$(bc_rel_dir "$sub" "$bc")"
      if [ "$total_bcs" -eq 1 ] && [ "$kernel_import" = "$MODULE/$rel/domain" ]; then
        alias="domain"
      else
        alias="${bc}domain"
        bc_imports="${bc_imports}
	${alias} \"${MODULE}/${rel}/domain\""
      fi
      bc_mappers="${bc_mappers}
// From${agg}Error maps ${agg}Error exhaustively into an APIError (ADP-04).
func From${agg}Error(err error) *APIError {
	var e *${alias}.${agg}Error
	if !errors.As(err, &e) {
		return &APIError{Status: http.StatusInternalServerError, Code: \"internal\", Title: \"Internal Server Error\", cause: err}
	}
	switch e.Kind {
	case ${alias}.${agg}ErrValidation:
		return ValidationAPIError([]${kernel_pkg}.ValidationError{e.Validation})
	case ${alias}.${agg}ErrNotFound:
		return &APIError{Status: http.StatusNotFound, Code: e.Code(), Title: \"Not Found\"}
	case ${alias}.${agg}ErrConflict:
		return &APIError{Status: http.StatusConflict, Code: e.Code(), Title: \"Conflict\"}
	case ${alias}.${agg}ErrCorrupt, ${alias}.${agg}ErrInfrastructure:
		return &APIError{Status: http.StatusInternalServerError, Code: \"internal\", Title: \"Internal Server Error\", cause: e}
	}
	return &APIError{Status: http.StatusInternalServerError, Code: \"internal\", Title: \"Internal Server Error\", cause: e}
}
"
    done < "$(block bcs)"
  fi

  write_file_new "$DIR/internal/api/config.go" <<'EOF'
// Package api wires the HTTP server, configuration and graceful shutdown.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"
)

const (
	MaxConfigBytes = 64 << 10
	ConfigVersion  = 1
)

var (
	ErrUnsupportedConfigVersion = errors.New("unsupported config schema version")
	ErrInvalidConfig            = errors.New("invalid configuration")
)

type rawConfig struct {
	Version    int    `json:"version"`
	ListenAddr string `json:"listen_addr"`
}

// Config holds validated runtime settings constructed once at startup (ADP-24).
type Config struct {
	ListenAddr        string
	DatabaseURL       string
	SigningSecret     []byte
	ReadHeaderTimeout time.Duration
	ShutdownTimeout   time.Duration
}

// String redacts secrets while retaining safe operational fields (SEC-13).
func (c Config) String() string {
	return fmt.Sprintf("Config{ListenAddr:%q, DatabaseURL:<redacted>, SigningSecret:<redacted>}", c.ListenAddr)
}

// GoString redacts secrets for %#v formatting (SEC-13).
func (c Config) GoString() string { return c.String() }

// LogValue redacts secrets for log/slog (SEC-13).
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("listen_addr", c.ListenAddr),
		slog.String("database_url", "<redacted>"),
		slog.String("signing_secret", "<redacted>"),
	)
}

// LoadConfigFromDir reads an optional config.json from rootDir with env overrides (ADP-24, BP-27).
func LoadConfigFromDir(rootDir string, getenv func(string) string) (Config, error) {
	cfg := Config{
		ListenAddr:        "127.0.0.1:8080",
		ReadHeaderTimeout: 5 * time.Second,
		ShutdownTimeout:   15 * time.Second,
	}
	if rootDir != "" {
		root, err := os.OpenRoot(rootDir)
		if err != nil {
			return Config{}, fmt.Errorf("open config dir: %w", err)
		}
		defer func() { _ = root.Close() }()
		f, err := root.Open("config.json")
		if err == nil {
			defer func() { _ = f.Close() }()
			data, readErr := io.ReadAll(io.LimitReader(f, MaxConfigBytes+1))
			if readErr != nil {
				return Config{}, fmt.Errorf("read config file: %w", readErr)
			}
			if len(data) > MaxConfigBytes {
				return Config{}, ErrInvalidConfig
			}
			var raw rawConfig
			if decErr := json.Unmarshal(data, &raw); decErr != nil {
				return Config{}, ErrInvalidConfig
			}
			if raw.Version != ConfigVersion {
				return Config{}, ErrUnsupportedConfigVersion
			}
			if raw.ListenAddr != "" {
				cfg.ListenAddr = raw.ListenAddr
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("open config.json: %w", err)
		}
	}
	if addr := getenv("APP_HTTP_ADDR"); addr != "" {
		cfg.ListenAddr = addr
	}
	if dbURL := getenv("APP_DATABASE_URL"); dbURL != "" {
		cfg.DatabaseURL = dbURL
	}
	if secret := getenv("APP_SIGNING_SECRET"); secret != "" {
		cfg.SigningSecret = []byte(secret)
	}
	if cfg.ListenAddr == "" {
		return Config{}, ErrInvalidConfig
	}
	return cfg, nil
}
EOF

  write_file_new "$DIR/internal/api/httpapi/problem.go" <<EOF
// Package httpapi defines HTTP routes, DTO helpers and RFC 9457 error responses.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"$kernel_import"$bc_imports
)

const BodyLimit int64 = 64 << 10

// FieldError represents one field-level validation failure in RFC 9457 responses (ADP-28, ADP-29).
type FieldError struct {
	Field  string \`json:"field"\`
	Reason string \`json:"reason"\`
}

// Problem is the RFC 9457 problem+json error envelope (ADP-28).
type Problem struct {
	Type   string       \`json:"type"\`
	Title  string       \`json:"title"\`
	Status int          \`json:"status"\`
	Code   string       \`json:"code"\`
	Fields []FieldError \`json:"fields,omitempty"\`
}

// APIError is the single HTTP error shape mapped into Problem responses (ADP-04, ADP-05).
type APIError struct {
	Status int
	Code   string
	Title  string
	Fields []FieldError
	cause  error
}

// Error implements error without exposing causes.
func (e *APIError) Error() string { return e.Code }

// Unwrap returns any internal cause for structured logging.
func (e *APIError) Unwrap() error { return e.cause }

// ValidationAPIError builds a 422 problem carrying every collected field failure (ADP-29).
func ValidationAPIError(errs []${kernel_pkg}.ValidationError) *APIError {
	fields := make([]FieldError, len(errs))
	for i, ve := range errs {
		fields[i] = FieldError{Field: ve.Field, Reason: ve.Reason}
	}
	return &APIError{
		Status: http.StatusUnprocessableEntity,
		Code:   "validation",
		Title:  "Unprocessable Entity",
		Fields: fields,
	}
}
$bc_mappers
// WriteProblem writes an RFC 9457 application/problem+json response and logs 5xx causes once (ADP-05, ADP-28).
func WriteProblem(w http.ResponseWriter, r *http.Request, logger *slog.Logger, apiErr *APIError) {
	if apiErr == nil {
		apiErr = &APIError{Status: http.StatusInternalServerError, Code: "internal", Title: "Internal Server Error"}
	}
	if apiErr.Status >= http.StatusInternalServerError && logger != nil {
		logger.ErrorContext(r.Context(), "request failed",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", apiErr.Status),
			slog.Any("err", apiErr.cause),
		)
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(Problem{
		Type:   "about:blank",
		Title:  apiErr.Title,
		Status: apiErr.Status,
		Code:   apiErr.Code,
		Fields: apiErr.Fields,
	})
}

// DecodeJSON enforces Content-Type, http.MaxBytesReader, DisallowUnknownFields and single-object payloads (ADP-03, ADP-06).
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) *APIError {
	if maxBytes <= 0 {
		maxBytes = BodyLimit
	}
	if ct := r.Header.Get("Content-Type"); ct != "" && ct != "application/json" && ct != "application/json; charset=utf-8" {
		return &APIError{Status: http.StatusUnsupportedMediaType, Code: "http.unsupported_media_type", Title: "Unsupported Media Type"}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return &APIError{Status: http.StatusRequestEntityTooLarge, Code: "http.payload_too_large", Title: "Payload Too Large"}
		}
		return &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"}
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return &APIError{Status: http.StatusBadRequest, Code: "http.malformed", Title: "Bad Request"}
	}
	return nil
}
EOF

  write_file_new "$DIR/internal/api/httpapi/router.go" <<'EOF'
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
)

// Probe reports whether a downstream dependency is ready to serve traffic.
type Probe func(ctx context.Context) error

// Dependencies holds the pre-built logger, probes and use cases injected into the HTTP router (ADP-22).
type Dependencies struct {
	Logger *slog.Logger
	Ready  Probe
}

// NewRouter builds the single route registration table with health probes and RFC 9457 fallback (ADP-06, ADP-08, ADP-25).
func NewRouter(deps Dependencies) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if deps.Ready != nil {
			if err := deps.Ready(r.Context()); err != nil {
				WriteProblem(w, r, deps.Logger, &APIError{
					Status: http.StatusServiceUnavailable,
					Code:   "service.not_ready",
					Title:  "Service Unavailable",
					cause:  err,
				})
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ready"})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		WriteProblem(w, r, deps.Logger, &APIError{
			Status: http.StatusNotFound,
			Code:   "route.not_found",
			Title:  "Not Found",
		})
	})
	return mux
}
EOF

  write_file_new "$DIR/internal/api/startup.go" <<EOF
package api

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"$MODULE/internal/api/httpapi"
)

// App bundles the assembled HTTP handler and server timeouts (ADP-22).
type App struct {
	Handler           http.Handler
	ReadHeaderTimeout time.Duration
	ShutdownTimeout   time.Duration
}

// Build constructs the application once with access logging and cross-origin protection (ADP-22, ADP-25, SEC-24).
func Build(cfg Config, deps httpapi.Dependencies) (*App, error) {
	if deps.Logger == nil {
		return nil, errors.New("logger is required")
	}
	csrf := http.NewCrossOriginProtection()
	router := httpapi.NewRouter(deps)
	handler := accessLog(deps.Logger, csrf.Handler(router))
	return &App{
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ShutdownTimeout:   cfg.ShutdownTimeout,
	}, nil
}

// Run serves app on ln until ctx is canceled, then shuts down gracefully within ShutdownTimeout (ADP-22, ADP-26).
func Run(ctx context.Context, ln net.Listener, app *App) error {
	srv := &http.Server{
		Handler:           app.Handler,
		ReadHeaderTimeout: app.ReadHeaderTimeout,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), app.ShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return <-errCh
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func accessLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		logger.InfoContext(r.Context(), "http request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", sw.status),
			slog.Duration("latency", time.Since(start)),
		)
	})
}
EOF

  write_file_new "$DIR/internal/api/api_test.go" <<EOF
package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"$MODULE/internal/api"
	"$MODULE/internal/api/httpapi"
)

func TestLoadConfigFromDir(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(\`{"version":1,"listen_addr":"127.0.0.1:9090"}\`)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), raw, 0o600); err != nil {
		t.Fatalf("write config.json: %v", err)
	}
	env := map[string]string{
		"APP_SIGNING_SECRET": "super-secret-value-never-logged",
		"APP_DATABASE_URL":   "postgres://app:secret@127.0.0.1:5432/app",
	}
	cfg, err := api.LoadConfigFromDir(dir, func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("LoadConfigFromDir() err = %v, want nil", err)
	}
	if cfg.ListenAddr != "127.0.0.1:9090" {
		t.Errorf("ListenAddr = %q, want 127.0.0.1:9090", cfg.ListenAddr)
	}
	if strings.Contains(cfg.String(), "super-secret") || strings.Contains(cfg.String(), "postgres://") {
		t.Errorf("Config.String() leaked secret: %s", cfg.String())
	}

	badDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(badDir, "config.json"), []byte(\`{"version":99}\`), 0o600); err != nil {
		t.Fatalf("write bad config.json: %v", err)
	}
	if _, err := api.LoadConfigFromDir(badDir, func(string) string { return "" }); !errors.Is(err, api.ErrUnsupportedConfigVersion) {
		t.Errorf("LoadConfigFromDir(bad version) err = %v, want ErrUnsupportedConfigVersion", err)
	}
}

func TestBuildHealthAndFallback(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	cfg, err := api.LoadConfigFromDir("", func(string) string { return "" })
	if err != nil {
		t.Fatalf("LoadConfigFromDir() err = %v", err)
	}
	var readyErr error
	app, err := api.Build(cfg, httpapi.Dependencies{
		Logger: logger,
		Ready:  func(context.Context) error { return readyErr },
	})
	if err != nil {
		t.Fatalf("Build() err = %v", err)
	}

	rec := httptest.NewRecorder()
	app.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /healthz status = %d, want 200", rec.Code)
	}

	readyRec := httptest.NewRecorder()
	app.Handler.ServeHTTP(readyRec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if readyRec.Code != http.StatusOK {
		t.Errorf("GET /readyz status = %d, want 200", readyRec.Code)
	}

	readyErr = errors.New("database unavailable")
	notReadyRec := httptest.NewRecorder()
	app.Handler.ServeHTTP(notReadyRec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if notReadyRec.Code != http.StatusServiceUnavailable {
		t.Errorf("failing GET /readyz status = %d, want 503", notReadyRec.Code)
	}

	missingRec := httptest.NewRecorder()
	app.Handler.ServeHTTP(missingRec, httptest.NewRequest(http.MethodGet, "/does-not-exist", nil))
	if missingRec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", missingRec.Code)
	}
	if ct := missingRec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}
	var problem httpapi.Problem
	if err := json.NewDecoder(missingRec.Body).Decode(&problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Code != "route.not_found" {
		t.Errorf("problem.Code = %q, want route.not_found", problem.Code)
	}
}

type memoryListener struct {
	closed chan struct{}
	once   sync.Once
}

func newMemoryListener() *memoryListener {
	return &memoryListener{closed: make(chan struct{})}
}

func (l *memoryListener) Accept() (net.Conn, error) {
	<-l.closed
	return nil, net.ErrClosed
}

func (l *memoryListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *memoryListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} }

func TestRunGracefulShutdown(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	cfg, err := api.LoadConfigFromDir("", func(string) string { return "" })
	if err != nil {
		t.Fatalf("LoadConfigFromDir() err = %v", err)
	}
	app, err := api.Build(cfg, httpapi.Dependencies{Logger: logger})
	if err != nil {
		t.Fatalf("Build() err = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	ln := newMemoryListener()
	errCh := make(chan error, 1)
	go func() { errCh <- api.Run(ctx, ln, app) }()

	cancel()
	if err := <-errCh; err != nil {
		t.Errorf("Run() err = %v, want nil on graceful shutdown", err)
	}
}

func TestDecodeJSONRejections(t *testing.T) {
	type payload struct {
		Name string \`json:"name"\`
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/items", bytes.NewBufferString(\`{"name":"ok","extra":1}\`))
	req.Header.Set("Content-Type", "application/json")
	var dst payload
	if apiErr := httpapi.DecodeJSON(rec, req, &dst, httpapi.BodyLimit); apiErr == nil || apiErr.Status != http.StatusBadRequest {
		t.Errorf("unknown field err = %v, want 400", apiErr)
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/items", bytes.NewBufferString(\`{"name":"ok"}\`))
	req2.Header.Set("Content-Type", "text/plain")
	if apiErr := httpapi.DecodeJSON(rec2, req2, &dst, httpapi.BodyLimit); apiErr == nil || apiErr.Status != http.StatusUnsupportedMediaType {
		t.Errorf("wrong content-type err = %v, want 415", apiErr)
	}
}
EOF

  write_file_new "$DIR/cmd/api/main.go" <<EOF
package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"$MODULE/internal/api"
	"$MODULE/internal/api/httpapi"
)

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cfg, err := api.LoadConfigFromDir("", os.Getenv)
	if err != nil {
		return err
	}
	app, err := api.Build(cfg, httpapi.Dependencies{
		Logger: logger,
	})
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.ListenAddr)
	if err != nil {
		return err
	}
	return api.Run(ctx, ln, app)
}

func main() {
	if err := run(); err != nil {
		slog.Error("api exited with error", slog.Any("err", err))
		os.Exit(1)
	}
}
EOF

  if [ ! -d "$DIR/migrations" ]; then
    mkdir -p "$DIR/migrations" && : > "$DIR/migrations/.gitkeep"
    printf '  created migrations/.gitkeep\n'
  fi
}

generate_worker_app() {
  [ -e "$DIR/internal/worker" ] && die "refusing to overwrite $DIR/internal/worker"
  [ -e "$DIR/cmd/worker" ] && die "refusing to overwrite $DIR/cmd/worker"

  write_file_new "$DIR/internal/worker/config.go" <<'EOF'
// Package worker wires bounded background consumers and graceful shutdown.
package worker

import (
	"errors"
	"strconv"
	"time"
)

var ErrInvalidConfig = errors.New("invalid worker configuration")

// Config holds validated worker settings constructed once at startup (ADP-24).
type Config struct {
	Concurrency     int
	ShutdownTimeout time.Duration
}

// LoadConfig reads worker settings from getenv with safe defaults.
func LoadConfig(getenv func(string) string) (Config, error) {
	cfg := Config{
		Concurrency:     4,
		ShutdownTimeout: 15 * time.Second,
	}
	if raw := getenv("APP_WORKER_CONCURRENCY"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 128 {
			return Config{}, ErrInvalidConfig
		}
		cfg.Concurrency = n
	}
	return cfg, nil
}
EOF

  write_file_new "$DIR/internal/worker/runner.go" <<'EOF'
package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
)

// Loop runs one bounded background task honoring ctx cancellation (ADP-20, ADP-26).
type Loop func(ctx context.Context) error

// Runner owns the worker lifecycle and bounded shutdown drain (ADP-22, ADP-26).
type Runner struct {
	cfg    Config
	logger *slog.Logger
	loop   Loop
}

// Build validates dependencies and constructs a Runner once at startup.
func Build(cfg Config, logger *slog.Logger, loop Loop) (*Runner, error) {
	if logger == nil {
		return nil, errors.New("logger is required")
	}
	if loop == nil {
		loop = func(ctx context.Context) error {
			<-ctx.Done()
			return nil
		}
	}
	return &Runner{cfg: cfg, logger: logger, loop: loop}, nil
}

// Run executes the worker loop until completion or ctx cancellation and waits for drain.
func (r *Runner) Run(ctx context.Context) error {
	r.logger.InfoContext(ctx, "worker started", slog.Int("concurrency", r.cfg.Concurrency))
	var wg sync.WaitGroup
	errCh := make(chan error, 1)
	wg.Add(1)
	go func() {
		defer wg.Done()
		errCh <- r.loop(ctx)
	}()
	err := <-errCh
	wg.Wait()
	r.logger.Info("worker stopped")
	return err
}
EOF

  write_file_new "$DIR/internal/worker/worker_test.go" <<EOF
package worker_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"$MODULE/internal/worker"
)

func TestWorkerConfigAndShutdown(t *testing.T) {
	cfg, err := worker.LoadConfig(func(k string) string {
		if k == "APP_WORKER_CONCURRENCY" {
			return "8"
		}
		return ""
	})
	if err != nil {
		t.Fatalf("LoadConfig() err = %v, want nil", err)
	}
	if cfg.Concurrency != 8 {
		t.Errorf("Concurrency = %d, want 8", cfg.Concurrency)
	}
	if _, err := worker.LoadConfig(func(string) string { return "0" }); !errors.Is(err, worker.ErrInvalidConfig) {
		t.Errorf("LoadConfig(0) err = %v, want ErrInvalidConfig", err)
	}

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	started := make(chan struct{})
	r, err := worker.Build(cfg, logger, func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		return nil
	})
	if err != nil {
		t.Fatalf("Build() err = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	<-started
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Run() err = %v, want nil", err)
	}
}
EOF

  write_file_new "$DIR/cmd/worker/main.go" <<EOF
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"$MODULE/internal/worker"
)

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cfg, err := worker.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	runner, err := worker.Build(cfg, logger, nil)
	if err != nil {
		return err
	}
	return runner.Run(ctx)
}

func main() {
	if err := run(); err != nil {
		slog.Error("worker exited with error", slog.Any("err", err))
		os.Exit(1)
	}
}
EOF
}

generate_cli_app() {
  [ -e "$DIR/internal/cli" ] && die "refusing to overwrite $DIR/internal/cli"
  [ -e "$DIR/cmd/cli" ] && die "refusing to overwrite $DIR/cmd/cli"

  write_file_new "$DIR/internal/cli/cli.go" <<EOF
// Package cli implements command dispatch without calling os.Exit (ADP-21).
// Adopt github.com/spf13/cobra as commands grow while keeping Run testable over io.Writer.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
)

// ErrUnknownCommand indicates an unrecognized CLI subcommand.
var ErrUnknownCommand = errors.New("unknown command")

// Run executes the CLI writing structured data to stdout and diagnostics to stderr (ADP-21).
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	fs := flag.NewFlagSet("$PROJECT", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 || rest[0] == "help" {
		_, err := fmt.Fprintln(stdout, "$PROJECT cli: commands: version, help")
		return err
	}
	switch rest[0] {
	case "version":
		_, err := fmt.Fprintln(stdout, "$PROJECT dev")
		return err
	default:
		return fmt.Errorf("%w: %s", ErrUnknownCommand, rest[0])
	}
}
EOF

  write_file_new "$DIR/internal/cli/cli_test.go" <<EOF
package cli_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"$MODULE/internal/cli"
)

func TestCLIRun(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := cli.Run(context.Background(), []string{"version"}, &stdout, &stderr); err != nil {
		t.Fatalf("Run(version) err = %v, want nil", err)
	}
	if !strings.Contains(stdout.String(), "$PROJECT") {
		t.Errorf("stdout = %q, want project name", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}

	err := cli.Run(context.Background(), []string{"nope"}, &stdout, &stderr)
	if !errors.Is(err, cli.ErrUnknownCommand) {
		t.Errorf("Run(nope) err = %v, want ErrUnknownCommand", err)
	}
}
EOF

  write_file_new "$DIR/cmd/cli/main.go" <<EOF
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"$MODULE/internal/cli"
)

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
EOF
}

generate_desktop_app() {
  [ -e "$DIR/internal/desktop" ] && die "refusing to overwrite $DIR/internal/desktop"
  [ -e "$DIR/cmd/desktop" ] && die "refusing to overwrite $DIR/cmd/desktop"

  write_file_new "$DIR/internal/desktop/state.go" <<'EOF'
// Package desktop holds pure Go desktop command logic, state and IPC DTOs without
// importing any Wails runtime package so every command is unit-tested directly (DSK-01, DSK-17).
package desktop

import (
	"context"
	"errors"
	"log/slog"
)

// ErrorKind maps domain errors into stable IPC categories without HTTP status coupling (DSK-04).
type ErrorKind string

const (
	ErrKindInvalid   ErrorKind = "invalid"
	ErrKindForbidden ErrorKind = "forbidden"
	ErrKindNotFound  ErrorKind = "not_found"
	ErrKindConflict  ErrorKind = "conflict"
	ErrKindInternal  ErrorKind = "internal"
)

// FieldError reports one field validation code to the desktop UI.
type FieldError struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

// CommandError is the single JSON-serializable error envelope for desktop bindings (DSK-04).
type CommandError struct {
	Kind   ErrorKind    `json:"kind"`
	Code   string       `json:"code"`
	Fields []FieldError `json:"fields,omitempty"`
	cause  error
}

// Error implements error without serializing internal causes.
func (e *CommandError) Error() string { return e.Code }

// Unwrap exposes the underlying cause for logging.
func (e *CommandError) Unwrap() error { return e.cause }

// HealthResponse is the desktop IPC DTO returned by Health.
type HealthResponse struct {
	Status string `json:"status"`
}

// State holds pre-built desktop dependencies constructed once at startup (DSK-02).
type State struct {
	logger *slog.Logger
}

// NewState builds desktop State once during startup (DSK-02).
func NewState(logger *slog.Logger) (*State, error) {
	if logger == nil {
		return nil, errors.New("logger is required")
	}
	return &State{logger: logger}, nil
}

// Health reports desktop backend readiness without touching the window runtime.
func (s *State) Health(ctx context.Context) (HealthResponse, error) {
	if err := ctx.Err(); err != nil {
		return HealthResponse{}, &CommandError{Kind: ErrKindInternal, Code: "internal", cause: err}
	}
	return HealthResponse{Status: "ok"}, nil
}

// Close releases desktop resources cleanly within the shutdown deadline (DSK-15).
func (s *State) Close(_ context.Context) error {
	s.logger.Info("desktop state closed")
	return nil
}
EOF

  write_file_new "$DIR/internal/desktop/state_test.go" <<EOF
package desktop_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"

	"$MODULE/internal/desktop"
)

func TestDesktopStateWithoutWindow(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	st, err := desktop.NewState(logger)
	if err != nil {
		t.Fatalf("NewState() err = %v, want nil", err)
	}
	resp, err := st.Health(context.Background())
	if err != nil {
		t.Fatalf("Health() err = %v, want nil", err)
	}
	if resp.Status != "ok" {
		t.Errorf("Health().Status = %q, want ok", resp.Status)
	}

	cmdErr := &desktop.CommandError{
		Kind: desktop.ErrKindInvalid,
		Code: "validation",
		Fields: []desktop.FieldError{
			{Field: "id", Reason: "invalid_format"},
		},
	}
	raw, err := json.Marshal(cmdErr)
	if err != nil {
		t.Fatalf("json.Marshal(CommandError) err = %v", err)
	}
	if !strings.Contains(string(raw), "\"kind\":\"invalid\"") {
		t.Errorf("marshaled CommandError = %s, want kind invalid", raw)
	}
	if err := st.Close(context.Background()); err != nil {
		t.Errorf("Close() err = %v, want nil", err)
	}
}
EOF

  write_file_new "$DIR/cmd/desktop/main.go" <<EOF
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"$MODULE/internal/desktop"
)

// AppService is a narrow bound service delegating directly to internal/desktop (DSK-01, DSK-09).
type AppService struct {
	state *desktop.State
}

// Health forwards the health check to internal/desktop.
func (s *AppService) Health(ctx context.Context) (desktop.HealthResponse, error) {
	return s.state.Health(ctx)
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	st, err := desktop.NewState(logger)
	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if closeErr := st.Close(shutdownCtx); closeErr != nil {
			logger.Error("desktop shutdown failed", slog.Any("err", closeErr))
		}
	}()

	svc := &AppService{state: st}
	resp, err := svc.Health(ctx)
	if err != nil {
		return err
	}
	logger.Info("desktop service ready", slog.String("status", resp.Status))
	return nil
}

func main() {
	if err := run(); err != nil {
		slog.Error("desktop exited with error", slog.Any("err", err))
		os.Exit(1)
	}
}
EOF

  if [ ! -d "$DIR/cmd/desktop/migrations" ]; then
    mkdir -p "$DIR/cmd/desktop/migrations" && : > "$DIR/cmd/desktop/migrations/.gitkeep"
    printf '  created cmd/desktop/migrations/.gitkeep\n'
  fi
}

generate_runtime_files() {
  has_app api || has_app worker || return 0
  if [ "$DEFAULT_APP" = api ]; then
    render_template_if_missing Dockerfile "$DIR/Dockerfile"
  else
    render_template_if_missing Dockerfile "$DIR/Dockerfile" \
      -e '/^EXPOSE 8080$/d' -e '/^ENV APP_HTTP_ADDR=/d'
  fi
  render_template_if_missing .dockerignore "$DIR/.dockerignore"
  render_template_if_missing compose.yml "$DIR/compose.yml"
  if [ ! -e "$DIR/.env.example" ]; then
    write_file_new "$DIR/.env.example" <<'EOF'
# Copy to .env (gitignored) and replace placeholder values before running locally.
POSTGRES_PASSWORD=change-me-local-only
APP_DATABASE_URL=postgres://app:change-me-local-only@127.0.0.1:5432/app?sslmode=disable
APP_HTTP_ADDR=127.0.0.1:8080
EOF
  else
    printf '  kept    .env.example (exists)\n'
  fi
}

write_golangci() {
  local extra sub bc agg rel other_sub other_bc other_rel app other_app
  extra="$(block depguard-extra)"
  : > "$extra"

  while IFS='|' read -r sub bc agg; do
    [ -n "$bc" ] || continue
    rel="$(bc_rel_dir "$sub" "$bc")"
    {
      printf '        %s-isolation:\n' "$bc"
      printf '          files:\n'
      printf '            - "**/%s/**/*.go"\n' "$rel"
      printf '          list-mode: lax\n'
      printf '          deny:\n'
      while IFS='|' read -r other_sub other_bc _; do
        [ -n "$other_bc" ] || continue
        [ "$other_bc" = "$bc" ] && [ "$other_sub" = "$sub" ] && continue
        other_rel="$(bc_rel_dir "$other_sub" "$other_bc")"
        printf '            - pkg: %s/%s\n' "$MODULE" "$other_rel"
        printf '              desc: "bounded contexts must not import other bounded contexts (DOM-24, APP-17)"\n'
      done < "$(block bcs)"
      for app in api worker cli desktop; do
        printf '            - pkg: %s/internal/%s\n' "$MODULE" "$app"
        printf '              desc: "bounded contexts must not import app packages (DOM-01)"\n'
      done
    } >> "$extra"
  done < "$(block bcs)"

  for app in $APPS; do
    {
      printf '        %s-isolation:\n' "$app"
      printf '          files:\n'
      printf '            - "**/internal/%s/**/*.go"\n' "$app"
      printf '          list-mode: lax\n'
      printf '          deny:\n'
      for other_app in api worker cli desktop; do
        [ "$other_app" = "$app" ] && continue
        printf '            - pkg: %s/internal/%s\n' "$MODULE" "$other_app"
        printf '              desc: "app packages must not import other app packages (ARC-04)"\n'
      done
      if [ "$app" = desktop ]; then
        printf '            - pkg: github.com/wailsapp/wails\n'
        printf '              desc: "keep Wails runtime imports in cmd/desktop/, not internal/desktop/ (DSK-01)"\n'
      fi
    } >> "$extra"
  done

  render_template .golangci.yml "$DIR/.golangci.yml"
  insert_block "$DIR/.golangci.yml" "{{depguard_extra}}" "$extra"
}

write_agents_docs() {
  local layout docs extra_cmds sub bc agg rel app
  layout="$(block layout)"
  docs="$(block docs)"
  extra_cmds="$(block extra-cmds)"

  {
    printf 'internal/\n'
    [ "$(bc_count)" -ge 2 ] && printf '  %-28s %s\n' "sharedkernel/" "types shared by two or more BCs"
    while IFS='|' read -r sub bc agg; do
      [ -n "$bc" ] || continue
      rel="$(bc_rel_dir "$sub" "$bc")"
      printf '  %-28s %s\n' "${rel#internal/}/" "BC $bc (aggregate $agg): domain/, application/"
    done < "$(block bcs)"
    for app in $APPS; do
      case "$app" in
        api) printf '  %-28s %s\n' "api/" "HTTP API adapter library: config, httpapi/, startup" ;;
        worker) printf '  %-28s %s\n' "worker/" "background worker adapter library: config, runner" ;;
        cli) printf '  %-28s %s\n' "cli/" "CLI adapter library returning error without os.Exit" ;;
        desktop) printf '  %-28s %s\n' "desktop/" "pure Go desktop commands and state (no Wails imports)" ;;
      esac
    done
    if [ -n "$APPS" ]; then
      printf 'cmd/\n'
      for app in $APPS; do
        printf '  %-28s %s\n' "$app/main.go" "thin entrypoint for $app"
      done
    fi
    if has_app api || has_app worker; then
      printf '%-30s %s\n' "migrations/" "versioned SQL migrations (never edit applied files)"
    fi
    printf '%-30s %s\n' "docs/domain/" "one domain-model doc per bounded context"
    printf '%-30s %s\n' "tools/checkrules/" "deterministic architecture, layout, AST, SQL and secret checks"
  } > "$layout"

  : > "$docs"
  while IFS='|' read -r sub bc _; do
    [ -n "$bc" ] || continue
    rel="$(bc_rel_dir "$sub" "$bc")"
    printf '| `docs/domain/%s.md` | Before changing `%s`: vocabulary, invariants, events, use cases |\n' "$bc" "$rel" >> "$docs"
  done < "$(block bcs)"

  : > "$extra_cmds"
  if has_app api || has_app worker; then
    printf '| `docker compose up -d` | Start local Postgres on `127.0.0.1:5432` (copy `.env.example` to `.env` first). |\n' >> "$extra_cmds"
  fi
  for app in $APPS; do
    printf '| `go run ./cmd/%s` | Run the `%s` binary locally. |\n' "$app" "$app" >> "$extra_cmds"
  done

  render_template AGENTS.md "$DIR/AGENTS.md"
  insert_block "$DIR/AGENTS.md" "{{layout}}" "$layout"
  insert_block "$DIR/AGENTS.md" "{{domain_docs}}" "$docs"
  insert_block "$DIR/AGENTS.md" "{{extra_commands}}" "$extra_cmds"
  render_template CLAUDE.md "$DIR/CLAUDE.md"
}

# ---------------------------------------------------------------- create mode

run_create() {
  [ -n "$MODULE" ] || die "--module is required with --create"
  printf '%s' "$MODULE" | grep -qE '^[A-Za-z0-9][A-Za-z0-9._-]*(\/[A-Za-z0-9][A-Za-z0-9._-]*)*$' \
    || die "invalid Go module path '$MODULE'"
  case "$MODULE" in *..* | */ | /*) die "invalid Go module path '$MODULE'" ;; esac
  [ -e "$DIR" ] && die "$DIR already exists; choose a new directory or use --add-bc / --add-app (PRJ-15)"
  [ "$(bc_count)" -ge 1 ] || die "specify at least one bounded context with --bc <name>"
  if [ "$(sub_count)" -eq 1 ]; then
    die "subdomain grouping requires two or more subdomains (PRJ-13); omit the subdomain prefix for flat BCs"
  fi
  if [ "$NO_APPS" -eq 1 ] && [ "$APPS_GIVEN" -eq 1 ]; then
    die "cannot combine --no-apps with --app"
  fi
  if [ "$NO_APPS" -eq 0 ] && [ "$APPS_GIVEN" -eq 0 ]; then
    APPS="api"
  fi

  # Check subdomain vs flat BC name collisions before creating anything.
  local sub
  for sub in $SUBDOMAINS; do
    if printf '%s' "$BC_LINES" | grep -q "^|$sub|"; then
      die "subdomain '$sub' collides with flat bounded context '$sub'"
    fi
  done

  detect_go_version
  PROJECT="$(basename "$MODULE")"
  if has_app api; then DEFAULT_APP=api
  elif has_app worker; then DEFAULT_APP=worker
  elif has_app cli; then DEFAULT_APP=cli
  else DEFAULT_APP=desktop
  fi

  mkdir -p "$(dirname "$DIR")" || die "cannot create parent directory of $DIR"
  mkdir "$DIR" || die "cannot create $DIR"
  CREATED_DIR="$DIR"
  printf 'scaffolding %s (%s) in %s\n' "$PROJECT" "$MODULE" "$DIR"

  write_file_new "$DIR/go.mod" <<EOF
module $MODULE

go $GO_LANG_VERSION

toolchain go$GO_TOOLCHAIN_VERSION
EOF
  : > "$DIR/go.sum"
  printf '  created go.sum\n'

  render_template .gitignore "$DIR/.gitignore"
  render_template ci.yml "$DIR/.github/workflows/ci.yml"
  render_template checkrules-main.go "$DIR/tools/checkrules/main.go"
  render_template checkrules-test.go "$DIR/tools/checkrules/main_test.go"
  write_golangci

  local count style kernel_import kernel_pkg
  count="$(bc_count)"
  if [ "$count" -ge 2 ]; then
    generate_sharedkernel
    style=multi
    kernel_import="$MODULE/internal/sharedkernel"
    kernel_pkg="sharedkernel"
  else
    style=single
    local first_sub first_bc
    first_sub="$(printf '%s' "$BC_LINES" | head -n 1 | cut -d'|' -f1)"
    first_bc="$(printf '%s' "$BC_LINES" | head -n 1 | cut -d'|' -f2)"
    kernel_import="$MODULE/$(bc_rel_dir "$first_sub" "$first_bc")/domain"
    kernel_pkg="domain"
  fi

  local bc agg
  while IFS='|' read -r sub bc agg; do
    [ -n "$bc" ] || continue
    generate_bc "$sub" "$bc" "$agg" "$style"
  done < "$(block bcs)"

  local app
  for app in $APPS; do
    case "$app" in
      api) generate_api_app "$kernel_import" "$kernel_pkg" 1 ;;
      worker) generate_worker_app ;;
      cli) generate_cli_app ;;
      desktop) generate_desktop_app ;;
    esac
  done

  generate_runtime_files
  write_agents_docs

  CREATED_DIR=""
  printf '\ndone. Next:\n  cd %q && test -z "$(gofmt -l .)" && go vet ./... && go run ./tools/checkrules && go test -race ./...\n' "$DIR"
}

# ---------------------------------------------------------------- add mode

discover_existing_bcs() { # prints "rel|name" per line
  local d rel base parent
  [ -d "$DIR/internal" ] || return 0
  find "$DIR/internal" -mindepth 2 -maxdepth 3 -type d -name domain 2>/dev/null | LC_ALL=C sort | while IFS= read -r d; do
    rel="${d#"$DIR"/}"
    rel="${rel%/domain}"
    base="$(basename "$rel")"
    parent="$(basename "$(dirname "$rel")")"
    case "$base" in sharedkernel | api | worker | cli | desktop) continue ;; esac
    case "$parent" in sharedkernel | api | worker | cli | desktop) continue ;; esac
    printf '%s|%s\n' "$rel" "$base"
  done
}

run_add() {
  [ -f "$DIR/go.mod" ] || die "$DIR is not a Go module (missing go.mod)"
  MODULE="$(awk '$1 == "module" { print $2; exit }' "$DIR/go.mod")"
  [ -n "$MODULE" ] || die "module directive not found in $DIR/go.mod"
  PROJECT="$(basename "$MODULE")"
  detect_go_version

  discover_existing_bcs > "$(block existing-bcs)"
  local existing_count
  existing_count="$(grep -c '|' "$(block existing-bcs)" || true)"

  # Validate all targets BEFORE creating any file (PRJ-15).
  local sub bc agg rel app
  while IFS='|' read -r sub bc agg; do
    [ -n "$bc" ] || continue
    rel="$(bc_rel_dir "$sub" "$bc")"
    [ -e "$DIR/$rel" ] && die "refusing to overwrite existing $rel (PRJ-15)"
    [ -e "$DIR/docs/domain/$bc.md" ] && die "refusing to overwrite existing docs/domain/$bc.md (PRJ-15)"
    if [ -n "$sub" ] && [ -d "$DIR/internal/$sub/domain" ]; then
      die "subdomain '$sub' collides with existing bounded context internal/$sub"
    fi
    if [ -z "$sub" ] && [ -d "$DIR/internal/$bc" ]; then
      die "refusing to overwrite existing internal/$bc (PRJ-15)"
    fi
    if cut -d'|' -f2 "$(block existing-bcs)" | grep -Fxq "$bc"; then
      die "bounded context '$bc' already exists in this module (PRJ-15)"
    fi
  done < "$(block bcs)"

  for app in $APPS; do
    [ -e "$DIR/internal/$app" ] && die "refusing to overwrite existing internal/$app (PRJ-15)"
    [ -e "$DIR/cmd/$app" ] && die "refusing to overwrite existing cmd/$app (PRJ-15)"
  done

  local new_bcs total_bcs need_kernel=0 style=single kernel_import="" kernel_pkg=""
  new_bcs="$(bc_count)"
  total_bcs=$((existing_count + new_bcs))

  if [ -d "$DIR/internal/sharedkernel" ]; then
    style=multi
    kernel_import="$MODULE/internal/sharedkernel"
    kernel_pkg="sharedkernel"
  elif [ "$total_bcs" -ge 2 ]; then
    style=multi
    need_kernel=1
    kernel_import="$MODULE/internal/sharedkernel"
    kernel_pkg="sharedkernel"
  elif [ "$new_bcs" -eq 1 ]; then
    style=single
    local fsub fbc
    fsub="$(printf '%s' "$BC_LINES" | head -n 1 | cut -d'|' -f1)"
    fbc="$(printf '%s' "$BC_LINES" | head -n 1 | cut -d'|' -f2)"
    kernel_import="$MODULE/$(bc_rel_dir "$fsub" "$fbc")/domain"
    kernel_pkg="domain"
  elif [ "$existing_count" -eq 1 ]; then
    local erel
    erel="$(head -n 1 "$(block existing-bcs)" | cut -d'|' -f1)"
    kernel_import="$MODULE/$erel/domain"
    kernel_pkg="domain"
  elif has_app api; then
    die "adding api requires at least one bounded context or internal/sharedkernel; pass --add-bc first"
  fi

  if has_app api || [ -d "$DIR/internal/api" ]; then DEFAULT_APP=api
  elif has_app worker || [ -d "$DIR/internal/worker" ]; then DEFAULT_APP=worker
  elif has_app cli || [ -d "$DIR/internal/cli" ]; then DEFAULT_APP=cli
  else DEFAULT_APP=desktop
  fi

  printf 'adding to %s (%s)\n' "$DIR" "$MODULE"
  [ "$need_kernel" -eq 1 ] && generate_sharedkernel

  while IFS='|' read -r sub bc agg; do
    [ -n "$bc" ] || continue
    generate_bc "$sub" "$bc" "$agg" "$style"
  done < "$(block bcs)"

  for app in $APPS; do
    case "$app" in
      api) generate_api_app "$kernel_import" "$kernel_pkg" 0 ;;
      worker) generate_worker_app ;;
      cli) generate_cli_app ;;
      desktop) generate_desktop_app ;;
    esac
  done

  generate_runtime_files

  printf '\nExisting files were not modified (PRJ-15). Apply these follow-ups by hand:\n'
  if [ "$new_bcs" -gt 0 ]; then
    printf '* .golangci.yml: add depguard isolation rules for each new bounded context.\n'
    printf '* AGENTS.md: add each new internal/ tree and docs/domain/<bc>.md to Layout and Docs map.\n'
  fi
  if [ "$need_kernel" -eq 1 ]; then
    printf '* First bounded context: migrate its local ValidationError, InfraError and UUID to %s/internal/sharedkernel when ready.\n' "$MODULE"
  fi
  if [ -n "$APPS" ]; then
    printf '* .golangci.yml: add depguard app-isolation rules for each new app (%s).\n' "$APPS"
    printf '* AGENTS.md: list each new app in Commands and Layout.\n'
  fi
  if [ -d "$DIR/internal/api" ] && { [ "$new_bcs" -gt 0 ] || has_app api; }; then
    printf '* internal/api/httpapi/problem.go: add exhaustive From<Agg>Error mappers for each bounded context the API uses.\n'
  fi
  printf '\nVerify with:\n  cd %q && test -z "$(gofmt -l .)" && go vet ./... && go run ./tools/checkrules && go test -race ./...\n' "$DIR"
}

# ---------------------------------------------------------------- argument parsing

while [ "$#" -gt 0 ]; do
  case "$1" in
    --create | --module | --bc | --app | --add-bc | --add-app | --subdomain | --dir | --go-version)
      [ "$#" -ge 2 ] || die "$1 requires a value"
      case "$2" in "" | --*) die "$1 requires a value" ;; esac
      case "$2" in *$'\n'* | *$'\r'*) die "$1 must be on one line" ;; esac
      ;;
  esac
  case "$1" in
    --create)
      [ "$MODE" = add ] && die "cannot combine --create with --add-bc or --add-app"
      MODE=create
      DIR="$2"
      shift 2
      ;;
    --module)
      MODULE="$2"
      shift 2
      ;;
    --bc)
      add_bc_spec "$2" ""
      shift 2
      ;;
    --app)
      add_app_name "$2"
      shift 2
      ;;
    --no-apps)
      NO_APPS=1
      shift
      ;;
    --add-bc)
      [ "$MODE" = create ] && die "cannot combine --add-bc with --create"
      MODE=add
      RAW_ADD_BCS="${RAW_ADD_BCS}${2}
"
      shift 2
      ;;
    --subdomain)
      ADD_SUBDOMAIN="$2"
      shift 2
      ;;
    --add-app)
      [ "$MODE" = create ] && die "cannot combine --add-app with --create"
      MODE=add
      add_app_name "$2"
      shift 2
      ;;
    --dir)
      DIR="$2"
      shift 2
      ;;
    --go-version)
      GO_VERSION="$2"
      shift 2
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      die "unknown argument '$1' (see --help)"
      ;;
  esac
done

[ -n "$MODE" ] || die "choose a mode: --create <dir>, --add-bc <name> or --add-app <kind> (see --help)"

if [ "$MODE" = create ]; then
  [ -n "$ADD_SUBDOMAIN" ] && die "--subdomain applies to --add-bc; with --create use --bc <subdomain>/<bc>"
  [ -n "$DIR" ] || die "--create requires a target directory"
else
  [ -n "$MODULE" ] && die "--module is only valid with --create"
  [ "$NO_APPS" -eq 1 ] && die "--no-apps is only valid with --create"
  [ -n "$DIR" ] || DIR="."
  if [ -n "$RAW_ADD_BCS" ]; then
    while IFS= read -r spec; do
      [ -n "$spec" ] || continue
      case "$spec" in
        */*) add_bc_spec "$spec" "" ;;
        *) add_bc_spec "$spec" "$ADD_SUBDOMAIN" ;;
      esac
    done <<EOF
$RAW_ADD_BCS
EOF
  elif [ -n "$ADD_SUBDOMAIN" ]; then
    die "--subdomain requires --add-bc"
  fi
fi

case "$DIR" in
  /*) ;;
  .) DIR="$(pwd -P)" ;;
  *) DIR="$(pwd -P)/$DIR" ;;
esac
DIR="${DIR%/}"

printf '%s' "$BC_LINES" > "$(block bcs)"

if [ "$MODE" = create ]; then
  run_create
else
  run_add
fi
