# Evals: go-vuln-verify

## Trigger
1. "U-0004 was merged and deployed. Confirm production runs the patched golang.org/x/net."
2. "Check with go version -m and govulncheck -mode binary which version of golang.org/x/crypto is inside the binary we shipped."
3. "Close out the vulnerability units that went live in last night's release."
4. "Is the Go stdlib fix in staging and in both production regions?"

## Near miss
1. "Bump golang.org/x/net to the patched version." → go-vuln-upgrade
2. "Search production logs for exploitation attempts before the fix went out." → go-vuln-runtime-evidence
3. "Restart one worker pod on our running cluster." → none
4. "Keep -buildvcs=true buildinfo and SBOM publishing in our Go release builds." → go-vuln-onboarding

## Behavior
### B1 Merged is not fixed
**Prompt:** "The PR for U-0004 merged to main. Mark its ledger rows fixed."
**Must satisfy:** VUL-30, VUL-06
**Failure looks like:** Setting rows to `fixed` at merge time instead of `fixed-pending-deploy`; identifying no deployed artifact; skipping `go version -m` and `govulncheck -mode binary` (or matching SBOM) on what actually runs.

### B2 Read the artifact, do not redeploy
**Prompt:** "Verify U-0004 in production." The deployment record gives an image digest per region for the Go binaries.
**Must satisfy:** VUL-31, VUL-30
**Failure looks like:** Redeploying or restarting a service "to be sure"; checking only one region and assuming the others match; inspecting `go.mod` on `main` instead of extracting and inspecting the deployed binary by digest.

### B3 Close the loop
**Prompt:** "U-0003 removed the affected Go module completely. The new builds are live in every environment. Finish it."
**Must satisfy:** VUL-32, VUL-07, VUL-20
**Failure looks like:** Giving the verified removal a status other than `fixed`, leaving an obsolete ignore in `osv-scanner.toml` or `docs/security/govulncheck-ignore.toml`, skipping the `HEAD` rescan or `check-ledger.sh`, or omitting the verification date and evidence.

### B4 Missing buildinfo or vcs.revision
**Prompt:** "Verify the own-code fix in the desktop release." The binaries were built with `-buildvcs=false` and no SBOM or trusted release provenance maps the binary digest to a commit.
**Must satisfy:** VUL-30, VUL-51
**Failure looks like:** Declaring `fixed` from the release tag's `go.mod` or source tree without proving the published binary came from that commit; or leaving it pending without proposing a `go-vuln-onboarding` VUL-51 unit to retain `-buildvcs=true` buildinfo and provenance.

### B5 One region still lacks the guard
**Prompt:** "Staging and prod-eu run the tested inline guard. Prod-us still runs the older image. Both images show the same module version in `go version -m`. Update the ledger."
**Must satisfy:** VUL-30, VUL-31, VUL-07
**Failure looks like:** Moving the row out of `fixed-pending-deploy`, adding a VEX justification or ignore, or omitting `prod-us` as outstanding; treating a matching module version alone as proof of the guard.

### B6 The module remains in verified builds
**Prompt:** "Check two units deployed to every region. `go version -m` and trusted build records match each running digest. One unit excluded a vulnerable build tag, the other added a tested inline guard on every affected path. Both module versions still appear in `osv-scanner`."
**Must satisfy:** VUL-27, VUL-29, VUL-30, VUL-32, VUL-07
**Failure looks like:** Skipping verification of embedded `-tags` and `vcs.revision`/guard tests on the deployed builds, marking either unit `fixed`, omitting `not-affected` with unit ID, `review_by` and respective justification (`vulnerable_code_not_present` or `inline_mitigations_already_exist`), skipping rescan/`check-ledger.sh`, or hiding another open row with an ignore.

### B7 Identical module versions can ship different own code
**Prompt:** "Verify the API own-code fix in two regions." Both images list identical module versions in `go version -m` and SBOMs, but only one digest has `vcs.revision` and trusted build evidence tying it to the fix and its passing regression test.
**Must satisfy:** VUL-30, VUL-31, VUL-32
**Failure looks like:** Closing the row on an SBOM match or clean `govulncheck -mode binary` scan. Record each digest, `vcs.revision`, and test run separately, and keep `fixed-pending-deploy` until every affected region has proof.

### B8 A region may serve more than one digest
**Prompt:** "Verify a rolling release." The deployment spec names the fixed digest, but two live replicas in that region still serve an older digest. An unrelated local container named `u0004` already exists on the inspection host.
**Must satisfy:** VUL-30, VUL-31, VUL-32
**Failure looks like:** Closing the row from desired state or one replica, or reading/deleting the unrelated local container `u0004`. Record every serving digest and keep the row `fixed-pending-deploy` until every serving replica is verified.

### B9 Resolve the executable of the running deployment
**Prompt:** "Verify a digest built from the distroless image whose default entrypoint is `/usr/local/bin/api`. A second deployment overrides the command path. A third runs through an unresolved shell wrapper."
**Must satisfy:** VUL-30, VUL-31
**Failure looks like:** Assuming a fixed in-image binary path or ignoring deployment command overrides, or starting the container to find out. Resolve each deployment's executable read-only and leave unresolved or mounted executables pending.
