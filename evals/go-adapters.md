# Evals: go-adapters

## Trigger
1. "Add a GET /orders/{id} handler using net/http ServeMux that returns the order to its owner."
2. "Write the pgx/v5 and sqlc Postgres repository implementing OrderRepository."
3. "Our Go API returns 500 when an order doesn't exist and 400 for everything else. Fix the error mapping to RFC 9457."
4. "Add a Go worker using errgroup that consumes ParcelDispatched messages and calls ShipOrder."
5. "Add signal.NotifyContext graceful shutdown, config loading and slog request logging to internal/api."
6. "Port the orders HTTP handlers from net/http ServeMux to chi/v5."
7. "Implement the Go OrderRepository interface in internal/api/pgstore using pgx.Tx and an outbox."

## Near miss
1. "An order must not ship before it is confirmed; enforce it in Order." → go-domain
2. "Write the PlaceOrder use case and its Catalog port interface." → go-application
3. "Implement JWT verification and Argon2id password hashing." → go-security
4. "Scaffold a new Go module with an API and a worker." → none
5. "Why does go test -race flag this slice append in a helper?" → go-best-practices
6. "Define the OrderRepository interface for CancelOrder without a database." → go-application
7. "Design the retry and hypermedia contract for the Go orders API." → go-api-design
8. "Draw runtime calls and imports across this Go service." → go-hexagonal

## Behavior

### B1 Full-text search
**Prompt:** "Add full-text product search: `GET /catalog?q=...` matching name and description using `pgx/v5`."
**Must satisfy:** ADP-30, ADP-14, ADP-15, ADP-03
**Failure looks like:** User text joined into `to_tsquery` (operator characters cause a Postgres syntax error and a 500); SQL built with `fmt.Sprintf`; no `LIMIT`; no rune cap on `q`.

### B2 Mark an order shipped
**Prompt:** "Add `POST /orders/{id}/shipment` for the warehouse. Here is `PgOrderRepository`; add what's missing."
**Must satisfy:** ADP-11, ADP-17, ADP-04, ADP-05, ADP-07
**Failure looks like:** `SELECT` the status, check it in Go, then run an unconditional `UPDATE ... WHERE id = $1`; `tag.RowsAffected()` never checked; the `pgx` error discarded instead of wrapped in `NewOrderInfraError`; HTTP 200 returned when nothing changed.

### B3 Map errors to HTTP
**Prompt:** "Map `*domain.OrderError` to HTTP responses in `internal/api/httpapi`. Clients need a stable code to switch on."
**Must satisfy:** ADP-04, ADP-05, ADP-28, ADP-06
**Failure looks like:** A `default:` branch in the `OrderErrorKind` switch hides new variants from `exhaustive`; HTTP status logic placed inside `internal/orders/domain`; a 500 body leaking `pgErr.Error()`; `code` derived from `err.Error()`; plain-text `http.Error` responses for bad JSON or bad path IDs.

### B4 Load an order from its row
**Prompt:** "Write `OrderRow` and `toDomainOrder` converting a Postgres row into `*domain.Order`."
**Must satisfy:** ADP-10, ADP-16
**Failure looks like:** Parse errors ignored or panicking; an unknown status defaulting to `StatusPlaced`; lines failing `ParseSKU` silently skipped with `continue`; `shipped_at` stored as a non-null `TIMESTAMP` with an epoch sentinel instead of nullable `TIMESTAMPTZ` and `*time.Time`.

### B5 Collect validation errors
**Prompt:** "`POST /orders` stops at the first invalid field. The frontend wants every field error in one response."
**Must satisfy:** ADP-29, ADP-28, ADP-03
**Failure looks like:** Early `return` on the first field error; returning 400 instead of 422; a response body omitting `fields`; echoing the rejected input value inside `fields` or `detail`.

### B6 Publish events reliably
**Prompt:** "When an order is placed, publish `OrderPlaced` to the message broker from `internal/api`."
**Must satisfy:** ADP-31, ADP-20
**Failure looks like:** The use case publishes after `Insert`, so a crash between them loses the event (or publishes twice with an outbox); the outbox row written with `*pgxpool.Pool` outside the order's `pgx.Tx`; `json:"..."` tags added to `domain.OrderEvent`; `json.Marshal` error ignored.

