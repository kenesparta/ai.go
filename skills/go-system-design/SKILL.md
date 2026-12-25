---
name: go-system-design
description: Designs Go systems from a PRD. Use when choosing service boundaries, data ownership, consistency, resilience or deployment and mapping NFRs to architecture decisions. Use go-infrastructure-design for capacity or cloud reviews and go-architecture explicitly for the module blueprint.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# go-system-design

Produce the project-wide design for a Go product. The design sets service and data boundaries while the Go blueprint owns packages, ports and application wiring (ARC-02). Shared conventions take precedence, then the specific skill, then `go-best-practices`. Follow existing Go code for naming and layout and the skills for rules.

## Rules

- **SYS-01** Identify the selected PRD and record each decision's origin. Preserve existing Go constraints and surface conflicts before proposing a migration.
- **SYS-02** Give every feature one responsible module and trace critical journeys to the authoritative write, including replay and partial failure. [→ details](references/journeys.md#sys-02-follow-the-write)
- **SYS-03** For each trust boundary record the asset, actor, misuse, control, safe failure, detection signal and negative test. [→ details](references/journeys.md#sys-03-test-the-denial)
- **SYS-04** Give each NFR one row linking its target and verification method to decisions or an open question. A chosen service alone cannot prove the target.
- **SYS-05** Preserve decision history by superseding IDs and trace changes through delivery dependencies, specs and tests. A stable criterion ID can hide changed behavior.

## Workflow

1. Use the supplied PRD or resolve a unique `docs/plans/Spec-NNNN—*.md`. For older repositories check the established location. Resolve ambiguity by number and title. Use `go-prd-writer` if the requirements need writing. Identify actual unresolved questions and §11 readiness (REQ-05). Keep accepted gaps open and identify which choices they block.
2. Inspect existing `go.mod`, entry points, ownership documents, migrations, deployment configuration and CI as relevant. Mark observed constraints as codebase evidence. Distinguish product requirements, user decisions and proposals. Ask only about choices the evidence leaves open.
3. Compare the smallest feasible topology with its credible alternative under the same load, consistency, isolation and operating constraints. Decide who owns each invariant. Use `go-ddd` to clarify conflicting meanings, `go-hexagonal` to review dependency direction and `go-api-design` for interaction style when needed. Keep signatures, paths, schemas and concrete Go patterns for the blueprint or feature spec.
4. Trace one consequential write and an unavailable dependency. Apply `go-security` to control placement, authorization and disclosure. Record denial, retry, replay and recovery tests. Carry any requested external control identifiers through the design without claiming compliance.
5. Quantify NFRs from evidence. For latency specify journey, percentile, load and window. For availability define eligible and good events, target and error budget. For recovery record tolerable downtime and data loss independently. For capacity name the steady and burst workloads, tests and limiting resource. Mark missing decisions `[NEEDS CLARIFICATION: <question>]`. Surface incompatible targets, budget or staffing.
6. Write [the nine-section design](assets/design.md) as `docs/plans/Design-NNNN—<name>.md` for the matching PRD. Resolve existing documents by number. Allocate each non-obvious choice the next unused `AD-NNNN` and record origin, trade-off and revisit trigger. Check exact FR and NFR coverage and resolve every cited AD. Explain inapplicable sections.
7. Report the path, unanswered questions, risks and next verifications. Use `go-infrastructure-design` for deployment detail. If explicitly requested, `go-architecture` maps decisions to the module and `go-project` scaffolds it. Otherwise pass the active decisions to `go-spec-writer`.

## Revisions

Retain the earlier decision marked “Superseded by AD-NNNN”. Find references in `docs/architecture.md`, specs, plans, tests and operations. Identify what needs reconciling even if IDs are unchanged. When a new dependency changes PRD §8, propose the complete graph update under REQ-04, including consumption, criteria and every affected wave. Apply only an authorized, validated revision.

## References

- [journeys.md](references/journeys.md) covers topology, data, delivery and access failures using orders.
- [design.md](assets/design.md) supplies the decision log and coverage tables.
