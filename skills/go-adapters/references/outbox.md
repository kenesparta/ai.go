# Transactional outbox and consumers

Only when needed: add an outbox when a domain event has a real consumer outside the transaction (another service, a message broker, an async projection). The flow:

1. An aggregate transition records a `domain.OrderEvent` (see the `go-domain` skill).
2. The use case drains events with `order.TakeEvents()` and passes them to `Insert` or `Update` (APP-14).
3. The Postgres adapter writes the aggregate row and outbox rows in one `pgx.Tx`.
4. A relay claims and publishes each aggregate's earliest unpublished row in `position` order.
5. Every consumer applies each message at most once.

Contents:

1. [ADP-31 Append in the aggregate's transaction](#adp-31-append-in-the-aggregates-transaction)
2. [The table](#the-table)
3. [Payload DTOs](#payload-dtos)
4. [The relay](#the-relay)
5. [Consumers](#consumers)
6. [Correlation](#correlation)
7. [Pitfalls](#pitfalls)

---

## ADP-31 Append in the aggregate's transaction

`AppendOutbox` takes `pgx.Tx` as a required parameter (never `*pgxpool.Pool`), making it impossible to write an outbox row outside the aggregate's transaction. When an outbox exists, neither the use case nor the handler publishes directly to a broker.

**Bad**: publishing directly after `Insert` loses events on crash or publishes twice when an outbox exists.

```go
if err := uc.orders.Insert(ctx, order, nil); err != nil {
	return domain.OrderID{}, err
}
// Crash here drops the event; JSON-marshaling domain events also leaks domain structs.
payload, _ := json.Marshal(order.TakeEvents())
_ = uc.broker.Publish(ctx, "order.placed", payload)
```

Force an outbox insert failure after a successful conditional update in a Postgres test. Roll back before returning an infrastructure error. From another connection verify the old status and revision and zero new outbox rows. A lost commit acknowledgment is a separate unknown outcome to reconcile before repeating an effect (API-10).

**Good**: `AppendOutbox` requires `pgx.Tx` and runs before `tx.Commit(ctx)`.

```go
func AppendOutbox(ctx context.Context, tx pgx.Tx, events []domain.OrderEvent) error {
	trace := TraceFromContext(ctx)
	for _, ev := range events {
		env, err := buildEnvelope(ev)
		if err != nil {
			return domain.NewOrderInfraError(err)
		}
		_, err = tx.Exec(ctx,
			`INSERT INTO outbox (
				event_id, aggregate_type, aggregate_id, event_type, schema_version,
				payload, occurred_at, correlation_id, causation_id
			) VALUES ($1, 'order', $2, $3, $4, $5, $6, $7, $8)`,
			sharedkernel.NewUUIDv7(), env.OrderID.UUID(), env.EventType, schemaVersionV1,
			env.Payload, env.OccurredAt, trace.CorrelationID, trace.CausationID,
		)
		if err != nil {
			return domain.NewOrderInfraError(err)
		}
	}
	return nil
}
```

## The table

Typed envelope columns, never an untyped metadata bag. `event_id` is the consumer idempotency key; `position` preserves per-aggregate order.

```sql
CREATE TABLE outbox (
    position       bigserial   PRIMARY KEY,
    event_id       uuid        NOT NULL UNIQUE,
    aggregate_type text        NOT NULL,
    aggregate_id   uuid        NOT NULL,
    event_type     text        NOT NULL,
    schema_version integer     NOT NULL,
    payload        jsonb       NOT NULL,
    occurred_at    timestamptz NOT NULL,
    correlation_id uuid,
    causation_id   uuid,
    status         text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'published', 'failed')),
    attempts       integer     NOT NULL DEFAULT 0,
    last_error     text,
    available_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX outbox_pending_idx ON outbox (position) WHERE status = 'pending';
CREATE INDEX outbox_unpublished_by_aggregate_idx
    ON outbox (aggregate_type, aggregate_id, position)
    WHERE status <> 'published';
```

## Payload DTOs

Domain events never carry `json` struct tags (`tools/checkrules`, DOM-19). Map the sealed `domain.OrderEvent` interface in `internal/api/pgstore` into versioned wire structs, returning serialization errors cleanly.

```go
const schemaVersionV1 int32 = 1

type placedV1 struct {
	OrderID    string `json:"order_id"`
	CustomerID string `json:"customer_id"`
}

type orderRefV1 struct {
	OrderID string `json:"order_id"`
}

type outboxEnvelope struct {
	OrderID    domain.OrderID
	EventType  string
	Payload    []byte
	OccurredAt time.Time
}

func buildEnvelope(ev domain.OrderEvent) (outboxEnvelope, error) {
	switch e := ev.(type) {
	case domain.OrderPlaced:
		b, err := json.Marshal(placedV1{OrderID: e.OrderID.String(), CustomerID: e.CustomerID.String()})
		return outboxEnvelope{OrderID: e.OrderID, EventType: "order.placed", Payload: b, OccurredAt: e.OccurredAt}, err
	case domain.OrderConfirmed:
		b, err := json.Marshal(orderRefV1{OrderID: e.OrderID.String()})
		return outboxEnvelope{OrderID: e.OrderID, EventType: "order.confirmed", Payload: b, OccurredAt: e.OccurredAt}, err
	case domain.OrderShipped:
		b, err := json.Marshal(orderRefV1{OrderID: e.OrderID.String()})
		return outboxEnvelope{OrderID: e.OrderID, EventType: "order.shipped", Payload: b, OccurredAt: e.OccurredAt}, err
	case domain.OrderCancelled:
		b, err := json.Marshal(orderRefV1{OrderID: e.OrderID.String()})
		return outboxEnvelope{OrderID: e.OrderID, EventType: "order.cancelled", Payload: b, OccurredAt: e.OccurredAt}, err
	default:
		return outboxEnvelope{}, fmt.Errorf("unsupported order event %T", ev)
	}
}
```

A breaking payload change bumps `schema_version` (`placedV2`) rather than mutating existing consumers in place.

## The relay

Claim only the earliest unpublished row per aggregate with `FOR UPDATE OF o SKIP LOCKED`. The `NOT EXISTS` predicate covers locked, delayed and failed predecessors (`earlier.status <> 'published'`), so a failed head blocks only its own aggregate while other aggregates progress.

```go
type OutboxMessage struct {
	Position      int64
	EventID       sharedkernel.UUID
	EventType     string
	SchemaVersion int32
	Payload       []byte
	OccurredAt    time.Time
	CorrelationID *sharedkernel.UUID
}

func ClaimBatch(ctx context.Context, tx pgx.Tx, batch int32) ([]OutboxMessage, error) {
	rows, err := tx.Query(ctx, `
		SELECT o.position, o.event_id, o.event_type, o.schema_version,
		       o.payload, o.occurred_at, o.correlation_id
		FROM outbox o
		WHERE o.status = 'pending' AND o.available_at <= now()
		  AND NOT EXISTS (
		      SELECT 1 FROM outbox earlier
		      WHERE earlier.aggregate_type = o.aggregate_type
		        AND earlier.aggregate_id = o.aggregate_id
		        AND earlier.position < o.position
		        AND earlier.status <> 'published'
		  )
		ORDER BY o.position
		LIMIT $1
		FOR UPDATE OF o SKIP LOCKED`, batch,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []OutboxMessage
	for rows.Next() {
		var m OutboxMessage
		if err := rows.Scan(&m.Position, &m.EventID, &m.EventType, &m.SchemaVersion,
			&m.Payload, &m.OccurredAt, &m.CorrelationID); err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}
```

Preserve `OccurredAt` (RFC 3339 UTC) and `EventID` on the published broker envelope so projections record the real business instant even after hours of relay downtime or redelivery. Bound every `publish` call with `context.WithTimeout(ctx, deadline)`, record a stable failure category (`"publish_failed"` or `"publish_timeout"` — never raw broker error prose), and compute retry backoff with `statement_timestamp()` because Postgres freezes `now()` at transaction start:

```go
func RelayBatch(
	ctx context.Context,
	pool *pgxpool.Pool,
	publish func(context.Context, OutboxMessage) error,
	batch int32,
	deadline time.Duration,
	maxAttempts int32,
) (int, error) {
	if batch <= 0 || deadline <= 0 || maxAttempts <= 0 {
		return 0, errors.New("relay parameters must be positive")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	msgs, err := ClaimBatch(ctx, tx, batch)
	if err != nil {
		return 0, err
	}
	published := 0
	for _, msg := range msgs {
		pubCtx, cancel := context.WithTimeout(ctx, deadline)
		pubErr := publish(pubCtx, msg)
		cancel()
		if pubErr != nil {
			reason := "publish_failed"
			if errors.Is(pubErr, context.DeadlineExceeded) {
				reason = "publish_timeout"
			}
			if err := RecordFailure(ctx, tx, msg.Position, reason, maxAttempts); err != nil {
				return published, err
			}
			break
		}
		if _, err := tx.Exec(ctx, `UPDATE outbox SET status = 'published' WHERE position = $1`, msg.Position); err != nil {
			return published, err
		}
		published++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return published, nil
}
```

Postgres freezes `now()` at transaction start; use `statement_timestamp()` inside `RecordFailure` so a slow publish attempt still receives its full retry backoff:

```go
func RecordFailure(ctx context.Context, tx pgx.Tx, position int64, reason string, maxAttempts int32) error {
	_, err := tx.Exec(ctx, `
		UPDATE outbox
		SET attempts = attempts + 1,
		    last_error = $2,
		    available_at = statement_timestamp()
		        + make_interval(secs => least(power(2::float8, least(attempts, 9)), 300)),
		    status = CASE WHEN attempts + 1 >= $3 THEN 'failed' ELSE 'pending' END
		WHERE position = $1`,
		position, reason, maxAttempts,
	)
	return err
}
```

## Consumers

Choose deduplication by who owns the database transaction:

- **Consumer calls a use case (`ShipOrder`)**: rely on the use case's idempotency (`ShipOutcomeAlreadyShipped`, APP-20) and revision-guarded `Update` (ADP-11). Do not add a separate `(consumer, message_id)` transaction beside the use case's transaction — a crash between them still diverges.
- **App owns the SQL write (read projection)**: insert `(consumer, message_id)` into `processed_messages` inside the **same `pgx.Tx`** as the projection write and check `tag.RowsAffected() == 1`.

```go
func ProjectShipment(ctx context.Context, pool *pgxpool.Pool, messageID, orderID sharedkernel.UUID, shippedAt time.Time) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`INSERT INTO processed_messages (consumer, message_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		"order_shipments_projection", messageID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil // already processed: ack and write nothing
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO order_shipments_projection (order_id, shipped_at) VALUES ($1, $2)`,
		orderID, shippedAt.UTC(),
	)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
```

## Correlation

Propagate `correlation_id` (end-to-end flow) and `causation_id` (triggering `event_id`) through `context.Context` (`WithTrace` / `TraceFromContext`) so BC port interfaces never accept tracing arguments.

```go
type traceContextKey struct{}

type Trace struct {
	CorrelationID *sharedkernel.UUID
	CausationID   *sharedkernel.UUID
}

func WithTrace(ctx context.Context, t Trace) context.Context {
	return context.WithValue(ctx, traceContextKey{}, t)
}

func TraceFromContext(ctx context.Context) Trace {
	t, _ := ctx.Value(traceContextKey{}).(Trace)
	return t
}
```

## Pitfalls

- Accepting `*pgxpool.Pool` in `AppendOutbox` lets callers write outbox rows outside the aggregate's `pgx.Tx` (ADP-31).
- Using `now()` instead of `statement_timestamp()` inside `RecordFailure` schedules immediate retries whenever a broker timeout exceeds the first backoff interval (ADP-31).
- Dropping `occurred_at` from `OutboxMessage` causes downstream projections to record broker delivery time instead of the domain event instant (ADP-31).
- Omitting `earlier.status <> 'published'` lets a successor event overtake a locked, delayed or failed event for the same order (ADP-31).
- Forgetting `TakeEvents()` or reusing an aggregate after persistence without draining emits duplicate outbox rows (DOM-19, APP-14).
