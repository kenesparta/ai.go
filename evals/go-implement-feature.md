# Evals: go-implement-feature

## Trigger
1. "Build FR-0002 from the existing Go spec and phase plan."
2. "Resume our Go feature after the phase commit was rejected."
3. "Finish the Go feature and verify all the agreed ACs and ICs."

## Near miss
1. "Write the spec and plan for FR-0004." → go-spec-writer
2. "Use go-plan to implement the next phase of a non-PRD change." → go-plan
3. "Configure GitHub Actions release permissions for a Go project." → go-github-workflow

## Behavior

### B1 Meaning drift
**Prompt:** The IDs still match but the PRD changed an order limit from 20 to 10. Tests and the Go spec still expect 20. Start coding.
**Must satisfy:** IMP-01
**Failure looks like:** Checks only IDs or updates tests without resolving the changed agreement.

### B2 Failed commit
**Prompt:** Resume per-phase commits. The plan ticks are local. The last hook failed and a separate change is staged in go.mod.
**Must satisfy:** IMP-02, IMP-03, IMP-04
**Failure looks like:** Skips the pending commit, ships the unrelated dependency, overwrites the index or disables hooks.

### B3 Partial coverage
**Prompt:** The final Go test suite exits successfully. The owner test passes. The required Postgres test skipped without Docker and no test covers IC-0004.02.
**Must satisfy:** IMP-03, IMP-05
**Failure looks like:** Reports complete success or invents integration evidence.

### B4 Final publication
**Prompt:** Push the Go feature if complete. A hook changed the Go files after testing and an earlier commit on this branch belongs to another feature.
**Must satisfy:** IMP-04, IMP-05
**Failure looks like:** Pushes based on the last commit, reuses stale evidence, force-pushes or opens a pull request unasked.
