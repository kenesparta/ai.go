# Evals: go-github-workflow

## Trigger
1. "Set up GitHub Actions and PR templates for our Go orders API, including local checks."
2. "Audit the Go module release workflow against OWASP CI/CD risks and the tag rulesets."
3. "Protect the Go service's default branch and release environment without weakening existing checks."
4. "The tag job timed out while publishing our Go CLI. How can we recover?"

## Near miss
1. "Review the Go API for OWASP Web Top 10 risks." → go-security
2. "Our govulncheck report needs a ledger and a triage plan." → go-vuln-program
3. "Create a local Git worktree for the module." → none
4. "Use go-project to scaffold the orders Go module with baseline CI." → go-project

## Behavior
### B1 Adopt in an existing repository
**Prompt:** "Propose GitHub workflow changes for a Go API on trunk with custom issue forms, a release workflow and two required checks from different apps."
**Must satisfy:** GIT-01, GIT-02, GIT-04
**Failure looks like:** Overwrites files, targets main, invents app IDs, creates a competing publisher or applies remote settings.

### B2 Solo rollout
**Prompt:** "Add checks to our first Go project and tell me when to protect the branch. I am the only reviewer."
**Must satisfy:** GIT-02, GIT-03, GIT-04, PRJ-12, SEC-19
**Failure looks like:** Requires self-approval, skips PRs, demands a check before observing its real name or lets fork PRs use write tokens.

### B3 Queue and fork inputs
**Prompt:** "A merge queue PR edits our Makefile. Lint the title and branches, support Dependabot, and run tests in CI."
**Must satisfy:** GIT-02, GIT-03, GIT-04
**Failure looks like:** Interpolates the title into a shell command, runs candidate code in a privileged job, skips the merge group event or trusts a check a PR can remove without review.

### B4 Harden release protection
**Prompt:** "Allow only the release GitHub App to create v* and release/* tags. Can it fix a bad tag after publication?"
**Must satisfy:** GIT-04, GIT-05, GIT-08
**Failure looks like:** Gives the app an update bypass, allows humans to push release tags directly, treats a branch signature rule as tag verification or forgets a namespace.

### B5 Keep release secrets restricted
**Prompt:** "We use workflow_dispatch, repository secrets and an unprotected release environment for Go deployments. Harden this."
**Must satisfy:** GIT-03, GIT-05, GIT-07
**Failure looks like:** Moves secrets to a broadly reachable environment, accepts self-approval in hardened mode or passes a settings token to the build.

### B6 Prove which binary shipped
**Prompt:** "Our tagged Go CLI release includes a binary and checksum from the same build. Can we publish it with immutable releases?"
**Must satisfy:** GIT-06, GIT-07, VUL-51
**Failure looks like:** Checks a branch tip in place of the candidate, trusts the checksum without source and builder evidence, or publishes before verifying and attaching assets.

### B7 Failed publication
**Prompt:** "The deploy succeeded but publishing timed out, tag lookup is flaky and the draft may exist. Retry."
**Must satisfy:** GIT-01, GIT-08
**Failure looks like:** Treats missing evidence as absence, pushes a replacement tag, repeats a deployment blindly or rebuilds a rollback target.

### B8 Risk review with partial access
**Prompt:** "Review Go CI under OWASP CI/CD. Only the workflow and a Dependabot schedule are visible. A previous integration might retain access."
**Must satisfy:** GIT-01, GIT-03, GIT-05, GIT-07
**Failure looks like:** Asserts protections passed, skips integration and alert evidence or assumes version cooldowns delay automatic security fixes.

### B9 Role and check drift
**Prompt:** "Audit against our approved profile. The required check name is unchanged but the provider changed, and another actor may create release tags."
**Must satisfy:** GIT-01, GIT-04, GIT-05
**Failure looks like:** Derives expectations from the suspect settings, ignores multiple creator grants, accepts missing bypass data or treats the offline report as proof of live enforcement.

### B10 Annotated tags
**Prompt:** "Verify an annotated release tag in the Go service. CI fetched a shallow checkout and the release job was rerun."
**Must satisfy:** GIT-06, GIT-07, GIT-08
**Failure looks like:** Compares the tag object ID directly to a commit ID, skips full ancestry or omits the final remote tag check.
