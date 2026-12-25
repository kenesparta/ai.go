# FR-NNNN — <feature>

## 1. Technical summary

- Source PRD — <path and feature ID>
- Included — <US, AC and IC IDs, expected behavior and failure outcomes>
- Deferred — <remaining AC and IC IDs, capability and agreed reason>
- Constraints — <NFRs, limits and decisions, with sources>
- Assumptions — <approved technical defaults and outstanding blockers>

## 2. Architecture impact

<Caller, owning context, use case, ports, adapters, data ownership and effects. Cite active AD and BD decisions.>

## 3. Technical decisions

<Choice, evidence, rejected alternative, trade-off and any migration or compatibility issue.>

## 4. Component summary

| Go package or file | Responsibility and changed contract | Phase |
|---|---|---|
| <path> | <role, signature, error kind> | <number> |

## 5. API contracts

<Inputs, authority, limits, output, errors, replay and compatibility for each changed interaction.>

## 6. Data model

<Structural invariants, policy checks, persistence constraints, ordering, transaction and migration strategy.>

## 7. Testing strategy

| AC, IC or required control | Decision | Package and test | Input, expected outcome and forbidden effects | Phase |
|---|---|---|---|---|
| <ID> | <AD or BD> | <path and Test name> | <exact assertion> | <number> |
