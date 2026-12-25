---
name: go-ddd
description: Maps strategic domain-driven design (DDD) in Go. Use when discovering bounded contexts, ubiquitous language, aggregate boundaries, upstream authority or anti-corruption layers. Use go-domain for entity code and go-hexagonal for import direction.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Discover the domain in a Go module

Use this skill when the business meaning or owner of a decision is unclear. Shared conventions take precedence, then this skill, then `go-best-practices`. Existing Go code supplies names and layout, skills supply rules.

## Rules

- **DDD-01** Elicit one successful and one rejected example in business language for each disputed term. Give the actor, intent, decision, fact and consequence. The rejected example often reveals a second meaning.
- **DDD-02** Map each upstream authority to its downstream consumer. Specify the translation, missing or unknown values and the exact freshness point before choosing a shared type. [Compare two Go types](references/context-map.md#ddd-02-same-word-different-contracts)
- **DDD-03** Challenge a proposed aggregate with two conflicting commands. Name what must be true after either commits and who can reject the loser. Keep projections and historical copies outside the decision about write ownership.
- **DDD-04** Specify the outcome of timeout, retry and late delivery for each cross-context decision. Distinguish a question, an accepted command and a past fact before choosing a synchronous port or a durable event. [Work through a reservation](references/context-map.md#ddd-04-a-commitment-needs-an-authority)
- **DDD-05** Prove a boundary change with witness cases from both sides. Identify existing producers, stored values, replay behavior, affected Go packages, migration order and the observation that permits retiring the old mapping.

## Workflow

1. Read the relevant `docs/domain/` files, tests and Go constructors. Follow a real operation from a request or message to the fact it records. Flag disagreements between the brief and code. Keep consequential unknowns open with a question that distinguishes the proposed outcomes.
2. Pair each term with its unit, valid range, identity, lifecycle and owner. Try a concrete counterexample before merging concepts. Share only semantics that change together across contexts (DOM-24). Model a foreign identity locally or translate in an app adapter (APP-17).
3. Test the boundary against time. If accounts changes a delivery address, should yesterday's placed order change? If the answer is no, name when the address was captured, who can correct it and which readers need which version (DOM-17). Treat an invariant as a condition on commits, even if the screen joins several roots.
4. For one local atomic operation use APP-14. For independent commitments name the authority for each and the business remedy when only one succeeds. Do not invent a background process, an extra service or an event without a consumer (ARC-08).
5. Return the smallest useful context map and decision table, then the package implications. Include competing interpretations, a test that distinguishes them and any unanswered business question. When documentation is in scope update `docs/domain/<bc>.md`. Keep the module blueprint in the explicitly requested `go-architecture` workflow.

Use `go-domain` for invariants, `go-application` for command and port contracts, `go-hexagonal` for adapter placement and `go-security` for trust boundaries. Where a single vocabulary and one simple write explain the whole operation, say so and stop splitting.

## References

- [context-map.md](references/context-map.md) shows the Go model, the race for the last unit and a protocol migration. Read it when terms overlap or several owners participate in an outcome.
