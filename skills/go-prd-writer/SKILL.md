---
name: go-prd-writer
description: Writes product requirements for Go projects. Use when turning a brief into a PRD with stories, acceptance and integration criteria, or reviewing feature dependencies and delivery waves. Use go-system-design for architecture decisions.
license: MIT
metadata:
  author: kenesparta
  version: "1.1.0"
---

# go-prd-writer

Turn a Go project brief into one English product requirements document (PRD). Focus on user outcomes and the evidence that would establish them. Shared conventions take precedence, then the specific skill, then `go-best-practices`. Follow existing Go code for naming and layout and the skills for rules.

## Rules

- **REQ-01** Identify the actor, primary journey and measurable outcome. Keep product constraints separate from implementation preferences so an incidental choice of Go package cannot become a requirement.
- **REQ-02** Keep IDs stable across revisions. Check both directions of the story-to-feature map and record agreed deferrals by ID and reason so a story cannot vanish during planning.
- **REQ-03** Give each story observable success and failure criteria and each consumed datum an integration criterion. Include what an unauthorized caller cannot learn or change (SEC-04).
- **REQ-04** Derive delivery order, waves and diagram from the same dependency table. Detect unknown edges and cycles before saving. [→ details](references/dependencies.md#req-04-build-waves)
- **REQ-05** Confirm scope and open questions before finalizing the eleven sections. Accepting a question as open leaves the affected decision unresolved.

## Workflow

1. Read the brief and relevant `docs/plans/`, `docs/domain/`, `docs/architecture.md` and existing Go entry points. Distinguish current behavior from desired changes. Reuse names and existing requirement IDs.
2. Summarize what the product does and ask only for missing decisions. Cover actors and permissions, essential and optional capabilities, failure paths, goal metrics, integration providers and exclusions. Record a required platform or constraint as an NFR. Pass preferences such as a router choice to system design.
3. Put `[NEEDS CLARIFICATION: <specific question>]` in each unresolved cell or criterion. Never guess limits, recovery windows, lockout policy, costs or availability. Confirm the scope and any deliberate gaps with the user, using prior agreement when available.
4. Fill [the PRD template](assets/prd.md). Allocate unused four-digit IDs in each family, keeping gaps from retired entries. Number `AC-NNNN.MM` within story `US-NNNN` and `IC-NNNN.MM` within consuming feature `FR-NNNN`. A feature can have several stories. Preserve the exact IDs when wording changes and flag affected downstream specifications.
5. Cross-check unique IDs, story coverage, each consumed input against a matching provider output and criterion, and the entire build order (REQ-04). From the skill directory run `go run scripts/waves.go < "$draft"` on the draft PRD. Compare its output with §8. Verify each quality requirement has a source and a measurable target or open question. Leave the previous document intact on unresolved structural errors.
6. For a new document use `docs/plans/Spec-NNNN—<name>.md`, choosing the next unused number and a single safe filename. Update the selected PRD in place for revisions. Resolve ambiguous targets before writing. Report its path, counts, unresolved questions and any technical preferences.

## Handoff

Count real clarification questions, excluding template instructions. With open questions, mark the first box of §11 only when the owner accepts those specific gaps. Revisit that status when questions change. Once ready, use `go-system-design` for open system choices or `go-spec-writer` for the first ready feature on an established design.

## References

- [dependencies.md](references/dependencies.md) covers graph validation, ordering and shared Go startup work.
- [waves.go](scripts/waves.go) checks the two feature tables offline and computes order and waves. Run with `--help` for usage. Review the diagram and shared foundations separately.
- [prd.md](assets/prd.md) supplies all eleven sections, including the fields later stages read.
