# Verification

Contents:

- [Evidence, strongest first](#evidence-strongest-first)
- [VUL-30 The deployed artifact proves the fix](#vul-30-the-deployed-artifact-proves-the-fix)
- [VUL-31 Read what runs, everywhere](#vul-31-read-what-runs-everywhere)
- [VUL-32 Close the loop](#vul-32-close-the-loop)
- [Pitfalls](#pitfalls)

## Evidence, strongest first

For dependency and stdlib inventory, compare the evidence below against the affected module or Go version. For own-code fixes, use the `vcs.revision`, release provenance and regression test evidence under VUL-30.

| Evidence | How | Proves |
|---|---|---|
| Embedded Go buildinfo + binary scan | `go version -m <binary>` and `govulncheck -mode binary <binary>` on the deployed binary | exact Go toolchain version, linked module versions, `replace` entries, `-tags`, `CGO_ENABLED`, `GOOS`/`GOARCH`, `vcs.revision` and binary reachability |
| Build SBOM | CycloneDX or SPDX SBOM published from the same build digest | module and Go versions linked into that artifact |
| Container scanner | image scanner reading Go buildinfo or the build's SBOM per image digest | same, per image digest |
| `go.mod`/`go.sum` at deployed commit | `git show <commit>:go.mod` | only what that commit would build; weaker |

Standard Go binaries embed buildinfo natively. Stripping symbols with `-ldflags="-s -w"` keeps buildinfo (`go version -m` still works) unless buildinfo itself is stripped, while `govulncheck -mode binary` falls back from symbol-level to module-level matching. If buildinfo or `vcs.revision` is missing (for example `-buildvcs=false` with no provenance) or `vcs.modified=true`, treat it as a gap and propose a `go-vuln-onboarding` VUL-51 unit.

## VUL-30 The deployed artifact proves the fix

**Bad**

```text
U-0004 merged in #42 → rows set to fixed.
```

**Good**. Set `image` to the digest-pinned image for the running platform. Check the deployment's observed command, arguments and volume mounts first. Set `executable` to the effective absolute path if overridden, or leave it empty when the image default is confirmed. If the deployment uses an unresolved wrapper script, relative command or mounted executable, resolve the actual binary independently or leave verification pending.

On a local scratch host, inspect a stopped container created from the digest without running the image (never reuse or delete unrelated existing local containers):

```sh
(
    set -eu
    scratch=$(mktemp -d)
    trap 'rm -rf "$scratch"' EXIT
    docker pull "$image"
    container=$(docker create "$image")
    trap 'docker rm "$container" >/dev/null; rm -rf "$scratch"' EXIT
    if [ -z "$executable" ]; then
        executable=$(docker container inspect --format '{{.Path}}' "$container")
    fi
    case "$executable" in
        /*) ;;
        *) exit 1 ;;
    esac
    docker cp -L "$container:$executable" "$scratch/app"
    test -f "$scratch/app"
    go version -m "$scratch/app"
    govulncheck -mode binary "$scratch/app"
)
```

Verify positively from `go version -m` that the fix is present — not only that `govulncheck` printed zero findings:

- Dependency fix: `dep` lists the fixed version (`golang.org/x/net v0.36.0`), any old vulnerable `/vN` path is absent, and no unexpected `replace` remains.
- Stdlib fix: the first line of `go version -m` shows the fixed Go toolchain (`go1.25.2`).
- Own-code fix: `vcs.revision` matches the commit containing the fix with `vcs.modified=false`, and trusted CI/release provenance ties that digest and revision to the passing regression test in the release configuration. Record digest, revision, test name and run result. Two releases can list identical module versions in `go version -m` and ship different webhook or handler code.
- Retained module (build-tag exclusion or inline guard): for a build-tag exclusion, confirm `go version -m` lists the release `-tags`, `CGO_ENABLED`, `GOOS` and `GOARCH` matching VUL-27; for an inline guard, confirm `vcs.revision` and build provenance include the tested guard on every affected path (VUL-29) and verify any required runtime config read-only. Module versions alone prove neither condition.

## VUL-31 Read what runs, everywhere

Use read-only access. Compare desired deployment specs against every actually serving replica digest in the orchestrator or release inventory. Desired state, release notes or a single load-balancer probe can miss old replicas during a rolling deploy. Record evidence separately per environment, region and distinct serving digest from `docs/security/policy.md`:

```markdown
## Deploy
Merged: 2026-12-17 (a1b2c3d). Released: api 2026.12.18 (image sha256:9f2c…).

## Verification
| Environment | Artifact | Evidence | Result | Date |
|---|---|---|---|---|
| staging | api@sha256:9f2c… | go version -m + govulncheck -mode binary | go1.25.2, golang.org/x/net v0.36.0, vcs.revision a1b2c3d, no advisories | 2026-12-18 |
| prod-eu | api@sha256:9f2c… | go version -m + govulncheck -mode binary | same | 2026-12-19 |
| prod-us | api@sha256:41aa… | go version -m + govulncheck -mode binary | golang.org/x/net v0.35.0: NOT FIXED (older release) | 2026-12-19 |
```

**Bad**: "Restarted the `prod-us` pods so they pull the new image; now verified."

**Good**: "`prod-us` still runs `sha256:41aa…` (`golang.org/x/net v0.35.0`). The rows stay `fixed-pending-deploy`, and `note` names `prod-us`. Deploying to `prod-us` is yours to approve."

## VUL-32 Close the loop

Once every affected environment and serving digest has proof, add the verification date and a reference to the unit's Verification section in each ledger row's `note`:

| Verified change | Status | Justification |
|---|---|---|
| Upgrade (module or Go stdlib), removal or own-code fix | `fixed` | `-` |
| Module stays in `go.mod` with vulnerable build tag or package excluded | `not-affected` | `vulnerable_code_not_present` |
| Tested inline guard blocks the exploit trigger | `not-affected` | `inline_mitigations_already_exist` |

Keep the unit ID and set `review_by` for both `not-affected` outcomes. Remove obsolete ignores from `osv-scanner.toml` and `docs/security/govulncheck-ignore.toml` in the same change, then rescan `HEAD` (`govulncheck ./...`, plus `osv-scanner` when configured) without suppressing the unit's findings. A `fixed` finding that reappears returns to triage (`new`). If a scanner still flags a retained module on a verified `not-affected` row, confirm it matches the verified evidence before considering an ignore under VUL-07. Finally run `check-ledger.sh` (`go-vuln-ledger`) on the updated ledger and ignore files.

**Bad**: rows set to `fixed`, while `{ id = "GO-2025-3503", reason = "U-0004: …" }` stays in `docs/security/govulncheck-ignore.toml` or `osv-scanner.toml`.

**Good**: rows set to `fixed`, obsolete ignores deleted in the same change, `govulncheck ./...` and `check-ledger.sh` clean.

## Pitfalls

- Marking rows `fixed` at merge time instead of `fixed-pending-deploy` (VUL-30).
- Verifying one region or one replica and assuming the rest match (VUL-31).
- Checking `go.mod` on `main` instead of inspecting the deployed binary by digest with `go version -m` and `govulncheck -mode binary` (VUL-30, VUL-31).
- Treating a rollback as still `fixed`: if the fix remains in source, return the rows to `fixed-pending-deploy` with the unit ID, refreshed priority and deadline recalculated from `first_seen`, clear any VEX justification and `review_by`, record the affected environments, and flag stale ignores for removal (`go-vuln-program`).
- Leaving obsolete ignores in `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml` after closing (VUL-32, VUL-07).
