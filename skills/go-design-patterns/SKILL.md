---
name: go-design-patterns
description: Selects and refactors Go design patterns. Use when comparing GoF patterns, constructors, functional options, Strategy, State, Decorator, middleware or Observer in Go. Use go-hexagonal for dependency direction and go-domain for aggregate implementation.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Choose a pattern for Go code

Use the smallest Go representation that preserves the caller's contract. Shared conventions take precedence, then this skill, then `go-best-practices`. Existing code supplies names and layout, skills supply rules.

## Rules

- **PAT-01** Identify a change that the proposed pattern isolates. Show the concrete alternative and the extra types, state or calls each design costs. If removing the pattern preserves the required variation and makes the caller clearer, remove it.
- **PAT-02** Separate construction from lifetime. Keep required values visible at the call site, validate the completed configuration once and give resource cleanup a single owner. [Construction choices](references/construction.md#pat-02-construction-and-lifetime)
- **PAT-03** Pass a typed function for a single varying algorithm. Keep policy selection outside the loop and error handling with the caller. Use a small consumer interface when variants must implement a cohesive group of operations (BP-21, BP-22). [Pricing strategies](references/behavior.md#pat-03-strategy-as-a-function)
- **PAT-04** Choose an Adapter to translate a contract and a Decorator to preserve it while adding behavior. Forward every required method explicitly when promoted methods could bypass policy. [Composition](references/composition.md#pat-04-protect-the-whole-contract)
- **PAT-05** Write down middleware entry, early return and unwind order. Test the first refusal and the last cleanup as well as success. A cache hit or retry must preserve access control, context and response semantics. [Order tests](references/composition.md#pat-05-short-circuit-order)
- **PAT-06** Distinguish variable policy from a closed lifecycle, and in-process observation from a durable fact. Model the transition and delivery guarantees before selecting State, Command or Observer. [Behavioral choices](references/behavior.md#pat-06-state-and-delivery)

## Workflow

1. Read the actual Go caller and its tests. Name the change driver, invariant, owner of mutable state and failure behavior. When teaching a named pattern, explain its Go equivalent even when production code needs no new type.
2. Pick the relevant family below. Compare only plausible candidates against the same concrete change. For example a price policy changes an algorithm, a carrier integration translates an external contract and a query cache wraps the existing contract.
3. Show the call site, where variants are wired and the smallest change to add one more variant. Prefer package-local functions and concrete constructors. Avoid registries populated by `init`, reflection-based factories and a generic patterns package.
4. Exercise old and new behavior with matching fixtures. Check error identity, cancellation, authorization, copies and event counts where relevant. Run `go test -race` for shared state. Route measured overhead to `go-performance`, port ownership to `go-hexagonal` and aggregate rules to `go-domain`.

## References

- [construction.md](references/construction.md) covers the creational patterns and functional options.
- [composition.md](references/composition.md) covers structural patterns, wrapping and middleware order.
- [behavior.md](references/behavior.md) covers behavioral patterns, deterministic policy and reliable delivery.
