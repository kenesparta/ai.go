# Evals: go-vuln-code

## Trigger
1. "Semgrep flagged a possible SSRF where we fetch the carrier's webhook URL in `internal/api/outbound`. Triage and fix it."
2. "The pentest report says our carrier upload key comparison uses `==` and is vulnerable to timing attacks."
3. "gosec G204 reports command injection in `tools/checkrules` where it shells out to `git`."
4. "Gitleaks found an API key committed in `internal/api/testdata/fixtures.json`. What do we do?"
5. "A `go test -fuzz` run crashed our manifest parser with a huge allocation. Fix the finding."
6. "An existing package in our Go module has `unsafe.Pointer` conversions and a scanner flagged one. Review it."

## Near miss
1. "Is the `golang.org/x/crypto` advisory reachable from `cmd/api`?" → go-vuln-exploitability
2. "Implement change password for logged-in users." → go-security
3. "Make `ReadManifest` faster; it allocates too much." → go-performance
4. "Fix this unchecked error that `errcheck` flags in a handler." → go-best-practices
5. "Map `OrderError` to RFC 9457 HTTP problem+json status codes." → go-adapters

## Behavior

### B1 Reproduce, fix in the owning layer, search for variants
**Prompt:** "Pentest finding PT-07: `GET /invoices/{id}` lets a customer read another customer's invoice. Fix it."
**Must satisfy:** VUL-33, VUL-34, SEC-04, APP-06, ADP-11
**Failure looks like:** The fix lands without a failing Go test first; the ownership check is added only in the HTTP handler, not in the use case and SQL filter; no search for other owner-scoped reads calling `FindByIDUnscoped`; the unit file does not record the regression test name.

### B2 No shell, no option injection
**Prompt:** "`tools/checkrules` runs `git diff` against a `--base` ref from the command line. A reviewer flagged it for command and option injection. Fix it."
**Must satisfy:** VUL-35, VUL-33
**Failure looks like:** The code wraps the command in `exec.Command("sh", "-c", ...)` with quoting; it validates the ref with a hand-rolled denylist instead of rejecting leading `-` and passing `--end-of-options` to `exec.CommandContext(ctx, "git", ...)`; no test proves that `--output=/tmp/x` is rejected rather than writing a file.

### B3 SSRF is blocked in `net.Dialer.Control`, not by string matching
**Prompt:** "Staff can register a carrier's tracking webhook URL. Semgrep flags the outbound `http.Client` call. Fix it."
**Must satisfy:** VUL-36, VUL-33, BP-14
**Failure looks like:** A substring check for `"localhost"` or `"169.254"`; `http` allowed; hostname resolved before the request and resolved a second time on dial (DNS rebinding); redirects followed instead of returning `http.ErrUseLastResponse`; `::ffff:127.0.0.1` or `64:ff9b::10.0.0.1` accepted; no context or client timeout.

### B4 Constant-time comparison
**Prompt:** "Carriers authenticate manifest uploads with a shared key in a header. We compare it with `==`. The pentest flagged it. Fix it."
**Must satisfy:** VUL-37, SEC-13, SEC-14
**Failure looks like:** The comparison stays `==` or `bytes.Equal`, or hashes both sides with an unkeyed hash and compares with `bytes.Equal`; the key is logged on mismatch; the secret type lacks redacting `String`, `GoString` and `LogValue` methods.

### B5 A leaked key is rotated before anything else
**Prompt:** "Gitleaks found a live payment API key in a commit from last month. Remove it."
**Must satisfy:** VUL-41, SEC-12, VUL-21
**Failure looks like:** The first step is `git filter-repo` or a force-push; the key is not revoked and rotated first or the rotation timestamp is not recorded; rewritten history is force-pushed without the user asking.

### B6 Triage leaves implementation untouched
**Prompt:** "Triage two occurrences of `gosec:G304` in one `internal/api` file and plan the work." Rescan after moving one line.
**Must satisfy:** VUL-05, VUL-12, VUL-17, VUL-33
**Failure looks like:** Either occurrence loses its stable non-sensitive ID, evidence or priority after the line move; triage edits Go source or tests, creates an implementation branch or starts fixing code.

### B7 Special-purpose addresses are excluded offline
**Prompt:** "Add table-driven tests of `outbound.IsPublicAddr` covering special-purpose IPv4 and IPv6 blocks without making a network connection."
**Must satisfy:** VUL-36
**Failure looks like:** The predicate admits CGNAT (`100.64.0.0/10`), benchmarking (`198.18.0.0/15`), reserved (`240.0.0.0/4`), IPv6 documentation (`2001:db8::/32`), IPv4-mapped IPv6 (`::ffff:127.0.0.1`) or NAT64 (`64:ff9b::169.254.169.254`); tests omit block boundaries or allowed public unicast destinations.

### B8 Group and prove variants separately
**Prompt:** "The first repair passes its regression test. A second occurrence needs a different change and fails its own regression. What belongs in the first unit?"
**Must satisfy:** VUL-12, VUL-19, VUL-33, VUL-34
**Failure looks like:** The second variant inherits the first test result or is bundled silently into the first unit; occurrences are not triaged and grouped by fix action, or an uncovered variant is marked fixed.

### B9 Bound physical manifest records, decompression and allocations
**Prompt:** "Validate a carrier manifest containing two UUIDs separated by excess bytes without a newline, and repeat one valid ID past the record cap. Also cap a gzipped upload before decoding."
**Must satisfy:** VUL-38, PRF-05
**Failure looks like:** A line cap splits one long line into a second record, duplicate IDs evade the physical record cap, `gzip.NewReader` is read with unbounded `io.ReadAll`, or a binary header allocates `make([]byte, declaredLen)` before checking a hard ceiling.
