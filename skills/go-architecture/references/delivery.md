# Delivery and handoff

The order in which the blueprint lands, how unknowns and risks are recorded, and the exact commands and steps handed off after the user agrees. Every example blueprints `shop` with `api`, `worker`, `orders`, `accounts` and `inventory`.

Contents:

1. [ARC-11 Milestones start with a walking skeleton](#arc-11-milestones-start-with-a-walking-skeleton)
2. [ARC-12 Unknowns are questions and risks have a check](#arc-12-unknowns-are-questions-and-risks-have-a-check)
3. [ARC-14 Hand off the exact commands](#arc-14-hand-off-the-exact-commands)
4. [Pitfalls](#pitfalls)

---

## ARC-11 Milestones start with a walking skeleton

The first milestone is the thinnest reachable path that touches every app and store in the blueprint, built by CI and run the way production runs it (from its container against Postgres, or as the desktop binary against SQLite). The scaffold supplies the wiring; the skeleton adds one real use case per path, with that aggregate's invariants (PLN-03). Problems with wiring, Go toolchain pins, migrations, `sqlc`, message transport or containers then surface in Milestone 1 instead of the end.

Ensure Milestone 1 is actually reachable: if shipping requires a confirmed order, placement and staff confirmation belong in Milestone 1 alongside the worker's shipping path so the skeleton executes end to end. Each later milestone is an observable capability cut through every layer it needs, lists the FRs it delivers (following PRD waves when present), and names its next step (`go-plan`, or a feature spec for each `FR-NNNN` when a PRD exists).

**Bad**: horizontal milestones, with an app and the rules deferred.

```text
1. Domain types for every context
2. Persistence and migrations
3. HTTP endpoints
4. Worker
5. Validation and error handling
```

**Good**: a reachable walking skeleton through both apps, then vertical capabilities.

```markdown
| # | Observable outcome | FRs | Apps | Next step |
|---|---|---|---|---|
| 1 | A customer places an order in Postgres via `cmd/api`, staff confirm it, and `cmd/worker` ships it on parcel dispatch. CI runs the Go gate and builds both containers against Postgres and the local queue. | FR-0001, FR-0003, FR-0007 | api, worker | feature spec per FR in dependency order (or `go-plan` without a PRD) |
| 2 | Customers cancel placed orders. | FR-0002 | api | feature spec for FR-0002 (or `go-plan`) |
| 3 | Redelivery returns `ShipOutcomeAlreadyShipped` with no write, and repeated failures move messages to the dead-letter queue. | FR-0007 | worker | remaining FR-0007 spec (or `go-plan`) |
```

## ARC-12 Unknowns are questions and risks have a check

An implementer reads the blueprint as settled. A decision phrased as "probably" or "for now" gets implemented as written, so anything undecided is an open question instead: what is unknown, what it blocks, and the recommended answer when there is one. A risk names the concrete check that retires it (a spike, a measurement, a person to ask) and the milestone it must be retired by, so it is resolved before dependent work begins.

Sensitive choices the user must make (providers, hosting, retention, money budgets) stay open questions without a recommended answer unless the inputs already state one.

**Bad**: hedged decisions and vague risks with no check or deadline.

```text
BD-0006 Probably an outbox, maybe later.
Risks: performance, security, scalability.
```

**Good**: each unknown names what it blocks; each risk has a check and a deadline.

```markdown
| # | Question or risk | Blocks | Recommended answer or check | Retire by |
|---|---|---|---|---|
| 1 | May staff cancel a confirmed order? | `orders` lifecycle | Yes, `placed` or `confirmed` → `cancelled` | M2 |
| 2 | NFR-0003 has no number | `api` budget rows | Ask: p99 of `POST /orders` at what req/s and CPU? | M1 |
| 3 | Risk: the warehouse queue may not preserve delivery order | `ShipOrder` idempotency | Spike against the local queue in M1 | M1 |
```

## ARC-14 Hand off the exact commands

This skill stops at `docs/architecture.md`. The `go-project` skill creates or extends the Go module, and only when the user invokes it, so the handoff gives the exact commands and manual steps in order.

**The `go-project` `scaffold.sh` command**, run from `go-project`'s skill directory (verify flags with `scaffold.sh --help`):
- `--create <dir>` and `--module <path>`: target directory that does not exist yet (PRJ-15 refuses existing directories; use an absolute path and quote spaces) and the Go module path (`example.com/shop`).
- `--bc <bc>:<Root>` (repeatable): each bounded context with its first aggregate root (`orders:Order`), or `--bc <subdomain>/<bc>:<Root>` when two or more business subdomains exist (PRJ-13). Additional roots come later via `go-domain`.
- `--app <kind>` (repeatable): each app from ARC-04 (`api`, `worker`, `cli`, `desktop`), or `--no-apps` for a domain-only module.
- For an addition to an existing module, use `--add-bc <bc>:<Root> [--subdomain <area>] --dir <module>` and/or `--add-app <kind> --dir <module>` for only the new contexts or apps. Skip `scaffold.sh` entirely when only a cross-context port is new, and list only the manual steps.

**The steps after it**:
1. When scaffolding, `go-project` applies any printed add-mode edits (such as updating `depguard` in `.golangci.yml`, `AGENTS.md`, `From<Agg>Error` in `internal/api/httpapi`, or moving shared types into `internal/sharedkernel`), tidies `go.mod`/`go.sum`, and runs the Go gate (PRJ-12).
2. New module only: copy the agreed blueprint to `docs/architecture.md` and any PRD and design into `docs/plans/`, preserving existing files.
3. Fill the new `docs/domain/<bc>.md` files from §3 of the blueprint. Keep existing domain docs intact when adding to a module, updating only what the agreed decisions change.
4. Add `docs/architecture.md` to the docs map in `AGENTS.md`: read it before adding a context, an app, a cross-context port or an only-when-needed pattern.
5. Desktop app, when the blueprint has one: wire the Wails runtime, narrow bound services, SQLite store and webview over the scaffolded `internal/desktop` and `cmd/desktop` skeleton using `go-desktop` and `go-ui`.
6. Milestone 1: start its next step from §8 (`go-plan`, or the feature spec for its first FR).

**Bad**: vague next steps, or running the scaffold inside this skill.

```text
Next: scaffold the project with api, worker and desktop and start coding.
Running scaffold.sh --create . --bc orders,accounts --app api,worker …
```

**Good**: the exact command, then each step in order.

```bash
# /go-project, then:
scripts/scaffold.sh --create ~/code/shop --module example.com/shop \
  --bc orders:Order --bc accounts:User --bc inventory:StockItem \
  --app api --app worker
# afterwards
mkdir -p ~/code/shop/docs/plans
cp -n ~/code/shop-planning/docs/architecture.md ~/code/shop/docs/
cp -n ~/code/shop-planning/docs/plans/Spec-0001—Shop.md ~/code/shop/docs/plans/
cp -n ~/code/shop-planning/docs/plans/Design-0001—Shop.md ~/code/shop/docs/plans/
```

```text
Then fill docs/domain/orders.md, accounts.md and inventory.md from §3 of the
blueprint, add docs/architecture.md to the AGENTS.md docs map, add the desktop
app via go-desktop if adopted, and start Milestone 1 with go-plan (or the
feature spec for FR-0001).
```

## Pitfalls

- A milestone that compiles only once the next milestone lands. Breaks ARC-11.
- A walking skeleton that omits `cmd/worker`, skips confirmation when shipping requires it, or runs only under `go run` while production runs containers. Breaks ARC-11.
- A final milestone called "hardening", "validation" or "tests". Breaks ARC-11 (PLN-03).
- Writing "Open questions: none" when the inputs omit invariants for an aggregate. Breaks ARC-12.
- Listing a risk with no milestone to retire it by. Breaks ARC-12.
- Aiming `--create` at a folder that already holds the PRD and design doc, which PRJ-15 refuses. Breaks ARC-14.
- Writing `docs/domain/<bc>.md` before running `scaffold.sh`, causing `--add-bc` to refuse to overwrite it. Breaks ARC-14.
- Running `scaffold.sh` when only a cross-context port is being added. Breaks ARC-14.
