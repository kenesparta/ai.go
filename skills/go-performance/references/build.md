# Build

Release build flags, symbol retention, Profile-Guided Optimization (PGO) and binary size inspection across servers (`cmd/api`, `cmd/worker`) and shipped binaries (`cmd/cli`, `cmd/desktop`).

Contents:

- [PRF-13 Release flags, symbols and PGO](#prf-13-release-flags-symbols-and-pgo)
- [Pitfalls](#pitfalls)

## PRF-13 Release flags, symbols and PGO

Match build flags to the artifact kind instead of applying one flag set to every binary in the module:

| Setting | Server (`cmd/api`, `cmd/worker`) | CLI / Wails desktop (`cmd/cli`, `cmd/desktop`) | Why |
|---|---|---|---|
| `-trimpath` | Always | Always | Removes local filesystem paths from binaries and stack traces; improves reproducibility |
| `CGO_ENABLED=0` | Default (pure Go + `distroless/static:nonroot`) | CLI: `0`; Wails desktop: `1` (native webview) | Static single binary with zero libc/dynamic-linker attack surface where C interop is unused |
| `-buildvcs=true` (default) | Keep intact | Keep intact | Embeds VCS revision and module versions so `go version -m` and `govulncheck -mode binary` verify what ships (VUL-51, SEC-19) |
| Symbols & DWARF (`-ldflags="-s -w"`) | Keep symbols/DWARF (or archive unstripped debug binary per release digest) | Strip with `-ldflags="-s -w"` after measuring | Servers need full symbol/DWARF info for `pprof`, external profilers and crash triage; CLIs and desktop installers benefit from smaller downloads |
| PGO (`default.pgo`) | Adopt only from representative production CPU profiles | Rarely needed; measure first | Go compiles with `-pgo=auto` when `default.pgo` sits in the `main` package, giving measured inlining/devirtualization gains |

**Bad**: stripping server binaries blindly, disabling VCS buildinfo, and generating PGO from a toy microbenchmark.

```sh
# Strips symbols from the API server, hides commit info from go version -m, and omits -trimpath:
go build -buildvcs=false -ldflags="-s -w" -o bin/api ./cmd/api
```

**Good**: server preserves symbols, buildinfo and `-trimpath`; CLI strips only when measured; both use `-mod=readonly` in CI.

```sh
# Server (cmd/api): reproducible, static, buildinfo + symbols intact for pprof and govulncheck -mode binary
CGO_ENABLED=0 go build -mod=readonly -trimpath -o bin/api ./cmd/api

# CLI (cmd/cli): static, reproducible, stripped after verifying size before/after (PRF-03)
CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o bin/cli ./cmd/cli
```

**Adopting PGO safely.**
1. Collect representative production CPU profiles (`net/http/pprof` `/debug/pprof/profile?seconds=60`) across peak traffic, and merge samples with `go tool pprof -proto a.pprof b.pprof > cmd/api/default.pgo`.
2. Rebuild (`go build -trimpath ./cmd/api` automatically detects `cmd/api/default.pgo` under `-pgo=auto`) and verify throughput/latency gains with `benchstat` or a staging load test (PRF-03).
3. Refresh `default.pgo` periodically as traffic patterns shift, and remove it if it stops showing a measured win.

**Inspecting binary size.** Measure before and after any dependency or flag change:

```sh
ls -lh bin/cli
go version -m bin/cli
go tool nm -size bin/cli | sort -k2 -nr | head -n 30
```

Large binary jumps usually trace back to pulling an unused SDK/driver, reflection-heavy packages, or embedded assets (`//go:embed`). Remove unused dependencies with `go mod tidy` (SEC-19) before reaching for compression tools like UPX (which hurt startup time and trigger antivirus false positives on desktop builds).

## Pitfalls

- Passing `-ldflags="-s -w"` to `cmd/api` without archiving an unstripped copy, leaving production DWARF profilers and crash debuggers without line/symbol context (PRF-13).
- Building with `-buildvcs=false` in release CI, stripping commit identity needed by `go version -m` and vulnerability deployment verification (VUL-51, PRF-13).
- Checking in a `default.pgo` captured from unit tests or an idle server, which steers compiler inlining toward test helpers instead of production hot paths (PRF-13, PRF-02).
- Using `CGO_ENABLED=0` blindly on a Wails desktop build that requires native OS webview bindings, or enabling CGO unnecessarily on a Linux API container (PRF-13).
- Skipping before/after size measurements when trimming a CLI binary (PRF-03).
