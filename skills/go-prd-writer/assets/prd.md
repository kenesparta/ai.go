# Spec NNNN — <name>

## 1. Executive summary

<Primary actor, journey and intended product outcome.>

## 2. Problems and opportunities

<Observed problem, evidence, affected group and opportunity.>

## 3. Target audience and stakeholders

<Roles, privileges, private information and decision owners.>

## 4. Goals

<Outcome, baseline, target, unit, measurement window and source.>

## 5. User stories (capabilities)

### US-NNNN · <title>

As <actor>, I need <capability> so that <outcome>.

- AC-NNNN.01 — Given <conditions>, when <action>, then <observable result>.
- AC-NNNN.02 — Given <failure or non-owner>, when <action>, then <safe outcome and absent effects>.

## 6. Functional requirements

### 6.1 Summary

| Feature | Capability | Source stories |
|---|---|---|
| FR-NNNN | <name> | US-NNNN |

### 6.2 Detail

#### FR-NNNN · <name>

- Essential scope — <smallest usable behavior and limits>
- Full-scope additions — <only when agreed>
- Error handling — <refusals, conflicts and recovery>
- Provides — <outputs and consumers>
- Consumes — <provider FR and required input, or none>
- Integration criteria — IC-NNNN.01 <provider input, consumer action, outcome including provider failure> (omit when nothing consumed)

## 7. Non-functional requirements

| ID | Quality | Target and conditions | Source | Verification |
|---|---|---|---|---|
| NFR-NNNN | <quality> | <threshold, unit, workload and window> | <origin> | <evidence> |

## 8. Dependency graph

| Order | Feature | Priority | Dependencies |
|---|---|---|---|
| 1 | FR-NNNN | <1–3> | None |

### Foundational features

<If applicable, list shared setup in serial order.>

### Execution waves

- Wave 1 — <root FR IDs>

### Priority levels

1. Essential
2. Important
3. Optional

```mermaid
graph TD
    FR-NNNN[FR-NNNN Name]
```

## 9. Out of scope

<Exclusions and agreed deferrals by ID and reason.>

## 10. Glossary

<Business words and meanings by context.>

## 11. Spec status

- [ ] All open questions resolved or explicitly accepted as open.
- [ ] Stories, dependencies, integration criteria and waves checked.
- [ ] Owner approved the next stage.
