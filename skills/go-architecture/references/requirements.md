# Requirements

How requirements become patterns, performance budgets, and data and deployment choices. The patterns themselves live in the layer skills; this file governs when a blueprint adopts one. Every example blueprints `shop`.

Contents:

1. [ARC-08 A pattern needs its trigger](#arc-08-a-pattern-needs-its-trigger)
2. [ARC-09 Budgets are numbers with a source](#arc-09-budgets-are-numbers-with-a-source)
3. [ARC-10 Data and deployment follow the conventions](#arc-10-data-and-deployment-follow-the-conventions)
4. [Pitfalls](#pitfalls)

---

## ARC-08 A pattern needs its trigger

Conventions mark these patterns "only when needed". Each adds tables, a relay, a consumer or a dependency that every later change pays for, so the blueprint adopts one only with the requirement that triggers it, cited by ID or in the user's words.

| Pattern | Triggered by | Rule | Not a trigger |
|---|---|---|---|
| Domain events and an outbox | another context or system must react to a fact, and losing it is not acceptable | DOM-19, ADP-31 | "future integrations", a log line, a fact nobody consumes |
| Ledger | a balance someone must be able to audit or rebuild (stock, points) | DOM-25 | a counter nobody audits |
| Audit trail | someone must later answer who did what, rejected attempts included | SEC-26 | debugging, the access log (ADP-25) |
| OAuth login | users sign in with an external identity provider | SEC-25 | "social login some day" |
| Cursor pagination | a list too large to count, or one that changes while it is paged | APP-16 | an admin table of a few hundred rows |

A pattern mentioned in the inputs without its trigger goes under "Not adopted" naming the missing trigger, so nobody adds it later by habit.

**Bad**: patterns adopted for their own sake.

```text
Patterns: domain events and an outbox on every aggregate for future integrations;
an audit table; cursor pagination everywhere for scale; a Clock interface on every use case.
```

**Good**: each adopted pattern cites its trigger; the rest say why not.

```text
| Pattern         | Trigger                                                                     | Rule           | Decision |
| Events + outbox | FR-0008 "the warehouse hears about every placed order, even when it is down" | DOM-19, ADP-31 | BD-0006  |
| Ledger          | NFR-0004 "every stock movement is traceable and the balance auditable"      | DOM-25         | BD-0007  |
Not adopted: audit trail (no requirement asks who did what); cursor pagination
(customers list their own orders, tens each: PageRequest is enough).
```

## ARC-09 Budgets are numbers with a source

A budget is what `go-performance` measures against (PRF-01), so it must be a number someone stated under a condition someone can reproduce. Latency is a percentile, never an average. Each row names the app, the metric, the budget, the load, dataset or machine it holds under, and its source: an NFR, an AD or the user.

| App | Metrics that usually matter |
|---|---|
| `api` | p99 latency per route class at a stated request rate; allocs/req on hot routes; GC CPU %; peak RSS per instance |
| `worker` | lag or throughput at a stated message rate; peak RSS; GC CPU % |
| `cli` | run time on a stated dataset and machine; startup time; release binary size when distributed |
| `desktop` | cold start; peak RSS with a stated dataset; bundle or installer size |

A quality with no number ("feels instant", "runs on old laptops") becomes an open question naming the missing number and its condition (ARC-12). An app with no stated budget gets no guessed row.

**Bad**: invented numbers and adjectives as budgets.

```text
api: p99 < 200 ms, allocs/req < 100, RSS < 64 MB. CLI: fast and lightweight.
```

**Good**: stated numbers with their condition; the rest recorded as open questions.

```text
| App | Metric                 | Budget   | Holds under                       | Source   |
| api | p99, POST /orders      | ≤ 150 ms | 50 requests/s, 2 vCPU, warm pool  | NFR-0003 |
| api | peak RSS per instance  | ≤ 256 MB | the same load                     | AD-0007  |
Open: NFR-0005 "the CLI runs on the operators' old laptops" — what peak RSS,
startup time and binary size must cmd/cli fit? Blocks the CLI's budget rows.
```

## ARC-10 Data and deployment follow the conventions

Conventions already decide the store and delivery files, so the blueprint states them once and spends `BD-NNNN` decisions on departures:

| Concern | Default | Source |
|---|---|---|
| Store for `api` and `worker` | Postgres via `pgx/v5` (`pgxpool`) and `sqlc`, one `migrations/` directory | conventions §2, §6, §8 |
| Store for `desktop` | local `modernc.org/sqlite` with `//go:embed` migrations, secrets in OS keychain | conventions §6, `go-desktop` |
| Tests against Postgres | `testcontainers-go` | conventions §7 |
| CI | GitHub Actions: `gofmt -l`, `go vet`, `golangci-lint`, `go run ./tools/checkrules`, `go test -race`, `govulncheck` | PRJ-08 |
| Containers for `api` or `worker` | multi-stage Dockerfile (`CGO_ENABLED=0 -trimpath` → `distroless/static:nonroot`); compose for local Postgres | PRJ-09 |
| Production hosting | an `AD-` from the design doc, or an open question for system design | — |

A departure (a bounded cache justified by measurement, a message broker, a second store) becomes a `BD-NNNN` decision citing its trigger and, when the design doc made it, its `AD-`. A store the conventions do not cover is raised with the user before anything else (ARC-02).

**Bad**: stores and infrastructure picked by habit.

```text
Data: SQLite for cmd/api to keep it simple, Redis as a cache, Kafka between
orders and inventory. Deploy on Kubernetes.
```

**Good**: defaults stated once, one departure with its trigger, hosting left to system design.

```text
Store: Postgres via pgx/v5 and sqlc for api and worker; one migrations/ (conventions).
BD-0008 Message transport for the outbox relay: the queue AD-0006 names (FR-0008).
CI, Dockerfile and compose as go-project generates them.
Open (system design): production hosting; the PRD and design doc name none.
```

## Pitfalls

- `OrderEvent` recorded on every transition with no consumer to drain it. Breaks ARC-08 (DOM-19).
- Using a status-only SQL guard when an order's lines can change while still placed: APP-05 requires a revision on `orders`, without forcing version columns onto unrelated tables (ARC-08).
- Giving a latency budget as an average, or without the load/machine condition, so no benchmark or soak test can fail it. Breaks ARC-09.
- Copying a memory or GC budget from another service instead of leaving it open. Breaks ARC-09.
- Adding a second database engine to keep one context "independent" when Postgres already serves the module. Breaks ARC-10.
