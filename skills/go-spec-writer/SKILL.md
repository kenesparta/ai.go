---
name: go-spec-writer
description: Writes Go feature specifications and phase plans from a PRD. Use when specifying an FR, preparing one delivery wave or reconciling changed contracts. Use go-implement-feature for an agreed pair and go-plan explicitly for changes without a PRD.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# go-spec-writer

Translate a selected functional requirement into two documents. Keep public contracts in the specification and ordered, checkable work in the plan. Shared conventions take precedence, then the specific skill, then `go-best-practices`. Follow existing Go code for naming and layout and the skills for rules.

## Rules

- **SPC-01** Resolve the PRD, feature, active decisions and existing documents by stable ID. A renamed feature must keep its earlier plan and history.
- **SPC-02** Partition all acceptance and integration criteria into Included and Deferred. Check the actual provider capabilities needed by this delivery. [→ details](references/scope.md#spc-02-scope-and-providers)
- **SPC-03** Agree on the Go contracts and destinations before writing the pair. Keep completed work and local changes intact on revision.
- **SPC-04** Map each Included criterion and required security check to named tests in its implementation phase. Each phase delivers observable behavior and ends with the Go gate (PLN-03).
- **SPC-05** Batch only approved features from one execution wave. Resolve shared dependencies once and serialize conflicting work. [→ details](references/scope.md#spc-05-one-wave)

## Workflow

1. Resolve the supplied PRD or select a unique `docs/plans/Spec-NNNN—*.md`. If missing, use `go-prd-writer`. Read the story map in both directions (REQ-02), the readiness status (REQ-05), feature detail and delivery graph. Resolve ambiguous names or conflicting IDs before writing.
2. Load the matching `Design-NNNN—*.md` and `docs/architecture.md` when present. Follow superseded AD and BD decisions to their active replacements. Inspect affected Go packages, provider contracts, migrations, domain vocabulary, routes, tests and project commands. Distinguish patterns to follow from violations. For a new module boundary, point to `go-architecture` for an explicit blueprint request.
3. Locate any `docs/plans/FR-NNNN-*/` by ID first. Resolve duplicate directories or multiple PRDs using the same ID by checking the source PRD and user intent. For new work, lowercase the feature name, collapse runs outside ASCII letters and digits to a hyphen, trim hyphens and fall back to `feature`. Reuse the selected directory even after a rename.
4. Agree on Essential or full scope (SPC-02). Identify prior decisions, blockers and concrete recommendations for missing details. Keep unresolved product policy explicit. For multiple features apply SPC-05 before writing.
5. Present the Included and Deferred IDs, relevant packages and signatures, validation, error kinds and codes, access checks, persistence changes, tests and plan outline. Cover public interactions with `go-api-design`, layer ownership with `go-domain`, `go-application` and `go-adapters`, and any new abstraction with `go-design-patterns`. Omit unchanged details. Use existing agreement when sufficient.
6. Write the approved [specification](assets/spec.md) and [plan](assets/plan.md) to the resolved directory. Cite decisions by ID. Scale detail to risk and mark irrelevant sections briefly. Use globally numbered steps and link them to spec sections. Keep tests with the behavior they prove. Include domain documentation changes when invariants or consumers change.
7. Compare every ID and criterion's current meaning across the PRD and both files. Verify each required capability, file, decision and test is accounted for, every plan step has a phase, and earlier completed steps survive. Report the paths, scope, blockers and decisions needing review. Implementation belongs to `go-implement-feature`.

## References

- [scope.md](references/scope.md) covers Essential scope, provider checks and batch selection.
- [spec.md](assets/spec.md) and [plan.md](assets/plan.md) are the two output templates.
