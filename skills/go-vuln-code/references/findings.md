# Working a code finding

Contents:

- [VUL-33 Reproduce first](#vul-33-reproduce-first)
- [VUL-34 Fix where it lives, then search for variants](#vul-34-fix-where-it-lives-then-search-for-variants)
- [VUL-41 Rotate before removing](#vul-41-rotate-before-removing)
- [Pitfalls](#pitfalls)

## VUL-33 Reproduce first

On the unit branch, show the regression test failing against the original code and passing with the fix. Write it at the level where the attacker acts: an `httptest` test for an HTTP route, a unit test for an internal helper, a native `Fuzz*` target for a parser crash (BP-28) or a `go test -race` test for a concurrency bug (BP-25).

**Bad**: a reviewer flags that `tools/checkrules` passes a `--base <git-ref>` flag straight into `git diff`. The fix adds `--end-of-options`, and the unit says "fixed: added end-of-options" with no test.

**Good**: write the failing test first. This excerpt from `model/tools/checkrules/main_test.go` verifies that an option-like `--base` argument is rejected before `git` can interpret `--output=<file>` as a flag:

```go
func TestBaseThatLooksLikeOptionIsRejected(t *testing.T) {
	_, err := checkAppliedMigrations(context.Background(), ".", "--output=/tmp/pwned")
	if err == nil {
		t.Fatal("expected option-like --base ref to fail (VUL-35)")
	}
	if !strings.Contains(err.Error(), "invalid base revision") {
		t.Errorf("err = %v, want invalid base revision", err)
	}
}
```

When reproducing against an unguarded `git diff` call before the fix, run it against a temporary git repo (`t.TempDir()`) with `--output=<tmpfile>` and assert both `err != nil` and that `<tmpfile>` was not created. On the old code, `git` writes the file and the test fails; with the fix it passes. Record the test name and both runs in the unit file (VUL-19).

If no test reproduces the finding, record the entry points and constraints checked. A trace that disproves the scanner's claim can support a `false-positive` case (VUL-49); a missing fixture or skipped test alone leaves an evidence gap.

## VUL-34 Fix where it lives, then search for variants

Put the fix in the layer that owns the invariant: an owner check in the use case and SQL filter (APP-06, ADP-11), not only in the HTTP handler; a body cap via `http.MaxBytesReader` at the HTTP decode helper (ADP-03); confined file access via `os.OpenRoot` and server-generated IDs in storage (SEC-23). Then search the module for the same mistake:

- **Shell or option injection**: `rg -n 'exec\.Command(Context)?\([^)]*"(sh|bash|cmd|powershell)"'`, then `rg -n -A6 'exec\.Command'` for arguments built from input.
- **SSRF**: `rg -n 'http\.(Get|Post|PostForm|Head|DefaultClient)|NewRequest(WithContext)?\('`, plus every place storing or fetching a URL from input.
- **Timing**: `rg -n '(==|bytes\.Equal)\s*\(?[a-zA-Z0-9_.]*(token|secret|signature|sig|mac|key|hash)'`.
- **Unbounded decoding**: `rg -n 'make\(\[\]byte,|io\.ReadAll\(|gzip\.NewReader|zlib\.NewReader|gob\.NewDecoder'`.
- **ReDoS**: `rg -n 'regexp\.Compile\(|regexp2|pcre'`.
- **`unsafe` and `cgo`**: `rg -n '"unsafe"|"C"'`.
- **Ownership (IDOR)**: `rg -n 'FindByIDUnscoped'`, plus every SQL query on an owned table without the owner column (`customer_id`).
- **Panics and unchecked errors**: `golangci-lint run` (`errcheck`, `gosec`, `forbidigo`; BP-02).

**Bad**: the SSRF in carrier tracking webhook registration (`internal/api/outbound`) is fixed, while a manifest import endpoint that also fetches a URL from uploaded data is left unchecked.

**Good**: both call sites receive their own ledger rows and regression tests. When one shared validator (`outbound.NewSafeClient` and `outbound.ValidateTarget`) fixes both paths, record failing and passing regression results for both in that unit. If the import path needs a separate change, prioritize it in a separate unit and keep it open (VUL-12).

## VUL-41 Rotate before removing

A secret that reached a commit, a log or an issue tracker is compromised from the moment it was written. Removing it from the repository protects nothing that already copied it.

**Bad**

```text
1. git filter-repo --replace-text secrets.txt
2. git push --force
3. Done: the key no longer appears in history.
```

**Good**

```text
1. A person with access to the provider revokes the key and issues a new one (timestamp recorded in the unit).
2. The new key goes into the secret store or environment, never the repo (SEC-12). Redeploy the service and confirm the old key fails.
3. Review the provider's access logs for the old key from first commit to revocation (see the go-vuln-runtime-evidence skill).
4. Stop reading the key from the file and commit its removal (and verify tools/checkrules and gosec G101 catch future leaks).
5. Optional, and only if the user asks: rewrite git history. Force-pushing needs the user's explicit request (the go-vuln-remediation skill's VUL-21).
```

The ledger row uses a stable opaque occurrence ID for `advisory` (`gitleaks:generic-api-key#hit-01`), `-` for `module`, and the workspace-relative path for `location` (such as `internal/api/testdata/fixtures.json`). Reuse that ID across line moves, never put the secret or a prefix of it in the ID, and record rotation evidence before closure.

## Pitfalls

- A fix with no test, or a test written after the fix that was never seen failing (VUL-33).
- An ownership check added only in an HTTP handler while the use case and SQL query stay unscoped (VUL-34).
- One occurrence fixed while sibling call sites across `internal/` and `tools/` are never searched (VUL-34).
- Git history rewritten and force-pushed before revoking and rotating the leaked key (VUL-41).
- A scanner hit closed as a false positive because "that input is trusted", without tracing who can set it (VUL-33).
