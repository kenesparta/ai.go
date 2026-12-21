# Orders

## Vocabulary and aggregate

An `Order` belongs to one customer and has an `OrderID` and a `DeliveryAddress`. Each `OrderLine` records one `SKU`, `Quantity` and unit `Money` price at placement. An order has one to fifty distinct SKUs. Prices share a `Currency` and the total must fit in `int64` cents.

## Use cases

| Use case | Preconditions | Result |
|---|---|---|
| `PlaceOrder` | Valid lines, address and catalog prices | Store a placed order with the actor as owner. |
| `ConfirmOrder` | `Staff` capability on a placed order | Record confirmation. |
| `CancelOrder` | Owner of a placed or confirmed order | Cancel the order. A different owner sees not found. |
| `ShipOrder` | Warehouse dispatch for a confirmed order | Ship at the supplied time. Redelivery on a shipped order performs no write. |

Shipped and cancelled orders are terminal. A stale revision cannot overwrite a concurrent edit.

## Events and consumers

The API repository writes `OrderPlaced`, `OrderConfirmed`, `OrderShipped` and `OrderCancelled` events to the outbox together with the order change. Restoring an order via `OrderFromPersistence` emits no events.
