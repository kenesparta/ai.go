# Types

Contents:

- [BP-05 Typed constants and defined types over bools and strings](#bp-05-typed-constants-and-defined-types-over-bools-and-strings)
- [BP-06 Explicit absence with bool or pointer](#bp-06-explicit-absence-with-bool-or-pointer)
- [BP-07 Checked integer conversions and consistent widths](#bp-07-checked-integer-conversions-and-consistent-widths)
- [BP-08 Measure text in runes and validate UTF-8](#bp-08-measure-text-in-runes-and-validate-utf-8)
- [BP-09 One bad element rejects the collection](#bp-09-one-bad-element-rejects-the-collection)
- [BP-10 Compile regexes and lookup tables once](#bp-10-compile-regexes-and-lookup-tables-once)
- [Pitfalls](#pitfalls)

## BP-05 Typed constants and defined types over bools and strings

A `bool` parameter reads as `true` at the call site, and a raw `string` mode accepts typos. Define a typed constant set (`type ExportFormat string`) so callers see named values and `exhaustive` checks every `switch`.

Use defined types (`type OrderID struct { value sharedkernel.UUID }`), never type aliases (`type OrderID = sharedkernel.UUID`), when separating distinct domain concepts. An alias is identical to its underlying type, so swapping `OrderID` and `UserID` compiles silently.

**Bad**

```go
type ExportJob struct {
	Format    string // "csv" | "json" | "CSV" | "jsno"
	Compress  bool
	BatchSize int // 0 causes divide-by-zero or infinite loop
}

func ExportFilename(job ExportJob) string {
	ext := "json"
	if job.Format == "csv" {
		ext = "csv"
	}
	if job.Compress {
		return "orders." + ext + ".gz"
	}
	return "orders." + ext
}
```

**Good**

```go
type ExportFormat string

const (
	FormatCSV  ExportFormat = "csv"
	FormatJSON ExportFormat = "json"
)

type Compression string

const (
	CompressionNone Compression = "none"
	CompressionGzip Compression = "gzip"
)

func ExportFilename(format ExportFormat, comp Compression) (string, error) {
	switch format {
	case FormatCSV:
		if comp == CompressionGzip {
			return "orders.csv.gz", nil
		}
		return "orders.csv", nil
	case FormatJSON:
		if comp == CompressionGzip {
			return "orders.json.gz", nil
		}
		return "orders.json", nil
	}
	return "", sharedkernel.ValidationError{Field: "format", Reason: "invalid_value"}
}
```

## BP-06 Explicit absence with bool or pointer

Overloading `""`, `0`, `-1`, or `time.Unix(0, 0)` to mean "absent" forces every caller to remember the convention and makes a real zero or empty value ambiguous. Return `(T, bool)` for lookups, use `*T` (`*time.Time`, `*domain.OrderStatus`) for optional struct fields, and check `IsZero()` on domain VOs whose zero value is explicitly invalid (DOM-02).

**Bad**

```go
type ShippingInfo struct {
	ShippedAt time.Time // Unix epoch until shipped
}

func IsShipped(info ShippingInfo) bool {
	return !info.ShippedAt.Equal(time.Unix(0, 0))
}
```

**Good**: matches `Order.ShippedAt() *time.Time` and `OrderFilter.Status *domain.OrderStatus`.

```go
type ShippingInfo struct {
	Status    domain.OrderStatus
	ShippedAt *time.Time
}

func IsShipped(info ShippingInfo) bool {
	return info.ShippedAt != nil
}

func FindLine(o *domain.Order, sku domain.SKU) (domain.OrderLine, bool) {
	for _, line := range o.Lines() {
		if line.SKU() == sku {
			return line, true
		}
	}
	return domain.OrderLine{}, false
}
```

## BP-07 Checked integer conversions and consistent widths

Converting `int64` to `int32` or `int` to `uint64` silently truncates or wraps negative values (`gosec` G115). Keep one integer width per concept end to end: `Money` cents are `int64`, `Quantity` and `PageRequest` bounds are `int32`. Whenever a narrowing or sign-changing conversion cannot be avoided (such as parsing a query parameter or converting a slice length), check both bounds before casting.

**Bad**

```go
func ParsePageBounds(rawLimit, rawOffset int64) (sharedkernel.PageRequest, error) {
	// Values above math.MaxInt32 wrap negative on 64-bit platforms (gosec G115).
	return sharedkernel.NewPageRequest(int32(rawLimit), int32(rawOffset))
}
```

**Good**

```go
func ParsePageBounds(rawLimit, rawOffset int64) (sharedkernel.PageRequest, error) {
	if rawLimit < 0 || rawLimit > math.MaxInt32 {
		return sharedkernel.PageRequest{}, sharedkernel.ValidationError{Field: "limit", Reason: "out_of_range"}
	}
	if rawOffset < 0 || rawOffset > math.MaxInt32 {
		return sharedkernel.PageRequest{}, sharedkernel.ValidationError{Field: "offset", Reason: "out_of_range"}
	}
	return sharedkernel.NewPageRequest(int32(rawLimit), int32(rawOffset))
}
```

## BP-08 Measure text in runes and validate UTF-8

`len(s)` counts UTF-8 bytes, not characters: `"Zürich"` has 6 runes and 7 bytes. Slicing `s[:n]` cuts through the middle of a multi-byte rune and produces corrupted UTF-8. Validate `utf8.ValidString(s)`, count user-facing limits with `utf8.RuneCountInString(s)`, and truncate by iterating runes with `for i := range s`.

**Bad**

```go
func PreviewNote(note string) string {
	if len(note) > 20 {
		return note[:20] // splits multi-byte runes such as "ñ" or "ã"
	}
	return note
}
```

**Good**

```go
func PreviewNote(note string, maxRunes int) (string, error) {
	if !utf8.ValidString(note) {
		return "", sharedkernel.ValidationError{Field: "note", Reason: "invalid_utf8"}
	}
	count := 0
	for i := range note {
		if count == maxRunes {
			return note[:i], nil
		}
		count++
	}
	return note, nil
}

func IsNoteTooLong(note string, maxRunes int) bool {
	return utf8.RuneCountInString(note) > maxRunes
}
```

## BP-09 One bad element rejects the collection

Skipping invalid input rows with `continue` hides data loss: the caller gets a success response while one line quietly vanished. Fail the whole collection on the first invalid element, or collect every `sharedkernel.ValidationError` and return them all together (ADP-29, in the `go-adapters` skill).

**Bad**

```go
func ParseSKUs(raw []string) []domain.SKU {
	out := make([]domain.SKU, 0, len(raw))
	for _, s := range raw {
		sku, err := domain.ParseSKU(s)
		if err != nil {
			continue // silently drops bad SKUs
		}
		out = append(out, sku)
	}
	return out
}
```

**Good**

```go
func ParseSKUs(raw []string) ([]domain.SKU, error) {
	out := make([]domain.SKU, 0, len(raw))
	for _, s := range raw {
		sku, err := domain.ParseSKU(s)
		if err != nil {
			return nil, err
		}
		out = append(out, sku)
	}
	return out, nil
}
```

## BP-10 Compile regexes and lookup tables once

Compiling a regular expression or rebuilding a static map inside a handler or loop wastes allocations and CPU on every call. Compile constant patterns once at package scope with `regexp.MustCompile` (covered by a unit test) and keep read-only lookup maps unexported at package scope.

**Bad**

```go
func CountryName(code string) (string, bool) {
	countries := map[string]string{"PE": "Peru", "ES": "Spain"} // rebuilt per call
	name, ok := countries[code]
	return name, ok
}

func IsPostalCode(raw string) bool {
	return regexp.MustCompile(`^[0-9]{5}$`).MatchString(raw) // compiled per call
}
```

**Good**

```go
var (
	postalCodeRe = regexp.MustCompile(`^[0-9]{5}$`)
	countryNames = map[string]string{
		"PE": "Peru",
		"ES": "Spain",
	}
)

func CountryName(code string) (string, bool) {
	name, ok := countryNames[code]
	return name, ok
}

func IsPostalCode(raw string) bool {
	return postalCodeRe.MatchString(raw)
}
```

## Pitfalls

- Adding a third state to a `bool` flag turns one field into two booleans with an illegal combination (BP-05).
- Declaring `type OrderID = sharedkernel.UUID` lets `CancelOrder(userID, orderID)` compile with swapped arguments (BP-05).
- Casting `int32(len(items))` without an upper bound check triggers `gosec` G115 on unbounded slices; validate `len(items) <= domain.MaxOrderLines` first (BP-07).
- Validating `len(s) <= 80` in Go while Postgres stores `VARCHAR(80)` (characters) rejects valid accented names (BP-08).
- Exposing a package-level lookup `map` directly allows any package to mutate it concurrently and trigger a fatal map-write race (BP-10, BP-17).
