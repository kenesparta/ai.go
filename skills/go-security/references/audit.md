# Audit trail (only when needed)

Recipe for an append-only audit trail recording who performed which action on which target, including refused authorization attempts. Add it only when a requirement asks for one (compliance, staff actions on customer data, role changes). Audit records are durable domain/security data, not operator `slog` entries that may be sampled or rotated.

Contents:

- [Decide first](#decide-first)
- [SEC-26 Append-only, in the same transaction, subjects by ID](#sec-26-append-only-in-the-same-transaction-subjects-by-id)
- [Pitfalls](#pitfalls)

## Decide first

Ask the user before designing the schema and record the answers in the project's docs (`docs/domain/<bc>.md` or `docs/architecture.md`):

- **Scope**: domain state changes only, authorization refusals, or specific read events.
- **Retention**: how long records stay online, and how archiving or purging runs (always under a separate maintenance role, never the `app` role).
- **PII**: whether anything beyond subject IDs may be stored (client IP, user agent). Default: IDs only.

## SEC-26 Append-only, in the same transaction, subjects by ID

- **Append-only**: grant the `app` Postgres role `SELECT, INSERT` on `audit_log` and `USAGE` on `audit_log_position_seq`, never `UPDATE` or `DELETE` (SEC-18). Corrections are new rows.
- **Same transaction**: `AppendAudit` requires `pgx.Tx` so a committed change always has its audit row and a rolled-back change never leaves an orphan record. Never write audit records after the response or inside a fire-and-forget goroutine.
- **Refusals too**: record 403 denials from `protect` and domain delegation refusals (`ErrUserRoleNotHeld`) as `denied` entries in their own short transaction.
- **Subjects by ID**: store `actor_id`, `target_type`, `target_id`, typed `action`, `outcome`, `occurred_at` and `request_id`—never emails, names or request bodies.

```sql
CREATE TABLE audit_log (
    position    BIGSERIAL   PRIMARY KEY,
    occurred_at TIMESTAMPTZ NOT NULL,
    actor_id    UUID,                    -- NULL for anonymous caller
    action      TEXT        NOT NULL,    -- 'order.confirmed', 'user.role_granted'
    target_type TEXT        NOT NULL,
    target_id   UUID        NOT NULL,
    outcome     TEXT        NOT NULL CHECK (outcome IN ('allowed', 'denied')),
    request_id  UUID
);
GRANT SELECT, INSERT ON audit_log TO app;
GRANT USAGE ON SEQUENCE audit_log_position_seq TO app;
```

Create the table as the migration owner. In an integration test running as the `app` role, verify that `INSERT` succeeds (proving sequence `USAGE`) and that `UPDATE` and `DELETE` fail with permission denied.

**Bad**: spawned goroutine after commit, outside the transaction, containing PII.

```go
if err := uc.users.UpdateRole(ctx, target.ID(), expectedRole, target.Role()); err != nil {
	return err
}
go func() {
	// Lost on crash, runs even if caller cancels, and stores raw emails.
	_ = audit.Write(context.Background(), fmt.Sprintf("%s changed %s to %s", actorEmail, targetEmail, role))
}()
```

**Good**: typed `AuditEntry` with subject IDs only, written inside the change's `pgx.Tx`.

```go
type AuditOutcome string

const (
	AuditAllowed AuditOutcome = "allowed"
	AuditDenied  AuditOutcome = "denied"
)

type AuditEntry struct {
	OccurredAt time.Time
	ActorID    *sharedkernel.UserID // nil for anonymous caller
	Action     string               // typed enum constant, e.g. "user.role_granted"
	TargetType string
	TargetID   sharedkernel.UUID
	Outcome    AuditOutcome
	RequestID  *sharedkernel.UUID
}

// AppendAudit requires pgx.Tx so the audit record commits or rolls back with the change.
func AppendAudit(ctx context.Context, tx pgx.Tx, e AuditEntry) error {
	var actorUUID, reqUUID any
	if e.ActorID != nil && !e.ActorID.IsZero() {
		actorUUID = e.ActorID.UUID().String()
	}
	if e.RequestID != nil && !e.RequestID.IsZero() {
		reqUUID = e.RequestID.String()
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO audit_log (occurred_at, actor_id, action, target_type, target_id, outcome, request_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		e.OccurredAt.UTC(), actorUUID, e.Action, e.TargetType, e.TargetID.String(), string(e.Outcome), reqUUID,
	)
	return err
}
```

**Where the actor comes from.** Do not add an extra `actor` parameter to `OrderRepository.Update`. Carry `By sharedkernel.UserID` on the domain event (`OrderConfirmed`) recorded by the transition, and let the Postgres repository adapter call `AppendAudit(ctx, tx, ...)` alongside outbox inserts inside the same `pgx.Tx` (see `go-adapters`). Pull only the correlation `request_id` from `ctx`.

**Refusals.** When `protect` rejects a caller with 403 or `GrantRole` returns `ErrUserRoleNotHeld`, write a `denied` `AuditEntry` in its own short transaction before sending 403. If that audit write fails, log the error with `slog` and still return 403.

## Pitfalls

- Writing audit rows in a goroutine or post-commit hook so crashes lose records and rolled-back writes still log success (SEC-26).
- Auditing only successful mutations, hiding repeated authorization probes and refused role escalations (SEC-26).
- Granting `UPDATE` or `DELETE` on `audit_log` to the `app` role, or forgetting `GRANT USAGE ON SEQUENCE audit_log_position_seq` (SEC-26, SEC-18).
