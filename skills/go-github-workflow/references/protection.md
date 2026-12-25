# Branch, tag and environment protection

## GIT-04 Bind checks to observed jobs

Use the confirmed upstream `repo=OWNER/REPO` and a successful tested `sha`. The following reads assume the default branch is `main`. Substitute the actual branch, URL-encoded for API paths. Inspect each relevant ruleset detail, including inherited rules at their source.

```bash
gh api --paginate "repos/$repo/rulesets?includes_parents=true&per_page=100"
gh api --paginate "repos/$repo/rules/branches/main?per_page=100"
gh api "repos/$repo/branches/main/protection"
gh api --paginate "repos/$repo/commits/$sha/check-runs?per_page=100" \
  --jq '.check_runs[] | [.name,.app.id,.conclusion,.details_url] | @tsv'
gh api --paginate "repos/$repo/commits/$sha/status?per_page=100"
gh api "repos/$repo/actions/permissions/workflow"
```

**Bad** Guess the check name from the workflow filename and trust any integration that reports the same name.

**Good** Verify the check and source app on the PR head or tested merge revision and on the queue revision. Test an intentional failure. Preserve protected branch settings, stricter inherited rules, signing and the existing queue. Require PRs, thread resolution, stale review dismissal, current checks and no bypass, deletion or force push.

Use **standard** with zero approvals only for a solo maintainer who cannot self-approve. For a team use **hardened** with independent review, trusted code owners, last-push approval and signed commits. Inspect the last matching CODEOWNERS entry for each workflow, CI helper and CODEOWNERS itself, including ownerless exceptions. Ensure the resolved teams can review.

## GIT-05 Separate release authority

**Bad** The release app can bypass the same ruleset for tag creation, deletion and updates. A job dispatched from a feature branch can access release keys.

**Good** Create two active rulesets covering every release namespace. Match patterns to the workflow and module directory. A single `*` in a ruleset does not cross `/`.

- `tag-create` restricts creation to one approved actor. Use only a dedicated release GitHub App in hardened mode. A repository role can include many humans.
- `tag-lock` blocks updates and deletion with **no** bypass. In hardened mode enforce commit signatures and independently verify the annotated tag and signer (GIT-06).
- Protect the `release` environment with custom policies of type **tag** limited to the same patterns. Reject unneeded branch policies. Hardened environments require independent reviewers with self-review and admin bypass disabled. Validate the complete reviewer list. Keep publishing and deploy credentials out of repository-wide secrets and ordinary dispatch jobs.

```bash
gh api "repos/$repo/environments/release"
gh api --paginate "repos/$repo/environments/release/deployment-branch-policies?per_page=100"
gh api --paginate "repos/$repo/actions/secrets?per_page=100" --jq '.secrets[].name'
gh api "repos/$repo/immutable-releases"
```

## Render and compare offline

Use the trusted installed skill's absolute path as `SKILL`. Run from a trusted directory outside the target checkout. Save a reviewed policy independently of the snapshots, using actual branch, checks, numeric app IDs, approved review count, release patterns and creator. These values illustrate the file format.

```json
{
  "profile": "hardened",
  "branch": "main",
  "reviews": 1,
  "checks": [{"context": "Go gate", "integration_id": 77}],
  "tags": ["refs/tags/v*", "refs/tags/release/*"],
  "creator": {"actor_type": "Integration", "actor_id": 88, "bypass_mode": "always"}
}
```

```bash
go run "$SKILL/scripts/rulesets.go" --help
go run "$SKILL/scripts/rulesets.go" default policy.json
go run "$SKILL/scripts/rulesets.go" tag-create policy.json
go run "$SKILL/scripts/rulesets.go" tag-lock policy.json
gh api "repos/$repo/rulesets/$id" > snapshot.json
go run "$SKILL/scripts/rulesets.go" tag-lock policy.json snapshot.json
```

Without a snapshot, the helper prints a proposed repository ruleset. Compare each mode against its own full detail response in a private temporary directory. Missing or hidden bypass data, different check bindings, changed order or stricter settings require review. The helper compares selected fields only. Check other rules, applicable source, freshness, environment, signatures, permissions and interactions separately. No local file enforces GitHub policy.

For authorized changes, preserve and merge existing settings before any full replacement. Create missing rules once. Read back each result and verify effective controls before enabling publication. Keep publishing disabled on unknown protection. Reconcile after timeouts before retrying.
