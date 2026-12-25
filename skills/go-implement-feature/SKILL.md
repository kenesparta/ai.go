---
name: go-implement-feature
description: Implements a Go PRD feature from spec.md and plan.md. Use when building or resuming FR work, validating phases, or reporting acceptance and integration evidence. Use go-spec-writer if the contracts or phase plan need writing.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# go-implement-feature

Implement an agreed Go feature in validated phases. Report the tested revision or proposed tree, with results for every Included acceptance and integration criterion. Shared conventions take precedence, then the specific skill, then `go-best-practices`. Follow existing Go code for naming and layout and the skills for rules.

## Rules

- **IMP-01** Check the current PRD, active decisions, provider capabilities and assertions against the agreed scope before editing. Matching IDs alone miss changed thresholds and failure behavior.
- **IMP-02** Reconcile plan ticks with history and pending changes in the requested commit mode. Resume at the first incomplete step, including any rejected commit. [→ details](references/delivery.md#imp-02-resume-from-evidence)
- **IMP-03** Validate each isolated phase with the project Go gate. Separate new failures, verified baseline failures and unavailable checks to avoid hiding regressions.
- **IMP-04** Preserve unrelated work and limit commits and publication to the verified, authorized changes. [→ details](references/delivery.md#imp-04-isolate-the-change)
- **IMP-05** Recheck the final delivery tree and report every Included criterion and required security check from actual executed results. [→ details](references/delivery.md#imp-05-grade-the-delivery)

## Workflow

1. Locate the selected `docs/plans/FR-NNNN-<slug>/spec.md`, `plan.md` and their source PRD. Resolve ambiguities by source, ID and path. Missing or inconsistent documents go to `go-spec-writer`. For a change without a PRD, `go-plan` is available by explicit request.
2. Rebuild the complete criterion set from PRD §5, §6.1 and §6.2. Compare Included and Deferred sets, numeric thresholds, units, error outcomes, provider contracts and any applicable security controls (SPC-02). Follow superseded AD and BD references. Verify each required capability exists in code, including shared foundations. Report any missing dependency by feature and capability.
3. Resolve changes to Included behavior, ambiguous scope or missing product decisions before editing affected code. An accepted open question supplies no answer. Keep Deferred changes out of scope. Record harmless adaptations such as an existing file name. Never silently weaken a contract, test or gate.
4. Inspect the requested phase range, branch, index and local work (IMP-02). Implement each selected slice with its tests using `go-domain`, `go-application`, `go-adapters` and `go-security` for the affected layers. Tick only verified work. Preserve partial progress and identify pending steps.
5. Run the documented project check matching CI. Where absent, use the applicable Go checks below. Reproduce new failures, correct their cause and rerun. If the same issue persists without new evidence, report the blocker and continue independent verification. A known regression in the slice blocks dependent phases.
6. Compare the final result against the entire component list, contracts, migration requirements and test mappings. Recheck changed files after repairs or hooks and repeat final validation. Report in chat using [the delivery report](assets/report.md). Respect requested limits on phases, checks, commits and publication. State how they affect coverage.

## Go validation

- Check the exit status of `gofmt -l .` and require empty output. Run `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules` where provided, and `go test -race -count=1 -v ./...` from the module root. Use the project's read-only module settings (PRJ-04) and any CI-specific build tags or migration checks (PRJ-08).
- Inspect per-test results and reasons for skips. A successful command with no matching tests or skipped integrations grants no coverage. Use fresh verbose test output or `go test -json` for mapped tests. Preserve command failures when collecting logs.
- Exercise affected routes through the real router, persistence against local disposable Postgres, and binaries with local configuration where applicable. Check the outcome, including effects that must stay absent. Missing services, tools or authorized credentials leave those checks unverified. Use only authorized environments.
- To classify a failure as pre-existing, reproduce it on the unmodified baseline or cite equivalent evidence. If the baseline is unknown, report uncertainty. A passing dependency scan cannot demonstrate an access rule.

## References

- [delivery.md](references/delivery.md) covers resume, worktree isolation, commits, publication and evidence grading.
- [report.md](assets/report.md) gives the final status and per-criterion report.
