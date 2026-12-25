# Adopt GitHub checks in a Go repository

## GIT-01 Scope the work

Read the contribution policy, local status, default branch and upstream. Check existing templates at root, in `docs/`, in `.github/` and at organization level. Map the Go modules, tools, build tags, CI entry points, signing requirements, protected paths and release triggers. Redact remote credentials. A missing remote leaves remote settings unknown.

**Bad** A successful run on a fork is used as evidence that the upstream protects the same branch.

**Good** Verify `gh repo view "$repo" --json nameWithOwner,url,isFork,defaultBranchRef` and the host identity. Record each observed control, source, timestamp, gap and proposed fix. Keep a review read-only, including local files.

## GIT-02 Preserve the contribution loop

**Bad** Copy an entire starter over existing issue forms and add another release workflow triggered by the same tag.

**Good** On a topic branch, compare each asset below to its destination. Add only requested missing files, review differences and merge customizations deliberately. Keep current checks until replacements pass and policy is updated. On a new repository, establish the approved initial base before requiring PRs.

| Asset within this skill | Destination | Check before adopting |
|---|---|---|
| `assets/ISSUE_TEMPLATE/bug.yml`, `feature.yml` | `.github/ISSUE_TEMPLATE/` | Keep existing form IDs, private vulnerability channel and routing. |
| `assets/pull_request_template.md` | `.github/pull_request_template.md` | Preserve multiple templates, risk prompts and project-specific evidence. |
| `assets/gitmessage` | `.gitmessage` | Preserve local hooks and any `commit.template` setting. Configure a clone only on request and once every active branch has the file. |

Default to `type/short-description` for branches and `type(scope): summary` for PR titles and non-merge commits. A branch such as `fix/123-atomic-export` can carry `fix(export): preserve the original file on failure`. Use the project's grammar when present. For squash-only projects that accept work-in-progress commits, enforce the final title. Test bot branches, generated reverts and malformed input before enabling checks. Do not bypass Go checks for bots.

Review staged files, tests and acceptance evidence before a PR. For an authorized merge, check the current PR head, review decision, resolved threads, required checks and queue status. Match the reviewed head SHA. Verify the resulting default-branch push run. Release authorization is separate.

## GIT-03 Isolate the Go gate

**Bad** A privileged pull request job checks out the contributor's Go code, interpolates the title directly in `run`, restores a shared writable cache and passes a deployment token to `go test`.

**Good** Use `pull_request`, pushes to the actual default branch and `merge_group` with `checks_requested` when queued. Use the event revision. Allow no secrets, set `contents: read`, disable credential persistence and isolate runners and cache writes from trusted builds. Pass metadata through environment variables as quoted data. Keep untrusted code out of privileged triggers such as `pull_request_target` and downstream release jobs. Pin each external action and reusable workflow by reviewed full commit SHA.

1. Read the project's actual gate before running it. For a scaffolded module, preserve formatting, vet, lint, `go run ./tools/checkrules`, `go test -race ./...`, migration checks, `govulncheck`, binding checks and scheduled fuzzing (PRJ-12, SEC-19, ADP-18). Keep daily advisory and ledger checks when configured.
2. Test from each module root. Compare `go.mod` and `go.sum` with `go mod tidy -diff`, run `go mod verify` and use `-mod=readonly` in module mode. Match the project's explicit vendor policy for vendored builds. Inspect workspace and replacement directives. Record Go toolchain and build inputs without leaking private proxy credentials.
3. Use a stable unique check name. Avoid path filters or skipped jobs that hide an untested revision. Run `actionlint` and demonstrate both a failing fixture and a corrected run in a disposable checkout. Confirm the actual job ran for a PR and, when enabled, a merge group.
4. Map Dependabot `gomod` entries to each module directory and `github-actions` to the repository root. Check the schedule and version cooldown independently. Cooldowns do not delay security PRs. Verify alerts, update settings and required checks for security fixes separately. Preserve full action SHAs.
