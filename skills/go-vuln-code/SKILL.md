---
name: go-vuln-code
description: Triages and fixes security findings in a Go module's own code. Use when gosec, CodeQL, Semgrep, a pentest, a fuzzer or a secret scanner reports SSRF, command injection, timing comparisons, unbounded decoding, ReDoS, unsafe blocks or a leaked key. Use go-security to design auth features.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Go code findings

Takes a finding in the module's own Go code, whatever reported it (`gosec`, CodeQL, Semgrep, a commercial SAST, a pentest report, a `go test -fuzz` crash, a `-race` failure or a secret scanner), traces its evidence and, when asked to fix it, adds a regression test and changes the owning layer. It owns the vulnerability classes that no layer skill covers; for the rest it cites the layer skill's rule: authorization, credentials, `os.Root` paths and secrets (`go-security`), panics and errors (`go-best-practices`), SQL and request limits (`go-adapters`). Precedence: the shared conventions, then this skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## Rules

### Process
- **VUL-33** Reproduce a code finding as a failing Go test (unit, HTTP, `Fuzz*` or `-race` reproducer) before fixing it, and keep the test as the regression test. A trace disproving a scanner claim supports a `false-positive` case; failure to reproduce alone leaves an evidence gap. A fix without a failing test cannot prove it fixed anything. [→ details](references/findings.md#vul-33-reproduce-first)
- **VUL-34** Fix in the layer that owns the code, under that layer's rule (BP-02 panics and unchecked errors, ADP-14 SQL, ADP-03 request caps, SEC-04 ownership, SEC-16 uploads, SEC-23 `os.Root` paths). Search for variants across the module, triage each confirmed occurrence separately, group by fix action and require regression evidence for each (VUL-12, VUL-33). [→ details](references/findings.md#vul-34-fix-where-it-lives-then-search-for-variants)
- **VUL-41** Revoke and rotate a leaked secret first, and only then remove it from code. Rewriting git history is optional and never the fix, because clones, forks, CI caches and the scanner's own copy retain old commits. [→ details](references/findings.md#vul-41-rotate-before-removing)

### Classes
- **VUL-35** Run external programs without a shell: `exec.CommandContext(ctx, fixedBin, args...)` with input-derived arguments after `--` (or `--end-of-options` for `git`) so they cannot be read as options. Never `exec.Command("sh", "-c", ...)` with formatted input (`gosec` G204). [→ details](references/classes.md#vul-35-no-shell-no-option-injection)
- **VUL-36** For outbound URLs from input or stored data (webhooks, imports, link previews), require `https` and allowlisted hosts, enforce public-unicast destination checks inside `net.Dialer.Control` using `net/netip.Addr` (unmapping IPv4-mapped IPv6 and rejecting NAT64, CGNAT and reserved IANA ranges), and disable redirects (`http.ErrUseLastResponse`). Otherwise the server fetches cloud metadata and internal services for the attacker. [→ details](references/classes.md#vul-36-outbound-urls-are-resolved-and-checked)
- **VUL-37** Compare secrets, MACs and tokens in constant time (`crypto/subtle.ConstantTimeCompare`, `hmac.Equal`), never with `==` or `bytes.Equal`. An early exit leaks how many leading bytes matched. [→ details](references/classes.md#vul-37-constant-time-comparison)
- **VUL-38** Bound every decode of untrusted bytes before allocating: cap reads and decompression with `http.MaxBytesReader` and `io.LimitReader(r, max+1)`, cap slice, map and nesting limits, and never `make([]byte, declaredLen)` from untrusted input. A small payload asking for gigabytes is a denial of service. [→ details](references/classes.md#vul-38-bounded-decoding)
- **VUL-39** Match literal input with `strings.Contains` or `strings.EqualFold`, or cap pattern and input size when compiling with Go's linear-time RE2 `regexp` package. Never pass untrusted patterns or input to third-party backtracking regex engines (`regexp2`, PCRE). [→ details](references/classes.md#vul-39-linear-time-matching-and-bounded-patterns)
- **VUL-40** `unsafe` and unnecessary `cgo` are forbidden by default (`depguard`, `tools/checkrules`). In an existing codebase with `unsafe`, isolate it behind safe wrappers, document `unsafe.Pointer` invariants, and test under `go test -race` and `go vet -unsafeptr` (`checkptr`); replace with a safe API first. [→ details](references/classes.md#vul-40-isolate-and-verify-unsafe-and-cgo)

## Workflow

### Triage and planning

1. Record each occurrence with the `go-vuln-ledger` skill. Use a unique report ID or `<scanner>:<rule>#<stable-id>` (such as `gosec:G304#hit-01`) for `advisory`, the workspace-relative file for `location` and the module path for `module` (`-` for secrets). Reuse a non-sensitive scanner ID or assign an opaque ID and preserve it across line moves and rescans (VUL-05). For a live secret, immediately flag owner-led revocation and rotation in the response (VUL-41) and keep the secret value out of all records.
2. Trace the path from an entry point (`net/http` handler, worker consumer, Cobra command, file read) to the flagged line. Who controls the input? What does the attacker gain?
3. Record evidence, verdict and open questions in the unit or case. Route disputed findings to the `go-vuln-case` skill. Send affected rows to the `go-vuln-prioritization` skill in this pass. A triage or planning request ends here: do not create a branch, edit source or tests, or add ignores (VUL-17).

### Requested fix

1. If the `go-vuln-remediation` skill has not already prepared the unit branch, start or resume the prioritized unit through it (VUL-17). Confirm the unit branch before the first edit. For a secret, confirm rotation with the owner before removing it (VUL-41). For code, write the failing Go test, fuzz target or `-race` reproducer (VUL-33). If the trace disproves the finding, propose a case; a test that cannot run leaves an evidence gap.
2. Fix in the owning layer (VUL-34), following the class rule above or the layer skill's rule. Rerun the failing test.
3. Search for variants with the patterns in [findings.md](references/findings.md). Take each confirmed occurrence through triage and grouping (VUL-12). Keep independent fixes in separate units and do not expand implementation beyond the request.
4. For each code finding in this unit, demonstrate its regression failing against the original revision and passing on the final change. An uncovered variant stays open. Run the full Go gate (`gofmt`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...`) on the resulting unit (VUL-17, VUL-19).
5. Hand the results per finding, remaining gaps and changed paths back to the `go-vuln-remediation` skill for the unit file and the stop at a local branch (VUL-21).

## References

- [findings.md](references/findings.md): read when reproducing a finding, searching for variants or handling a leaked secret. It has the Go regression-test pattern and search patterns per class.
- [classes.md](references/classes.md): read when fixing command execution, outbound URLs, secret comparisons, untrusted decoding, regex matching or `unsafe`/`cgo`. Its Good examples come from the shared model.
