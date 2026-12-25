# Design NNNN — <name>

## 1. Design overview

<Matching PRD, outcomes, central choice and unresolved constraints.>

## 2. Stack

| Layer | Choice | Origin and evidence |
|---|---|---|
| <Go runtime, transport, store, tools or testing> | <choice> | <codebase, user constraint, agreed proposal or open question> |

## 3. Architecture

<Diagram the journey, trust boundaries, synchronous calls and asynchronous handoffs.>

| Logical module | Responsibility and authority | Owned FRs |
|---|---|---|
| <name> | <invariants, callers, collaborations> | FR-NNNN |

## 4. Data

<Owners, transactional boundaries, freshness, migrations, retention and recovery.>

## 5. Cross-cutting concerns

<Identity, authorization, errors, validation, secrets, observability, dependency failure, retry limits and testing.>

| Protected action | Misuse or failure | Control and safe result | Signal | Negative test |
|---|---|---|---|---|
| <actor and asset> | <scenario> | <enforcement point> | <safe metric> | <observable assertion> |

## 6. Deployment and environments

<Operators, environment isolation, failure domains, release, rollback, restore and cost constraints.>

## 7. NFR compliance map

| NFR | Target and conditions | Decision or open question | Measurement point, window and test |
|---|---|---|---|
| NFR-NNNN | <outcome> | AD-NNNN | <planned or observed evidence> |

## 8. Decision log

| ID | Choice | Alternative and trade-off | Origin | Revisit trigger | Status |
|---|---|---|---|---|---|
| AD-NNNN | <decision> | <why> | <source> | <observation> | <active or superseded> |

## 9. Design status

- [ ] Clarifications resolved or recorded with blocked work.
- [ ] Each FR has one owner and every NFR has a verification plan or open question.
- [ ] Approved for feature specifications.
