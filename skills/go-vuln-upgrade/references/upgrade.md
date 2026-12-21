# Upgrade trials

Contents:

- [VUL-22 Upgrade only the target](#vul-22-upgrade-only-the-target)
- [VUL-23 Unblock through the parent](#vul-23-unblock-through-the-parent)
- [VUL-24 A replace directive is the last resort](#vul-24-a-replace-directive-is-the-last-resort)
- [VUL-25 Major upgrades and toolchain bumps](#vul-25-major-upgrades-and-toolchain-bumps)
- [Pitfalls](#pitfalls)

## VUL-22 Upgrade only the target

Go uses Minimal Version Selection (MVS): `go get <module>@v<fixed>` raises only that module's minimum version (and whatever newer minimums that release itself declares), while `go mod tidy` updates `go.sum` and prunes unused entries verified against `GOSUMDB`. For multi-module repos (`go.mod`, `tools/go.mod`), run inside the module matching the finding's `location` column.

**Bad**

```sh
go get -u ./...             # upgrades every dependency in go.mod at once
go get -u=patch ./...       # moves unrelated transitive modules
```

**Good**

Before each attempt, make a private temporary copy of the current module directory (working `go.mod`, `go.sum`, `go.work` if present, and source) so staged and unstaged edits are included. Keep separate pre-trial copies at `$before_mod` and `$before_sum`. Run the trial in the temporary copy:

```sh
go get golang.org/x/net@v0.36.0
go mod tidy
git diff --no-index -- "$before_mod" go.mod   # exit 1 means files differ
git diff --no-index -- "$before_sum" go.sum
```

For a Go standard-library advisory fixed in a point release (for example `go1.25.0` → `go1.25.2`), bump only the `toolchain` line in `go.mod` (`toolchain go1.25.2`) without unnecessarily raising the `go` compatibility directive, then verify with `go version` and `govulncheck ./...`.

If the trial fails or drags in unrelated upgrades, discard only the temporary copy. Never run `git checkout -- go.mod go.sum` on the working tree, which destroys unstaged edits. On success, check `cmp "$before_mod" go.mod && cmp "$before_sum" go.sum` in the original workspace. If either file changed concurrently, repeat the trial against the updated workspace. Otherwise copy only the reviewed changes back, leave the git index untouched, and run the full Go gate on the unit branch.

## VUL-23 Unblock through the parent

Under MVS, one module path resolves to exactly one version in a build. Two parents requiring `v1.2.0` and `v1.2.3` of the same module path do not coexist — MVS selects `v1.2.3`. A parent blocks a fix in three distinct ways:

1. **API or behavior break**: raising the dependency to `v<fixed>` breaks compilation or tests in a parent module that depended on older behavior.
2. **An existing `replace` pin**: `go.mod` already pins the module to an older version or fork.
3. **Coexisting `/vN` major module paths**: in Go, `github.com/golang-jwt/jwt/v4` and `github.com/golang-jwt/jwt/v5` are *separate module paths* and coexist in one binary. Upgrading your own imports to `/v5` leaves `/v4` compiled if a transitive parent still imports `/v4`.

Inspect each exact module path separately before changing parents:

```sh
go list -m all | grep golang-jwt
go mod why -m github.com/golang-jwt/jwt/v4
go mod why -m github.com/golang-jwt/jwt/v5
go mod graph | grep golang-jwt
```

Upgrade each blocking parent with the same targeted `go get <parent>@v<newer> && go mod tidy` discipline. Never hand-edit `go.sum` or bypass checksum verification (`GOSUMDB=off`, `GONOSUMDB=*`).

**Bad**: upgrading direct imports to `jwt/v5` and assuming `jwt/v4` disappeared because direct code no longer references it.

**Good**: upgrading the parent that still imported `jwt/v4`, running `go mod tidy`, confirming `go list -m github.com/golang-jwt/jwt/v5` shows the fixed version and `go list -m all` omits `jwt/v4`, then re-running `go list -deps` per release artifact and `govulncheck ./...`.

## VUL-24 A replace directive is the last resort

Use `replace` in `go.mod` only when no upstream release fixes the advisory and the user agrees to carry a fork. Note that `replace` directives take effect only in the main module — they are ignored when other repositories import your module.

**Bad**

```go
// go.mod
replace github.com/acme/parser => ../local-parser          // local path: non-reproducible
replace github.com/acme/parser => github.com/fork/parser main // moving branch
```

**Good**

```go
// go.mod
replace github.com/acme/parser v1.4.0 => github.com/ourorg/parser v0.0.0-20261215120000-3f9c2e1b7a9c
```

Keep `GOSUMDB` enabled (or set narrow `GOPRIVATE` only for an internal mirror approved by policy, never `GOSUMDB=off`). Record in `docs/security/units/U-NNNN.md`: who reviewed the fork diff against upstream, the pinned pseudo-version and commit hash, and the exact removal trigger ("drop `replace` when `github.com/acme/parser` publishes a release containing upstream PR #128"). The `go-vuln-program` skill checks for that release on resume.

## VUL-25 Major upgrades and toolchain bumps

In Go, both a `/v2+` major upgrade and a `v0.x` minor bump can introduce breaking API changes, and a Go toolchain minor bump (for example `go1.24` → `go1.25`) can change `GODEBUG` defaults and minimum build requirements. Treat all three as code changes:

- Read the release notes and breaking changes first; migrate call sites under the layer skills.
- Update every import path across production and test files when crossing `/vN`, then run `go mod tidy` and verify with `go list -m all` that the old major path is gone.
- Never select a patched release on an older line below the installed version.
- Keep `go` in `go.mod` aligned with the module's compatibility promise: use a `toolchain` point release when it fixes a stdlib advisory without forcing consumers onto a newer Go language version, and ask the user before raising the `go` directive or switching Go minor series.
- Run the full Go gate (`gofmt -l`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...`, `govulncheck ./...`), not just `go build`.

**Bad**: bumping `github.com/golang-jwt/jwt/v5` in `go.mod` without updating imports in `internal/api/auth`, leaving `jwt/v4` in `go.mod` alongside `/v5`, or gating a Go minor upgrade on `go build ./...` alone.

**Good**: migrating `internal/api/auth` to `github.com/golang-jwt/jwt/v5`, running `go mod tidy`, confirming `jwt/v4` is absent from `go list -m all`, and passing the full `-race` gate and `govulncheck ./...`.

## Pitfalls

- Running `go get -u ./...` "to get all security fixes at once" (VUL-22).
- Running `git checkout -- go.mod go.sum` after a failed trial and wiping the user's unstaged edits (VUL-22).
- Leaving an old `/vN` module path in `go.mod` because a transitive parent still imports it (VUL-23).
- Shipping a local filesystem `replace` path or a moving branch in `go.mod` (VUL-24).
- Disabling `GOSUMDB` or hand-editing `go.sum` instead of running `go mod tidy` (VUL-23, SEC-19).
- Gating a `/vN` major upgrade, breaking `v0.x` bump or Go minor bump on `go build` alone (VUL-25).