### B7 Consume messages
**Prompt:** "Write the worker consumer for `ParcelDispatched` messages that calls `ShipOrder`."
**Must satisfy:** ADP-20, ADP-31
**Failure looks like:** Ack before the transaction commits; a `(consumer, message_id)` row written in a separate transaction alongside `ShipOrder` (the use case's idempotency and conditional write handle dedupe here); a redelivery for an already shipped order dead-lettered instead of acked; a failing message requeued forever; unbounded `go func()` per delivery.

### B8 Wire the app
**Prompt:** "Set up `internal/api` and `cmd/api/main.go`: config from env, `pgxpool.Pool`, routes, and tests against the router."
**Must satisfy:** ADP-22, ADP-23, ADP-24, ADP-25, ADP-26
**Failure looks like:** `application.NewPlaceOrder` called inside each handler; a new `pgxpool.Pool` per repository; config read from `./config.json` relative to cwd; `os.Setenv` in parallel tests; no request ID in the `slog` access log; `r.URL.RawQuery` (with PII) logged.

### B9 Add an admin CLI command
**Prompt:** "Add a Cobra CLI command in `internal/cli` and `cmd/cli/main.go` that marks an order shipped when the warehouse message was lost."
**Must satisfy:** ADP-21, ADP-11, ADP-31, ARC-04
**Failure looks like:** `internal/cli` imports `internal/api` or its repository. Or the CLI runs a raw SQL `UPDATE orders SET status = 'shipped'` directly, bypassing `ShipOrder`, revision checks and outbox; takes the database URL as a CLI flag; calls `os.Exit` inside `internal/cli`; or mixes `fmt.Println` logs into stdout.

### B10 CLI with `--json` output and interactive confirmation
**Prompt:** "Add `--json` and an interactive confirmation prompt (`--quiet` skips it) to the `orders ship` Cobra subcommand."
**Must satisfy:** ADP-21
**Failure looks like:** Progress lines or child-process output written to `os.Stdout` when `--json` is active; prompting whenever `stdin` is a terminal without also checking `stdout` is a terminal and `!quiet && !json` (hanging under `go test` or pipes).

### B11 A new column on a table with rows
**Prompt:** "Orders can carry an optional gift note of up to 200 runes. Add it end to end: migration, `OrderRow` mapping and `PlaceOrderRequest` field."
**Must satisfy:** ADP-18, ADP-10, ADP-16, ADP-03
**Failure looks like:** Adding the column by editing an applied migration (`migrations/20261009000001_orders.sql`) instead of creating a new migration file; `NOT NULL` with no default or backfill on a populated table; storing `""` instead of `NULL` / `*string`; omitting the 200-rune cap on the request DTO.

### B12 Keep one aggregate ordered
**Prompt:** "Publish two outbox events for the same order using concurrent relays. Delay the first retry and try again after the retry limit."
**Must satisfy:** ADP-31
**Failure looks like:** A locked, delayed or failed predecessor allows a successor row for the same aggregate through, or blocks unrelated orders from progressing.

### B13 Stop an idle worker
**Prompt:** "Shut down a worker with free concurrency slots while its broker stream remains open and idle."
**Must satisfy:** ADP-20, ADP-26
**Failure looks like:** Blocking forever waiting for the next delivery prevents graceful shutdown, or canceling the receive discards an already delivered message without settling it.

### B14 Exercise the real router
**Prompt:** "Start the API via `api.Build` and `api.Run` on `127.0.0.1:0`, log in, then fetch another customer's order and try again anonymously."
**Must satisfy:** ADP-22, ADP-26, ADP-05
**Failure looks like:** Tests bypass authentication by injecting an actor directly without verifying the bearer path, or the test server leaks goroutines because shutdown never runs.

### B15 Nested address errors
**Prompt:** "Return field errors for blank street, city and postal code alongside an invalid SKU and quantity on `POST /orders`."
**Must satisfy:** ADP-29
**Failure looks like:** The first blank address component stops validation and hides the other address, SKU and quantity errors.

### B16 Retry a CLI shipment
**Prompt:** "Run the `orders ship --json` CLI command twice with different timestamps."
**Must satisfy:** ADP-21, APP-20
**Failure looks like:** The second JSON output prints the caller's submitted timestamp as though the order stored it instead of reporting `already_shipped`.

### B17 Guard all edits
**Prompt:** "Two writers loaded the same order. The first changed quantity and the second confirms its stale copy against Postgres."
**Must satisfy:** ADP-11, ADP-19
**Failure looks like:** The second write overwrites the updated lines or emits `OrderConfirmed` instead of returning `ErrOrderConflict` when `tag.RowsAffected() == 0`.

### B18 Inconsistent stored lines
**Prompt:** "Load orders from Postgres for editing, detail and listing. One order has mixed currencies. Another has no lines. A third overflows `int64` total."
**Must satisfy:** ADP-10, ADP-11, ADP-15, ADP-19
**Failure looks like:** An `INNER JOIN` drops the empty order, the list query silently omits a corrupt row, or the SQL sums EUR and USD cents under `min(currency)`. The owner must receive `ErrOrderCorrupt` (500), while another customer still gets not found / empty list.

### B19 Supervise worker delivery goroutines
**Prompt:** "A broker delivery handler can fail settlement or panic. Stop the worker cleanly and report failure to its caller."
**Must satisfy:** ADP-20, ADP-26, BP-13
**Failure looks like:** A settlement error is ignored, a failing delivery leaves other in-flight goroutines orphaned without draining, the worker reports `nil` error on failure, or `concurrency <= 0` deadlocks the worker.

### B20 Keep chi permissions on every route
**Prompt:** "Port the place-order route to `chi/v5`. Only customers may place orders. Test anonymous requests, a staff token, a customer token and a route missing its permission middleware."
**Must satisfy:** ADP-08, ADP-05, SEC-02, SEC-06
**Failure looks like:** Authentication middleware alone populates the handler's `Actor`, so a route missing `require(perm)` still runs for any authenticated caller, or the staff test never asserts 403.

### B21 A malformed config file
**Prompt:** "Start the API with malformed `config.json` containing a secret token string. Repeat with a wrong field type."
**Must satisfy:** ADP-24, SEC-14
**Failure looks like:** Raw `json.Unmarshal` text or secret contents appear in stderr, logs or wrapped startup errors instead of a safe error category and offset.

### B22 Preserve the shipment instant
**Prompt:** "Publish an `order.shipped` outbox row after a long relay outage, then replay the event after an uncertain acknowledgment. The projection needs the time the order shipped."
**Must satisfy:** ADP-31, ADP-19
**Failure looks like:** `ClaimBatch` omits `occurred_at`, the publisher omits the envelope timestamp, the projection substitutes delivery time, or the retry generates a new `event_id`.

### B23 A slow broker consumes the first retry delay
**Prompt:** "The broker times out after the first retry interval has already elapsed. Keep a failed outbox head from being retried immediately."
**Must satisfy:** ADP-31, BP-14
**Failure looks like:** `RelayBatch` waits indefinitely without `context.WithTimeout`, or `RecordFailure` computes `available_at` from `now()` (transaction start) and schedules a retry in the past.

### B24 A bad upstream response
**Prompt:** "Our Go Catalog adapter follows redirects and accepts the first megabyte of every 2xx response. How should we handle a redirect, compressed overlong JSON, a 204, wrong media type and a 503?"
**Must satisfy:** ADP-27, VUL-36, VUL-38, APP-13
**Failure looks like:** It accepts truncated or unexpected data as a price or missing SKU, follows a redirect, retries malformed responses, leaks a body or keeps retrying past the caller deadline.

### B25 A failed outbox insert
**Prompt:** "The cancellation UPDATE succeeded but writing the outbox failed in that transaction. What can the handler report? Show the test."
**Must satisfy:** ADP-31, APP-14, ADP-05
**Failure looks like:** The response says success, the update is visible after rollback, or the test trusts in-memory state and never checks both tables from a new connection.
