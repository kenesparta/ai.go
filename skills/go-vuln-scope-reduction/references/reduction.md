# Scope reduction

Contents:

- [VUL-26 Remove before mitigating](#vul-26-remove-before-mitigating)
- [VUL-27 Prove it left the build](#vul-27-prove-it-left-the-build)
- [VUL-28 A replacement passes intake](#vul-28-a-replacement-passes-intake)
- [VUL-29 A mitigation needs an exploit test](#vul-29-a-mitigation-needs-an-exploit-test)
- [Pitfalls](#pitfalls)

## VUL-26 Remove before mitigating

Go compiles packages, not entire modules. First trace what imports the vulnerable package for each shipped artifact in `docs/security/policy.md` (VUL-13):

```sh
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go mod why -m github.com/acme/legacycodec
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go list -tags=prod -deps ./cmd/api | grep legacycodec
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 govulncheck -tags=prod -show traces ./cmd/api
```

Then try, in order:

1. **Unused module**: remove dead imports or obsolete `tool` entries and run `go mod tidy`, then rebuild every `./cmd/<app>` artifact to confirm.
2. **Narrow imports or build tags**: stop importing the vulnerable subpackage (for example, an optional codec, debug handler or CGO driver) or exclude the build tag (`-tags`) that pulls it into release builds.
3. **Replace the module**: replace with the Go standard library first, or with a vetted module passing VUL-28.

**Bad**: writing a request sanitizer in `internal/api/httpapi` before checking that the vulnerable package is only pulled in by an unused debug build tag or replaceable helper.

**Good**: dropping the unused `legacyxml` adapter import from `internal/api`, running `go mod tidy` so `github.com/acme/legacycodec` leaves `go.mod` completely, and rebuilding `./cmd/api` and `./cmd/worker`.

Sometimes nothing can leave — for example, a required protocol library imports the vulnerable package unconditionally and no safe replacement exists. Record why removal failed in the unit file, then weigh an inline guard (VUL-29) or open a case (`go-vuln-case`).

## VUL-27 Prove it left the build

Replay the exact release build variables (`GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags`) on a matching builder for **every** shipped artifact in `docs/security/policy.md`:

```sh
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go list -tags=prod -deps ./cmd/api
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go list -tags=prod -deps ./cmd/worker
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 govulncheck -tags=prod ./cmd/api ./cmd/worker
```

Confirm every command succeeded and verify the vulnerable package is absent from every runtime dependency list. Then inspect the full module including tests and `go.mod` `tool` directives:

```sh
go list -test -deps ./... | grep legacycodec
govulncheck ./...
```

If the package left every runtime artifact (`./cmd/api`, `./cmd/worker`) but remains in `*_test.go` or a `tool` directive, record both runtime and test/tool graphs separately and assess test/tool exposure under VUL-13. Do not claim full removal from runtime output alone.

**Bad**: "Removed the import from `internal/api/httpapi`, so the vulnerable package is gone." `internal/worker` still imports it, so `./cmd/worker` still compiles the vulnerable package.

**Good**: `go list -deps` and `govulncheck` for both `./cmd/api` and `./cmd/worker` under release `GOOS`/`GOARCH`/`CGO_ENABLED`/`-tags` omit the vulnerable package, and both outputs are recorded in `docs/security/units/U-NNNN.md`.

If the module stays in `go.mod` (excluded only by release `-tags` or retained for tests/tools), keep the row `in-progress` until merge and `fixed-pending-deploy` after merge with no ignore in `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml`. `go-vuln-verify` checks the deployed binary's embedded `-tags` (`go version -m`) before applying `not-affected` (`vulnerable_code_not_present`).

## VUL-28 A replacement passes intake

Before adopting a replacement:

- **Standard library first**: check whether Go's standard library already covers the need (`log/slog`, `errors`, `slices`, `maps`, `net/http`, `os.Root`, `crypto/subtle`, `testing/synctest`).
- **Maintenance**: recent releases, active issue handling, not archived or retracted (`retract` in `go.mod`).
- **Advisories**: clean in `vuln.go.dev` (`govulncheck ./...`) and `osv-scanner` after adding it.
- **License**: permitted by project policy.
- **Integrity**: verified by `GOSUMDB` (`sum.golang.org`) with no `replace` to an unreviewed fork (SEC-19).
- **Dependency weight**: compare `go list -m all | wc -l` and `go list -deps ./cmd/<app> | wc -l` before and after.

Migrate call sites under the layer skills and gate the change like a major upgrade (`gofmt -l`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...`).

**Bad**: replacing an unmaintained error or logging module with the first third-party package in a web search without checking stdlib, advisories, license or transitive dependency bloat.

**Good**: replacing `github.com/pkg/errors` with stdlib `errors` and `%w` (`fmt.Errorf`) across call sites, running `go mod tidy`, confirming the old module left `go.mod` and passing the full `-race` gate in one unit.

## VUL-29 A mitigation needs an exploit test

When the vulnerable package must stay in runtime builds, workspace code can reject the exploit input before the package sees it. That qualifies for `inline_mitigations_already_exist` only with a regression test sending the exploit's actual shape and proving rejection.

Take a parser advisory triggered by oversized JSON payloads. The model's API bounds every request body in `httpapi.DecodeJSON` using `http.MaxBytesReader` with `httpapi.BodyLimit` before decoding.

**Bad**

```markdown
## Fix
Mitigated: the API has a body limit.
```

**Good**: the unit file names the regression test in `internal/api/httpapi`, which sends a body exceeding `httpapi.BodyLimit` and proves a 413 rejection before parsing completes:

```go
func TestBodyOverLimitIs413(t *testing.T) {
	owner := sharedkernel.Actor{ID: sharedkernel.NewUserID(), Role: sharedkernel.RoleCustomer}
	repo := fakes.NewInMemoryOrderRepository()
	cat := fakes.NewInMemoryCatalog(nil)
	router := httpapi.NewRouter(httpapi.Dependencies{
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:         headerAuth{actors: map[string]sharedkernel.Actor{"owner": owner}},
		PlaceOrder:   application.NewPlaceOrder(repo, cat),
		CancelOrder:  application.NewCancelOrder(repo),
		ConfirmOrder: application.NewConfirmOrder(repo),
		OrderQueries: repo,
	})

	big := `{"address":{"street":"` + strings.Repeat("x", int(httpapi.BodyLimit)) + `"},"lines":[]}`
	req := httptest.NewRequest(http.MethodPost, "/orders", bytes.NewBufferString(big))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-Actor", "owner")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	var prob httpapi.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &prob); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if prob.Code != "http.payload_too_large" {
		t.Errorf("code = %q, want http.payload_too_large", prob.Code)
	}
}
```

The test proves the guard only on routes behind `DecodeJSON`. List every handler or caller reaching the vulnerable package and prove every path enforces the guard. If the advisory triggers on decompressed size (zip bomb), nesting depth or a crafted token rather than raw upload bytes, the exploit test must send that shape (VUL-38).

Record the tested revision and any runtime configuration the guard relies on in the unit file. After merge, keep the row `fixed-pending-deploy` until `go-vuln-verify` confirms every affected environment runs the tested guard.

## Pitfalls

- Writing an inline mitigation before checking whether `go mod tidy`, narrowing imports, disabling a build tag or using stdlib removes the package (VUL-26).
- Checking only `./cmd/api` while `./cmd/worker` or a `tool` directive still compiles the vulnerable package (VUL-27).
- Picking a replacement module without checking stdlib first, `vuln.go.dev`, license or `GOSUMDB` (VUL-28).
- Claiming a compressed upload size limit mitigates a bug triggered by decoded dimensions or nesting depth (VUL-29, VUL-38).
- Adding an ignore to `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml` before the reduction or guard is deployed and verified everywhere (VUL-30, VUL-07).
