# Ledgers (only when needed)

Use an append-only ledger only when a balance must be auditable (inventory stock, loyalty points, account credits). A plain counter column is enough when nobody needs to reconstruct why the balance reached its current number.

Contents:

- [DOM-25 Auditable balances use an append-only ledger and pure fold](#dom-25-auditable-balances-use-an-append-only-ledger-and-pure-fold)
- [Pitfalls](#pitfalls)

## DOM-25 Auditable balances use an append-only ledger and pure fold

- Assign a monotonically increasing per-item `Position` (`int64`) atomically while updating the balance row, and append each immutable `StockMovement` at that position in the same transaction.
- Store `StockSnapshot{Balance Quantity, LastPosition int64}` captured atomically from the same balance row, and replay only movements with `position > snapshot.LastPosition` in ascending position order. Never use timestamps as a replay cursor: two movements can share an instant, and late or backdated events carry earlier timestamps.
- Fold the balance with a pure, overflow-checked function: `Balance(snapshot *StockSnapshot, movements []StockMovement) (Quantity, error)`.
- Keep `StockItem` free of any mutable on-hand balance field; enforce "balance never goes negative" with a guarded conditional write in the adapter (ADP-11, in the `go-adapters` skill), never a read-then-check in the use case that races under concurrent dispatches.

**Bad**: uses timestamps as the replay cursor and checks the balance in memory before an unguarded append.

```go
// Race condition: two concurrent dispatches both see 5 units and both take 4.
// Cursor bug: a dispatch sharing snapshot.TakenAt is skipped; backdated entries double-count.
movements, err := uc.ledger.MovementsSince(ctx, itemID, snapshot.TakenAt)
if err != nil {
	return err
}
onHand, err := domain.Balance(snapshot, movements)
if err != nil || onHand.Value() < qty.Value() {
	return domain.ErrInsufficientStock
}
return uc.ledger.Append(ctx, itemID, domain.MovementOut, qty.Value(), now)
```

**Good**: pure position-ordered fold in `internal/inventory/domain/stock.go` paired with a single-statement guarded Postgres write.

```go
func Balance(snapshot *StockSnapshot, movements []StockMovement) (Quantity, error) {
	var current int64
	var lastPos int64
	if snapshot != nil {
		current = snapshot.Balance.value
		lastPos = snapshot.LastPosition
	}
	for _, m := range movements {
		if m.Position <= lastPos {
			return Quantity{}, ErrOutOfOrder
		}
		if m.Delta <= 0 {
			return Quantity{}, ErrInvalidMovement
		}
		switch m.Kind {
		case MovementIn:
			next, err := sharedkernel.CheckedAddInt64(current, m.Delta)
			if err != nil {
				return Quantity{}, ErrStockOverflow
			}
			current = next
		case MovementOut:
			if m.Delta > current {
				return Quantity{}, ErrInsufficientStock
			}
			current -= m.Delta
		default:
			return Quantity{}, ErrInvalidMovement
		}
		lastPos = m.Position
	}
	return NewQuantity(current)
}
```

The guarded CTE serializes per-item position allocation and inserts the outbound movement only when `on_hand >= $2` succeeds. Zero inserted rows on an existing item means `ErrInsufficientStock`; enforce `UNIQUE (stock_item_id, position)` and allocate inbound positions through the same balance row update:

```sql
WITH dispatched AS (
    UPDATE stock_balances
       SET on_hand = on_hand - $2,
           position = position + 1
     WHERE stock_item_id = $1
       AND $2 > 0
       AND on_hand >= $2
     RETURNING stock_item_id, position
)
INSERT INTO stock_movements (stock_item_id, position, kind, delta, occurred_at)
SELECT stock_item_id, position, 'out', $2, $3
  FROM dispatched;
```

## Pitfalls

- Filtering movements with `occurred_at > snapshot.taken_at` drops same-instant movements and double-counts backdated entries (DOM-25).
- Recording a failed dispatch movement when the guarded balance update matched zero rows corrupts the audit trail (DOM-25, ADP-11).
- Updating or deleting an old `stock_movements` row to fix a mistake breaks auditability; append a correcting movement instead (DOM-25).
- Importing `internal/orders/domain.Quantity` inside `inventory` couples two bounded contexts with different invariants (orders rejects zero; inventory allows zero balance) (DOM-24, DOM-25).
