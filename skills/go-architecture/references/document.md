# Blueprint document

Where `docs/architecture.md` lives, how its sections and `BD-NNNN` decision IDs stay stable over time, and how requirements trace through it. Every example blueprints `shop`.

Contents:

1. [ARC-13 One document, one shape](#arc-13-one-document-one-shape)
2. [Updating an existing blueprint](#updating-an-existing-blueprint)
3. [Pitfalls](#pitfalls)

---

## ARC-13 One document, one shape

One file holds the module blueprint, in the template's shape, so every later reader (`go-plan`, `go-performance`, `go-project`, a reviewer) finds each section in the same place. It lives at `docs/architecture.md` in the module root.

- **Existing module**: write or update `docs/architecture.md` in place.
- **New project**: the module directory does not exist yet. Write `docs/architecture.md` next to the PRD and design doc, or in a `docs/` directory the user names, and state that path in the proposal (ARC-03). It moves into the module's `docs/` after scaffolding (ARC-14).

Decisions carry `BD-NNNN` IDs: four digits, sequential, never reused. When a decision changes, add a new row with the next ID and mark the old row `Superseded by BD-NNNN` so feature specs, plans and commit messages citing the old ID stay traceable. Defaults adopted unchanged from conventions §2–§9 are stated once in §6 (Data and deployment) and need no `BD-NNNN` ID unless the blueprint departs from them.

When a PRD or design doc exists, §9 (Traceability) accounts for every input item with zero drops:
- Every `FR-NNNN` maps to one bounded context and the apps that expose it.
- Every `NFR-NNNN` maps to a `BD-NNNN` decision, a budget row in §7, or `"not applicable: <reason>"`.
- Every design module maps to a bounded context, a cross-context port, or an app.
- Every `AD-NNNN` maps to the `BD-NNNN` applying it or `"taken as given"`.

**Bad**: the blueprint scattered across several files, with deleted or renumbered decisions.

```text
docs/adr/0001-apps.md, docs/adr/0002-contexts.md, docs/packages.md
BD-0003 (was BD-0005 before the worker was dropped): ...
```

**Good**: one `docs/architecture.md`; changed decisions supersede and never overwrite.

```markdown
| ID | Decision | Choice | Why | Source | Status |
|---|---|---|---|---|---|
| BD-0002 | Worker app | `cmd/worker` + `internal/worker` | FR-0007 parcel-dispatched message | FR-0007 | Superseded by BD-0011 |
| BD-0011 | Worker app | `cmd/worker` + `internal/worker`, also runs outbox relay | FR-0008 warehouse notification | FR-0008 | Agreed |
```

## Updating an existing blueprint

When extending a module that already has `docs/architecture.md`:
1. Read `docs/architecture.md` alongside `go.mod`, `internal/`, `cmd/` and `docs/domain/`.
2. Propose only the new or changed sections in chat: new apps, contexts, import edges, ports, patterns, budgets, milestones and the new or superseded `BD-NNNN` rows.
3. Keep every existing `BD-NNNN` row intact, marking changed rows `Superseded by BD-NNNN`.
4. Leave unaffected context sections and already-completed milestones untouched so historical traceability stays accurate.

## Pitfalls

- Spreading module decisions across multiple ad-hoc markdown files outside the allowed `docs/` layout (PRJ-10). Breaks ARC-13.
- Deleting or renumbering a `BD-NNNN` row when a decision changes. Breaks ARC-13.
- Leaving an FR, NFR or design module missing from the Traceability table. Breaks ARC-13 (ARC-01).
- Creating `BD-NNNN` rows that repeat unchanged convention defaults instead of stating them once in §6. Breaks ARC-13.
