# Vulnerability classes

The code-level vulnerability classes that no layer skill owns, each with a Bad and a Good example. The Good examples are excerpts of `model/`.

Contents:

- [VUL-35 No shell, no option injection](#vul-35-no-shell-no-option-injection)
- [VUL-36 Outbound URLs are resolved and checked](#vul-36-outbound-urls-are-resolved-and-checked)
- [VUL-37 Constant-time comparison](#vul-37-constant-time-comparison)
- [VUL-38 Bounded decoding](#vul-38-bounded-decoding)
- [VUL-39 Linear-time matching and bounded patterns](#vul-39-linear-time-matching-and-bounded-patterns)
- [VUL-40 Isolate and verify unsafe and cgo](#vul-40-isolate-and-verify-unsafe-and-cgo)
- [Pitfalls](#pitfalls)

## VUL-35 No shell, no option injection

A shell re-parses its command line, so quotes, `;`, `$( )` and globs in input become commands. Even without a shell, an input starting with `-` is parsed as a flag: `git diff --output=<file>` writes an arbitrary file, and other tools have flags that execute commands.

**Bad**

```go
func changedMigrations(ctx context.Context, baseRef string) ([]byte, error) {
	// Command injection if baseRef contains "; rm -rf ~" (gosec G204).
	cmd := exec.CommandContext(ctx, "sh", "-c", fmt.Sprintf("git diff --name-only %s -- migrations/", baseRef))
	return cmd.CombinedOutput()
}
```

**Good**: excerpt from `model/tools/checkrules/main.go`. Reject leading `-` and pass `--end-of-options` before the revision, with a fixed binary name and explicit arguments:

```go
func checkAppliedMigrations(ctx context.Context, root, baseRef string) ([]Finding, error) {
	if strings.TrimSpace(baseRef) == "" || strings.HasPrefix(baseRef, "-") {
		return nil, fmt.Errorf("invalid base revision %q", baseRef)
	}
	//nolint:gosec // fixed git binary with --end-of-options and rejected leading '-' above (VUL-35)
	cmd := exec.CommandContext(ctx, "git", "diff", "--no-renames", "--name-only", "--diff-filter=DMT", "--end-of-options", baseRef, "HEAD", "--", "migrations/", "cmd/desktop/migrations/")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git diff against %q failed: %w (%s)", baseRef, err, strings.TrimSpace(string(out)))
	}
	var findings []Finding
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		findings = append(findings, Finding{
			Rule: "ADP-18",
			Path: line,
			Msg:  "applied migration was edited, renamed or deleted; restore it and add a new migration",
		})
	}
	return findings, nil
}
```

For tools other than `git`, place `--` before input-derived operands, or reject values starting with `-` when the tool does not support `--`. Keep the program name constant or from trusted configuration, never from input.

## VUL-36 Outbound URLs are resolved and checked

String checks on URLs fail against `http://0x7f.1/`, `http://[::ffff:127.0.0.1]/`, DNS rebinding to `10.0.0.5`, and redirects to `http://169.254.169.254/`. Validate scheme and host before the call, enforce the IP policy inside `net.Dialer.Control` on the exact resolved address being dialed, and refuse redirects.

**Bad**

```go
func isAllowedWebhook(rawURL string) bool {
	return !strings.Contains(rawURL, "localhost") &&
		!strings.Contains(rawURL, "127.0.0.1") &&
		!strings.Contains(rawURL, "169.254")
}
```

**Good**: excerpt from `model/internal/api/outbound/outbound.go`. `ValidateTarget` requires `https`, no userinfo and an allowlisted host; `NewSafeClient` validates every dialed IP in `net.Dialer.Control` with `IsPublicAddr` (`net/netip.Addr`), disables proxies and stops redirects with `http.ErrUseLastResponse`:

```go
func ValidateTarget(rawURL string, allowedHosts map[string]struct{}) (*url.URL, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || u.User != nil {
		return nil, ErrInvalidTarget
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return nil, ErrSchemeNotHTTPS
	}
	host := strings.ToLower(u.Hostname())
	if _, ok := allowedHosts[host]; !ok {
		return nil, ErrHostNotAllowed
	}
	return u, nil
}
```

```go
func NewSafeClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_ string, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("outbound split host/port: %w", err)
			}
			addr, err := netip.ParseAddr(host)
			if err != nil || !IsPublicAddr(addr) {
				return ErrNonPublicIP
			}
			return nil
		},
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          50,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		Proxy:                 nil,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
```

`outbound.IsPublicAddr` calls `addr.Unmap()` so IPv4-mapped IPv6 addresses (`::ffff:127.0.0.1`) follow IPv4 rules, inspects embedded IPv4 addresses inside well-known NAT64 (`64:ff9b::/96`), and rejects loopback, private, link-local, multicast, unspecified, CGNAT (`100.64.0.0/10`), documentation, benchmarking and reserved IANA ranges (covered offline by table tests in `outbound_test.go`). When user-supplied hosts must be permitted, drop only the host allowlist and keep every other check plus network egress filtering.

## VUL-37 Constant-time comparison

`==` on `string` and `bytes.Equal` return at the first differing byte, leaking how many leading bytes matched through timing differences.

**Bad**

```go
func carrierKeyMatches(provided, expected []byte) bool {
	return bytes.Equal(provided, expected) // early exit leaks matching prefix
}
```

**Good**: excerpt from `model/internal/api/manifest/manifest.go`:

```go
// CarrierKeyMatches compares carrier upload keys in constant time (VUL-37).
func CarrierKeyMatches(provided, expected []byte) bool {
	if len(expected) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare(provided, expected) == 1
}
```

For MACs and webhook signatures, call `hmac.Equal(sig, expectedSig)` (as in `internal/api/auth/auth.go`). Never compare hex strings with `==`. Verify passwords with Argon2id (SEC-07) and JWTs with algorithm-pinned library verification (SEC-10).

## VUL-38 Bounded decoding

A length header, line without a newline, repeated duplicate entries or a compressed stream lets a tiny payload trigger gigabytes of allocation. Cap bytes and record counts at the reader before allocating.

**Bad**

```go
func readFrame(r io.Reader) ([]byte, error) {
	var n uint32
	if err := binary.Read(r, binary.BigEndian, &n); err != nil {
		return nil, err
	}
	buf := make([]byte, n) // 4 GiB allocated from a 4-byte header
	_, err := io.ReadFull(r, buf)
	return buf, err
}
```

**Good**: excerpt from `model/internal/api/manifest/manifest.go`. It caps total bytes with `io.LimitedReader`, caps line length in `bufio.Scanner`, counts physical records before deduplication and rejects truncated input at the byte limit:

```go
func ReadManifest(r io.Reader) ([]domain.OrderID, error) {
	limited := &io.LimitedReader{R: r, N: MaxReadBytes + 1}
	scanner := bufio.NewScanner(limited)
	scanner.Buffer(make([]byte, 0, MaxLineBytes), MaxLineBytes)

	seen := make(map[domain.OrderID]struct{})
	var ids []domain.OrderID
	records := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		records++
		if records > MaxIDs {
			return nil, ErrTooManyRecords
		}
		id, err := domain.ParseOrderID(line)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return nil, ErrRecordTooLong
		}
		return nil, err
	}
	if limited.N == 0 {
		return nil, ErrManifestLimit
	}
	return ids, nil
}
```

For HTTP bodies, wrap `r.Body` with `http.MaxBytesReader` (ADP-03). For compressed payloads, bound the decompressed stream itself: wrap `gzip.NewReader` in `io.LimitReader(gz, maxBytes+1)` and fail if `int64(len(data)) > maxBytes`, mirroring `storage.InvoiceStore.ReadBounded` (SEC-23). Cap collection sizes and JSON nesting depth when using custom decoders.

## VUL-39 Linear-time matching and bounded patterns

Backtracking regex engines (`regexp2`, PCRE bindings) suffer exponential CPU spikes on crafted inputs. Go's stdlib `regexp` implements RE2 (linear time in input length), yet compiling an unbounded user-supplied pattern still wastes CPU and memory.

**Bad**

```go
func matchesFilter(pattern, text string) (bool, error) {
	// Unbounded pattern compilation per request, or worse, a backtracking third-party engine.
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false, err
	}
	return re.MatchString(text), nil
}
```

**Good**: use literal matching whenever regex syntax is unnecessary; when user patterns are required, cap both pattern and input sizes and stay on stdlib `regexp`:

```go
const (
	maxFilterPatternBytes = 128
	maxFilterTextBytes    = 4096
)

func matchesLiteral(needle, haystack string) bool {
	return strings.Contains(strings.ToLower(haystack), strings.ToLower(needle))
}

func matchesBoundedRegex(pattern, text string) (bool, error) {
	if len(pattern) > maxFilterPatternBytes || len(text) > maxFilterTextBytes {
		return false, errors.New("filter input exceeds limit")
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false, err
	}
	return re.MatchString(text), nil
}
```

Compile static patterns once at package scope with `regexp.MustCompile` (BP-10).

## VUL-40 Isolate and verify unsafe and cgo

`depguard` in `.golangci.yml` and `tools/checkrules` ban `unsafe` by default, and pure-Go packages (such as `modernc.org/sqlite`) avoid unnecessary `cgo`. Prefer removing `unsafe` first: `encoding/binary`, `math.Float64bits` and stdlib slicing replace most legacy pointer casts.

**Bad**

```go
func decodeUint32(b []byte) uint32 {
	// Unchecked bounds and unaligned pointer cast bypassing Go memory safety.
	return *(*uint32)(unsafe.Pointer(&b[0]))
}
```

**Good**: replace with safe stdlib code:

```go
func decodeUint32(b []byte) (uint32, error) {
	if len(b) < 4 {
		return 0, io.ErrUnexpectedEOF
	}
	return binary.LittleEndian.Uint32(b[:4]), nil
}
```

When an existing codebase legitimately requires `unsafe` (such as an OS syscall wrapper), isolate it in one small function whose doc comment states the exact `unsafe.Pointer` validity rule being upheld, justify the narrow `//nolint:depguard // <reason>` (BP-20), and verify its tests with `go vet -unsafeptr ./...` and `go test -race ./...` (which enables Go's `checkptr` runtime pointer checks).

## Pitfalls

- Escaping or quoting input for `sh -c` instead of removing the shell (VUL-35).
- Checking the resolved IP before calling `http.Client.Do` without `net.Dialer.Control`, allowing DNS rebinding on the second lookup (VUL-36).
- Following HTTP redirects from a validated webhook URL (VUL-36).
- Hashing both secrets with an unkeyed SHA-256 and comparing digests with `bytes.Equal`; timing still leaks the hash prefix. Use `subtle.ConstantTimeCompare` or `hmac.Equal` (VUL-37).
- Capping compressed upload bytes while leaving `gzip.NewReader` output unbounded (VUL-38).
- Pulling in `regexp2` or PCRE for user-supplied filters instead of `strings.Contains` or bounded stdlib `regexp` (VUL-39).
- Leaving an `unsafe.Pointer` cast in place when `encoding/binary` solves it safely (VUL-40).
