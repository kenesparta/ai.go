---
name: go-api-design
description: Designs Go service contracts. Use when choosing REST, RPC, query or async APIs, Richardson levels, HATEOAS, ETags, idempotency, cursor pagination, bulk operations, OpenAPI, versioning or sunset. Use go-adapters for net/http handlers and go-security for access policy.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Go API design

Design what a client can send, observe, retry and discover at a Go service boundary. Keep contract decisions in the app, typically `internal/api/httpapi`. The shared conventions win over this skill, which wins over `go-best-practices`. In an existing project the code is the source of truth for naming and layout, and this skill for rules.

Use `go-application` for commands and ports, `go-adapters` for concrete handlers, error serialization and storage, `go-security` for authentication and authorization, and `go-ui` for generated client bindings.

## Rules

### Style and resources

- **API-01** Choose resource HTTP, typed RPC, a query projection or asynchronous delivery per caller's access pattern, coupling and latency budget. Keep decisions in plain Go values and functions so tests need no transport runtime (ADP-02). [Boundary examples](references/routes.md#api-01-choose-by-caller)
- **API-02** Start resource HTTP at Richardson Level 2 with meaningful methods, statuses and RFC 9457 errors (ADP-28). Add Level 3 hypermedia when clients need to discover actions or navigate results. [Levels](references/routes.md#api-02-choose-the-http-surface)
- **API-03** Derive method, path template, typed ID expansion, `Location`, `Allow` and published paths from the registration catalog (ADP-08). Include implicit HEAD for ServeMux GET patterns to keep discovery accurate. [Router test](references/routes.md#api-03-share-one-catalog)
- **API-04** Give new lifecycle intents a subordinate resource under the opaque aggregate ID (DOM-07, DOM-20, APP-18). Preserve published paths during migration so existing clients can still act. [Cancellation](references/routes.md#api-04-model-the-intent)
- **API-05** Embed owned snapshots on detail reads, reference independent aggregates by public ID and project summaries for collections (APP-04). This bounds payloads and round trips. [Shape](references/routes.md#api-05-size-the-representation)

### Hypermedia when clients discover actions

- **API-06** Derive actions from the current caller, ownership and lifecycle state. Use the existing permission matrix and an exhaustive status switch (`exhaustive`), deny unknown values and enforce the actual request separately (SEC-02, SEC-04, SEC-06). [Decision table](references/links.md#api-06-filter-actions)
- **API-07** Order typed relations deterministically in a Go slice, pair each action with a method and a generated target, and follow every advertised action in a router test (ADP-09). [Wire checks](references/links.md#api-07-test-the-wire)
- **API-08** Advertise only reachable targets free of private data (SEC-14, SEC-15). Prefer RFC 8288 `Link` headers for navigation on collections and downloads so the body format stays intact. [Navigation](references/links.md#api-08-keep-navigation-small)

### Reliability and cost

- **API-09** Authorize before checking validators. Scope ETags to the selected representation and revision, use weak comparison for `If-None-Match` reads and strong comparison for `If-Match` writes. Carry the checked revision through the atomic update (APP-05, ADP-11). [Conditional requests](references/reliability.md#api-09-preserve-the-checked-revision)
- **API-10** Require a bounded `Idempotency-Key` when retrying a POST could duplicate effects. Persist caller, concrete target, key, request fingerprint and outcome atomically. Reauthorize before replay, reject mismatches with 409 and specify retention. [Retries](references/reliability.md#api-10-make-retries-safe)
- **API-11** Return 202 only after durable acceptance. Give a scoped status URL in `Location`, `Retry-After` guidance and terminal results so callers can recover from a disconnect. [Long jobs](references/reliability.md#api-11-track-durable-work)
- **API-12** Bound typed filters and sort keys (APP-16, ADP-14). For large or moving feeds, bind opaque cursors to caller, query and a unique position so page boundaries survive ties. [Pagination](references/reliability.md#api-12-page-without-losing-ties)
- **API-16** Bound total batch and query work, authorize each item and selected field, define atomicity and correlate each outcome. One cheap HTTP request can trigger many expensive operations. [Batches](references/reliability.md#api-16-bound-the-whole-request)

### Documentation and compatibility

- **API-13** Verify Go descriptors or an OpenAPI or AsyncAPI contract against real adapters. Reconcile deployed hosts, audiences, versions and routes so an undocumented deployment cannot disappear from review. [Inventory](references/evolution.md#api-13-verify-the-inventory)
- **API-14** Prefer additions that preserve old client behavior. Test old and new clients and explicitly version incompatible wire or semantic changes to support staged rollouts. [Compatibility](references/evolution.md#api-14-check-both-directions)
- **API-15** Signal deprecation, migration and eventual retirement separately. Verify removal at every gateway and router before declaring a version retired. [Retirement](references/evolution.md#api-15-retire-a-resource)

## Workflow

1. Identify the callers, the existing route catalog, access policy and compatibility promises. Record which decisions apply to the requested change.
2. For each affected operation, specify method and target, allowed caller, typed input, success, problem codes, limits and retry behavior. Include discovery links only where chosen.
3. Demonstrate the contract with the real Go router and `httptest`. Check one success and the relevant failure boundaries, including unauthorized reads, concurrent retries or old clients when applicable. Distinguish observed results from proposed tests.

## References

- [routes.md](references/routes.md) for boundary choices, maturity levels, route templates and a compiling create-and-follow test.
- [links.md](references/links.md) for HATEOAS, form actions and pagination headers.
- [reliability.md](references/reliability.md) for validators, keys, async completion, cursors and query budgets.
- [evolution.md](references/evolution.md) for self-documentation, deployment inventory, versioning and removal.
