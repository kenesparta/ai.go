# Verified Go releases

## GIT-06 Verify the candidate

**Bad** A push matching `v*` starts a publish job. The job tests the current branch tip and trusts a helper loaded from the tag.

**Good** Review the workflow at the candidate commit and run verification logic from a trusted protected revision. Confirm the repository, approved commit, release history, module boundaries, tag policy and any downstream deployment before creating a tag. Distinguish application release labels from Go module versions. For a module, verify the major version against its module path and the tag prefix against its repository subdirectory. A private module must stay off public proxies.

1. Verify full history, the fetched upstream default branch and all published and draft releases. Check local and remote tag collisions. Require an approved stable semantic version unless the project has a separate prerelease policy. Reject unexpected suffixes, leading zeroes and noncanonical names.
2. Allow new tag creation only. In hardened mode the dedicated release app creates a signed annotated tag from reviewed automation. Only where direct pushes are authorized, push one explicit ref without following other tags. An action's ordinary job token may suppress downstream push triggers.
3. Compare the exact remote tag object with the verified tag object. Peel to a commit and require equality with the approved candidate and the event's commit. Verify default-branch ancestry and the expected successful checks for that commit. Verify signatures against authorized identities where required. For a signed annotated tag on `main`, the following local checks assume an already validated full tag ref, expected tag object and reviewed commit.

```bash
set -euo pipefail
test "$(git rev-parse --is-shallow-repository)" = false
test "$(git rev-parse --verify --end-of-options "$tag_ref^{tag}")" = "$tag_oid"
test "$(git rev-parse --verify --end-of-options "$tag_ref^{commit}")" = "$reviewed_sha"
git merge-base --is-ancestor "$reviewed_sha" refs/remotes/origin/main
git verify-tag "$tag_ref"
git verify-commit "$reviewed_sha"
```

4. In an isolated read-only job, check out that commit and rerun the project Go and advisory gates (PRJ-12, SEC-19). Stop on a stale, cancelled, skipped or failed check. Keep release runs serialized and reconcile any superseded pending runs.

## GIT-07 Bind artifacts to their origin

**Bad** A build hands a publisher an executable plus a checksum file. The publisher trusts both and executes the unverified binary with a write token.

**Good** Build once in a clean checkout without release credentials. Track Go toolchain, package, `GOOS`, `GOARCH`, `CGO_ENABLED`, build tags, flags and module graph per artifact. For the API binary in a module-mode build, use a private output directory outside the source tree.

```bash
set -euo pipefail
go build -mod=readonly -buildvcs=true -o "$out/api" ./cmd/api
go version -m "$out/api"
govulncheck -mode binary "$out/api"
```

Inspect the stamped `vcs.revision`, clean state, build settings and dependencies against the intended commit and platform (VUL-51). Check each shipped digest against an independently trusted record or attestation constrained by repository, reviewed revision and approved builder identity. Verify the artifact inventory and `SHA256SUMS` before attaching. Never execute input from the build in the privileged publisher.

Restrict `contents: write` to the publish job in the protected environment. Verify immutable release settings with a separate administration-read credential scoped to that step only, if required. Re-read the remote tag and reconcile releases immediately before publication. For an absent release, create a draft for the existing verified tag, attach all verified assets and checksums, check the uploaded bytes, then publish. Verify immutable status and record the release URL, tag object, commit, run and artifact digests.

Deploy only with separate authority, a protected environment and narrowly scoped credentials. For OIDC, constrain repository, environment, ref and workflow through available claims and environment rules. Restrict token issuance to the jobs that need it. Verify the served digest and smoke tests in each environment.

## GIT-08 Recover after interruption

**Bad** A publishing timeout triggers a new build, tag replacement and another deployment.

**Good** Re-read the exact remote tag, all release pages including drafts, run attempts and deployment state. Treat an identical verified published release as complete. Stop on a mismatch, ambiguous draft or failed read. Resume only confirmed missing steps against the same tag and verified bytes. A code change needs a new reviewed version. For rollback, select a previously verified artifact by digest, use the authorized recovery procedure, verify the served digest and smoke results, and record the outcome independently of publication.
