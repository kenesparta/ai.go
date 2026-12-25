# Delivery evidence

## IMP-02 Resume from evidence

**Bad**

The last checkbox is ticked. Move on even though the commit hook rejected the preceding phase.

**Good**

Inspect `git status --short`, `git diff --cached`, `git diff`, untracked paths and history from the intended base. Compare plan steps with actual code, test results and the requested mode.

- With no commit requested, preserve the index. Local changes can prove implementation once validated.
- With a single commit requested, include all earlier pending feature phases in validation.
- With per-phase commits requested, revalidate a pending phase and complete its authorized commit before advancing. Check the actual commit and retained work after hooks.

Record a missing test or failed check as pending even if the implementation exists. Confirm ownership before staging ambiguous work.

## IMP-04 Isolate the change

**Bad**

Tests pass with an unrelated local dependency edit. Commit everything staged and push the branch because its last commit looks right.

**Good**

For requested commits confirm the feature branch, base and ownership before staging. Use the project's branch conventions and `go-github-workflow` when applicable. Keep unrelated files, hunks, staged changes and untracked work intact. When changes overlap, isolate the intended tree or resolve ownership before committing.

Validate the parent plus the exact proposed changes, including file modes, new files, deletions, renames, earlier feature phases and plan ticks. With unrelated edits, use a disposable clean worktree or equivalent isolation. If a feature fails without an excluded edit, identify that dependency. A mixed-tree run alone cannot establish the delivery result.

For authorized commits, inspect the exact changes to each path, stage only feature-owned work and keep hooks. Check the resulting commit tree and remaining staged and working changes. A hook can modify the delivery after testing.

For requested publication verify remote, base, destination and current branch tip, every outgoing commit including merged history, and the combined diff. Require a fast-forward for an existing destination. Isolate and revalidate unrelated history before publishing or leave publication pending. A push request alone authorizes neither a pull request nor a deployment.

## IMP-05 Grade the delivery

**Bad**

The command returned zero. Mark every criterion green, including skipped database tests.

**Good**

For each Included ID, check every mapped test and assertion on the final tree. A failing required result means fail. Missing mappings, stale evidence, unavailable suites and skips mean unverified unless another required test already failed. Pass only when all required evidence is present and successful.

Suppose `TestPlaceConfirmShipIdempotentAndOwnerScoping` passes but the required database test skips. The application refusal has evidence. The full criterion still lacks proof of unchanged persisted data. Report it as unverified.

For the overall result, name a blocker first, then missing scope, observed failures, then gaps in required verification. Show all issues even when several apply. Reserve success for a complete delivery with passing required checks, including required smoke and denial tests. Report Deferred IDs separately without grading them.
