---
name: go-vuln-verify
description: Verifies that a Go vulnerability fix is in what is deployed. Use when inspecting shipped binaries with go version -m and govulncheck -mode binary, reading SBOMs or image digests per environment, and closing ledger findings. Use go-vuln-runtime-evidence for exploitation evidence.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Go fix verification

Verifies a fix or mitigation in every affected environment before closing a remediation unit's ledger rows. It only reads deployments and artifacts. Precedence: the shared conventions, then this skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## Rules

- **VUL-30** Keep changes `in-progress` until merge and `fixed-pending-deploy` until deployed artifacts prove them everywhere. Inspect deployed Go binaries with `go version -m` and `govulncheck -mode binary` (or a matching CycloneDX/SPDX SBOM from the same build). Tie own-code fixes to each running `vcs.revision` or image digest and its passing regression test via trusted build records. For a build-tag exclusion or inline mitigation, also verify the embedded `-tags` or tested guard revision in that build. Two builds can share identical module versions and run different code. [→ details](references/verify.md#vul-30-the-deployed-artifact-proves-the-fix)
- **VUL-31** Verification only reads: inspect deployment records, image digests, `go version -m` buildinfo or version endpoints in every environment and region where the finding existed. Never redeploy, restart or roll forward to check. A check that changes production is a deploy nobody approved. [→ details](references/verify.md#vul-31-read-what-runs-everywhere)
- **VUL-32** Record the verification date and evidence. Mark verified upgrades, removals and code fixes `fixed` and remove obsolete ignores from `osv-scanner.toml` and `docs/security/govulncheck-ignore.toml`. Verified build-tag exclusions and inline mitigations get `not-affected` with their VEX justification, unit ID and `review_by` date. Rescan `HEAD` and run `check-ledger.sh` (VUL-07) so no exception hides an open finding. [→ details](references/verify.md#vul-32-close-the-loop)

## Workflow

1. Read `docs/security/units/U-NNNN.md`, its `fixed-pending-deploy` rows in `docs/security/ledger.tsv`, and the shipped artifacts and environments in `docs/security/policy.md`.
2. For each affected environment and region, list every serving revision, including canaries and old replicas draining traffic. Record the image digest or release binary and its commit (VUL-31). If desired and observed state differ or rollout completion cannot be confirmed, keep the row `fixed-pending-deploy` and name the gap. Never assume `main` is deployed.
3. **Verify the change** (VUL-30).
   - **Own-code fixes**: verify each running binary's embedded `vcs.revision` (`vcs.modified=false`) from `go version -m` and/or trusted release provenance linking the running digest to the source commit containing the fix and its passing regression test in the release configuration. Record digest, `vcs.revision`, test name and run result. A clean dependency scan or matching SBOM alone leaves the row pending.
   - **Dependency and Go stdlib fixes**: pull the artifact by digest into a scratch directory without starting the image, resolve the effective executable from the image entrypoint and any deployment command override (unresolved wrappers or mounted binaries need independent evidence or stay pending), and inspect it:
     - embedded Go buildinfo (default on Go builds with `-buildvcs=true`): run `go version -m <binary>` (checks exact Go toolchain version, `dep` module versions, `replace` entries, `-tags`, `CGO_ENABLED`, `GOOS`/`GOARCH` and `vcs.revision`) and `govulncheck -mode binary <binary>`
     - published CycloneDX/SPDX SBOM from the same build: verify the Go version and module versions tied to that digest
     - neither (buildinfo stripped or `-buildvcs=false` with no SBOM/provenance): record `go.mod`/`go.sum` at the deployed commit as supporting context only, keep the row `fixed-pending-deploy`, and propose the `go-vuln-onboarding` skill's VUL-51 as a unit.
4. For a build-tag exclusion or inline guard, match the unit's evidence to each deployed build (VUL-27, VUL-29). Write the Deploy and Verification sections of `docs/security/units/U-NNNN.md`, one row per environment, region and distinct serving digest.
5. If any environment or serving digest lacks proof, keep the ledger rows `fixed-pending-deploy` with `justification` set to `-`, no ignore and the gap named in `note`. Once every affected environment is verified, apply the closed outcome per row (VUL-32), remove obsolete ignores, rescan `HEAD` and run `check-ledger.sh` (see the `go-vuln-ledger` skill).

## References

- [verify.md](references/verify.md): read when inspecting a deployed Go binary or container image with `go version -m` and `govulncheck -mode binary`, checking an SBOM or closing a unit.
