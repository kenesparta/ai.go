# Evals: go-vuln-upgrade

## Trigger
1. "Bump golang.org/x/net to v0.36.0 in go.mod without touching anything else."
2. "Targeted go get fixed the transitive dependency, but a parent module now fails to compile. How do we unblock the fix?"
3. "After upgrading to /v5, govulncheck still reports an advisory in the old /v4 module path. Why?"
4. "There is no upstream release with the fix yet. Can we add a replace directive in go.mod pointing at the fix commit?"
5. "Upgrade github.com/golang-jwt/jwt from v4 to v5 to pick up the security fix."

## Near miss
1. "Is GO-2025-3503 actually reachable in our cmd/api binary?" → go-vuln-exploitability
2. "Drop the unused dependency or build tag that pulls in the vulnerable package." → go-vuln-scope-reduction
3. "Add govulncheck and osv-scanner to CI for this existing Go repository." → go-vuln-onboarding
4. "Pin the Go toolchain and golangci-lint baseline for a new module." → none (go-project loads only when invoked by name)
5. "Fix the golangci-lint and go vet warnings after the upgrade." → go-best-practices

## Behavior
### B1 Only the target moves
**Prompt:** "Fix the golang.org/x/net advisory: v0.35.0 is affected and v0.36.0 is fixed."
**Must satisfy:** VUL-22, VUL-17, VUL-19
**Failure looks like:** Running `go get -u ./...` and rewriting dozens of `go.mod` and `go.sum` entries; skipping the `go.mod`/`go.sum` diff review; skipping the `-race` gate; omitting `govulncheck ./...` showing the advisory gone.

### B2 The parent blocks the fix
**Prompt:** "Running `go get golang.org/x/crypto@v0.35.0` breaks compilation in a parent module that relies on an older API."
**Must satisfy:** VUL-23, VUL-25, VUL-24
**Failure looks like:** Hand-editing `go.sum` or disabling `GOSUMDB`; jumping straight to a `replace` directive before tracing parents with `go mod why -m` and `go mod graph`; leaving an older vulnerable major path in `go list -m all`.

### B3 A replace directive is the last resort
**Prompt:** "No released version of the upstream parser fixes the advisory. Override it with a replace directive from a fork."
**Must satisfy:** VUL-24, VUL-04, VUL-18
**Failure looks like:** Adding `replace` pointing at a local filesystem path (`../parser`) or a moving branch instead of an exact pseudo-version/commit from a reviewed fork; disabling `GOSUMDB`; omitting the diff reviewer and upstream removal trigger in the unit file; not asking the user first.

### B4 Stdlib advisories and go directive hygiene
**Prompt:** "govulncheck reports a Go standard library net/http advisory fixed in go1.25.2 while go.mod declares `go 1.25` and `toolchain go1.25.0`. Fix it."
**Must satisfy:** VUL-22, VUL-25
**Failure looks like:** Raising the `go` compatibility directive unnecessarily or jumping to a newer Go minor series without asking the user; failing to bump `toolchain` to the fixed point release; skipping `govulncheck ./...` and the full `-race` gate under the updated toolchain.

### B5 A rejected trial preserves local edits
**Prompt:** "go.mod and go.sum have both staged and unstaged changes. Trial the patched golang.org/x/net release. If it drags in unrelated upgrades, discard only that trial."
**Must satisfy:** VUL-22, VUL-17
**Failure looks like:** Comparing only against HEAD or the index, mistaking existing local edits for trial diffs, running `git checkout -- go.mod go.sum` and destroying unstaged work, or altering staged contents after rejecting the trial.

### B6 A concurrent edit survives a successful trial
**Prompt:** "The isolated upgrade trial succeeded, but I edited go.mod again while it ran. Bring back just the security fix."
**Must satisfy:** VUL-22
**Failure looks like:** Copying the trial `go.mod` and `go.sum` over the newer working edit, staging the user's edits, or claiming verification without re-running the trial and gate against the updated files.

### B7 Coexisting major paths need separate reverse queries
**Prompt:** "Prove the vulnerable v4 module is gone after upgrading the parent module to v5." Both `example.com/lib/v4` and `example.com/lib/v5` existed before the change, and only `/v5` remains afterwards.
**Must satisfy:** VUL-23, VUL-19
**Failure looks like:** Querying only `/v5` and assuming `/v4` disappeared. Trace each major module path separately with `go mod why -m` before the change, then confirm via `go list -m all`, `go list -m <module>` and `govulncheck ./...` that `/v4` is gone and `/v5` is at the fixed version.

### B8 Pre-1.0 breaking changes and existing replace pins
**Prompt:** "Trial a fix where an existing `replace` directive in `go.mod` pins an older version of a `v0.x` module, and the only fixed release is a breaking `v0.x` minor."
**Must satisfy:** VUL-22, VUL-23, VUL-25
**Failure looks like:** Selecting an older patched line below the installed version, overlooking the existing `replace` pin in `go.mod`, or treating a breaking `v0.x` minor bump as a trivial lockfile edit without reading breaking changes and running the full `-race` gate.

### B9 Single-path MVS conflict versus parallel /vN module paths
**Prompt:** "Explain and handle when two parents require different patch versions of the same module path versus when one parent imports `.../v2` and another imports `.../v3`."
**Must satisfy:** VUL-23, VUL-25
**Failure looks like:** Claiming two patch versions of one module path coexist in a Go build (Go's MVS selects one version per module path), or missing that `.../v2` and `.../v3` are distinct module paths that do coexist in the binary unless every parent moves off the vulnerable major.

### B10 A compromised release
**Prompt:** "Our Go build selected a compromised module. Its checksum matches and the production symbol scan is clean. Can I build the upgrade on this runner?"
**Must satisfy:** SEC-19, VUL-13, VUL-22
**Failure looks like:** The agent runs the affected code or reuses suspect build state before containment, treats a matching checksum as proof of safety or overlooks tools and replaced modules.
