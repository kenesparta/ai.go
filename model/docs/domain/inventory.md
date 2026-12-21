# Inventory

## Vocabulary and aggregate

A `StockItem` has a `StockItemID`, a validated name and a registration instant. `Quantity` counts whole units including zero. Each `StockMovement` changes the balance by at least one unit.

## Use cases

| Operation | Preconditions | Result |
|---|---|---|
| `RegisterStockItem` | Valid name, ID and registration instant | Create the stock item. |
| Receive | Positive quantity | Produce an inbound movement. |
| Dispatch | Positive quantity and sufficient stock at write time | Produce an outbound movement guarded at persistence. |

## Events and consumers

Movements are append-only ledger entries. The pure `Balance` fold replays movements strictly after the snapshot's last included append position in order, rejecting negative balances and overflow.
