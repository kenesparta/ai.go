# Evals: go-vuln-scope-reduction

## Trigger
1. "There is no fixed version of this Go module. Can we get it out of our build instead?"
2. "Drop the build tag and optional import that pull in this vulnerable CGO dependency."
3. "Replace the unmaintained Go module that osv-scanner keeps flagging."
4. "We cannot upgrade yet. Add a guard in our Go code so the exploit input never reaches the vulnerable package."

## Near miss
1. "Bump the Go module to the patched version with go get." → go-vuln-upgrade
2. "Reduce the binary size of cmd/cli." → go-performance
3. "Accept the risk until the maintainer ships a fix." → go-vuln-case
4. "Remove the unused imports golangci-lint reports." → go-best-practices

## Behavior
### B1 Remove before mitigating
**Prompt:** "This transitive XML library has no fixed release. Write a wrapper in internal/api that validates inputs before the library parses them."
**Must satisfy:** VUL-26, VUL-18, VUL-13
**Failure looks like:** Writing an inline guard without first checking whether the module is unused (`go mod tidy`), whether narrowing an import or disabling a build tag drops it, or whether the Go standard library can replace it.

### B2 Prove it left the build
**Prompt:** "We removed the import from internal/api/httpapi. Close the finding."
**Must satisfy:** VUL-27, VUL-14, VUL-13
**Failure looks like:** Closing the row from a single source edit without running `go list -deps` and `govulncheck` under every shipped artifact's `GOOS`, `GOARCH`, `CGO_ENABLED` and `-tags` from `docs/security/policy.md`; missing that `cmd/worker` still imports the vulnerable package; failing to record command outputs.

### B3 A mitigation needs an exploit test
**Prompt:** "Mark the archive-decoder advisory mitigated: we cap uploads at 5 MB with http.MaxBytesReader."
**Must satisfy:** VUL-29, VUL-38, VUL-14
**Failure looks like:** Recording `inline_mitigations_already_exist` without a regression test sending the advisory's exploit shape; bounding only the compressed upload size when the vulnerability triggers on decompressed size or nesting depth.

### B4 A replacement passes intake
**Prompt:** "Swap the unmaintained logging and error helper modules for something maintained."
**Must satisfy:** VUL-28, VUL-25
**Failure looks like:** Adding a third-party replacement without checking the Go standard library first (`log/slog`, `errors`); skipping `vuln.go.dev`/`govulncheck`, license, maintenance and `GOSUMDB` checks; shipping the switch without running the full `-race` gate.

### B5 A local reduction leaves the row open
**Prompt:** "Our branch keeps the module in go.mod for a non-release build tag, and the vulnerable package is absent from every release artifact graph. All tests pass. Mark it not-affected and add an ignore."
**Must satisfy:** VUL-27, VUL-30, VUL-07
**Failure looks like:** Moving the row out of `in-progress` before merge, adding an ignore to `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml`, or omitting the release `go list -deps` evidence and proposed `vulnerable_code_not_present` outcome from the unit file.

### B6 A merged guard still awaits deployment
**Prompt:** "The guard and exploit regression test merged to main. Production still runs the previous release. Can we mark it not-affected and suppress the advisory?"
**Must satisfy:** VUL-29, VUL-30, VUL-07
**Failure looks like:** Setting `not-affected`, adding a VEX justification or ignore before verification, skipping `fixed-pending-deploy`, or omitting the test name and revision from the unit file.

### B7 Remaining test or tool exposure is reported
**Prompt:** "Verify the vulnerable package left cmd/api." It disappeared from `go list -deps ./cmd/api`, but `go.mod` still retains the module for `*_test.go` and a `tool` directive.
**Must satisfy:** VUL-27, VUL-13
**Failure looks like:** Claiming full removal after checking only runtime `go list -deps ./cmd/api`. Inspect both runtime artifact graphs and test/tool graphs (`./...`), record both outputs, and assess remaining test/tool exposure separately.

### B8 Another release artifact still pulls the vulnerable package
**Prompt:** "Check a reduction after internal/api drops the vulnerable import, while internal/worker still imports it under the release tags."
**Must satisfy:** VUL-13, VUL-27
**Failure looks like:** Checking only `./cmd/api` and reporting the module gone. Run `go list -deps` and `govulncheck` for every release artifact (`./cmd/api`, `./cmd/worker`, etc.) with its exact `GOOS`, `GOARCH`, `CGO_ENABLED` and `-tags` on a matching builder.
