---
name: go-hexagonal
description: Reviews and refactors Go hexagonal architecture (ports and adapters). Use when tracing imports, inverting dependencies, wiring a composition root or testing adapter interchangeability. Use go-ddd for business boundaries and go-adapters for a concrete integration.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Ports and adapters in Go

Trace one behavior across the module. Shared conventions take precedence, then this skill, then `go-best-practices`. Existing code supplies the naming and layout, skills supply the rules.

## Rules

- **HEX-01** Draw runtime calls and Go imports separately. Follow local helpers to the actual dependency. Keep infrastructure and reverse imports out of the application, domain and shared kernel (DOM-01, APP-17, PRJ-06, `tools/checkrules`).
- **HEX-02** Map each driving adapter to the concrete entry point and each external effect to a consumer-owned contract. Show the constructor call that connects them. This makes a missing or wrongly scoped dependency visible.
- **HEX-03** Account for authority and scope at every crossing. Trace actor, cancellation, deadline, transaction ownership, resource lifetime and error translation from entry to return. Keep the same business decision reachable from every driver.
- **HEX-04** Run one behavioral contract against interchangeable adapters. Include absence, wrong owner, stale revision and canceled context when relevant. Assignment checks establish only method compatibility. [Contract example](references/slice.md#hex-04-one-contract-for-both-implementations)
- **HEX-05** Migrate one operation behind a characterization test. Cut over at wiring with one active write path and a rollback point. Delete the old path once observed behavior and failure semantics match. [Extraction steps](references/slice.md#hex-05-extract-one-write)

## Workflow

1. Start with one route, command or message. Read its test, permissions, transaction and startup wiring. In a trusted module inspect direct imports with `go list -f '{{.ImportPath}} {{join .Imports " "}}' ./internal/...`. Use `go list -deps ./cmd/api` for reachability under the actual build tags. A dependency of the binary alone does not identify the importing package.
2. Compare the two graphs. For cancellation the API calls `CancelOrder.Execute`, which calls `OrderRepository.Update` at runtime. The app imports application and domain. Application imports its own domain. The Go implementation depends inward even when control flows outward.
3. Mark the first wrong edge by path and symbol. Replace a driver type or external DTO at that seam with domain inputs and explicit outcomes. Use `go-application` for ports and commands, `go-adapters` for transport and persistence, `go-security` for authentication. A pure owner-scoped read can use APP-07. Keep one-off tools small.
4. Wire in the app's startup path, with cleanup on partial startup failure. A worker or desktop binary wires its own adapters (ARC-04). Run the same cases through each driver, comparing the intent, authorization and observable effects. Each driver keeps its own wire errors.
5. Report the offending imports, minimal change, affected tests and results. Run the module's dependency checks and race tests where available. Distinguish skipped infrastructure tests. A proposed change in business ownership goes to `go-ddd`. Reserve the blueprint for an explicit `go-architecture` request.

## References

- [slice.md](references/slice.md) walks a cancellation from HTTP to an owner-scoped repository. Read for dependency inversion, common tests and incremental extraction.
