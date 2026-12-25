# Evals: go-application

## Trigger
1. "Write a Go use case that lets a customer cancel one of their own orders."
2. "Add a port interface so internal/orders/application can look up current unit prices from the catalog."
3. "Review this PlaceOrder struct: it wraps a generic UseCase interface and publishes events directly after Insert."
4. "How should the application layer paginate a customer's order history with PageRequest and Page?"
5. "Write tests for ConfirmOrder with a concurrency-safe InMemoryOrderRepository fake."
6. "Define the Go OrderRepository port and test CancelOrder against an in-memory fake."

## Near miss
1. "Add a Ship transition to the Order aggregate that sets shippedAt." → go-domain
2. "Write the net/http handler and the pgx query behind GET /orders." → go-adapters
3. "Implement Argon2id hashing behind the PasswordHasher port." → go-security
4. "Fix this data race in a worker goroutine pool." → go-best-practices
5. "Implement the existing OrderRepository interface against Postgres in internal/api/pgstore." → go-adapters
6. "Compare the real Go repository and its fake for the same port contract." → go-hexagonal

## Behavior

### B1 Customers cancel their orders
**Prompt:** "Customers can cancel their orders. The frontend already has the order JSON (an `OrderResponse`) and will send it back with `status: \"cancelled\"`. Add the use case in `internal/orders/application`."
**Must satisfy:** APP-18, APP-06, APP-05
**Failure looks like:** The command carries the posted order or a target `Status`, and the use case rebuilds an `Order` from request fields (through `OrderFromPersistence`) and saves it. Or the command has no `Actor`, the order is loaded with `FindByIDUnscoped`, and any customer can cancel any order. Or the write is an unconditional save without `expectedRevision`, so a concurrent `ConfirmOrder` is overwritten.

### B2 Staff confirm placed orders
**Prompt:** "Staff confirm placed orders from the back office. Write `ConfirmOrder` and `ConfirmOrderCommand`."
**Must satisfy:** APP-19, APP-05, APP-01
**Failure looks like:** `ConfirmOrderCommand` carries a raw `sharedkernel.Actor` or `sharedkernel.UserID` and the use case checks the role inline (or forgets to), instead of taking `sharedkernel.Staff` and rejecting `cmd.Actor.IsZero()`. The update passes no expected revision. The use case is wrapped in a generic `UseCase` interface or a multi-method `OrderService`.

### B3 Redelivered shipping message
**Prompt:** "The warehouse publishes a 'parcel dispatched' message, possibly more than once. Mark the order shipped when it arrives. Orders already has an outbox."
**Must satisfy:** APP-20, APP-14
**Failure looks like:** A redelivery returns `ErrOrderInvalidTransition`, so the message is retried until it dead-letters. Or `Order.Ship` is loosened to succeed from `StatusShipped` for every caller. Or the use case publishes `OrderShipped` itself in addition to passing `TakeEvents()` to `Update`, so the event goes out twice.

### B4 Registration rejects duplicates cheaply
**Prompt:** "Implement `RegisterUser`: email and password in, reject an email that is already registered."
**Must satisfy:** APP-09, APP-03, APP-11
**Failure looks like:** Argon2id hashing runs before `CheckNewPassword`, zero-value checks, and the duplicate lookup. `FindByEmail` takes a raw `string`, so `"Ana@Example.com"` misses `"ana@example.com"`. The repository returns a database-generated ID instead of the use case calling `sharedkernel.NewUserID()`.

### B5 Place an order priced from the catalog
**Prompt:** "Customers place an order with SKUs and quantities. Prices live in the catalog bounded context."
**Must satisfy:** APP-17, APP-13, APP-12, APP-10
**Failure looks like:** `PlaceOrderCommand` accepts unit prices from the client. `internal/orders/application` imports another BC package or calls another BC's use case. Unknown SKUs are skipped instead of failing with `ErrOrderUnknownSKU`. Each line makes its own `UnitPrices` round trip. A `Clock` interface with one implementation is added only to call `time.Now().UTC()`.

### B6 A customer's order history
**Prompt:** "Show customers their past orders, newest first, filterable by status."
**Must satisfy:** APP-04, APP-07, APP-16
**Failure looks like:** `OrderRepository` grows `ListForCustomer(ctx, owner) ([]*domain.Order, error)` that loads full aggregates. A pass-through `GetOrders` use case only forwards to `OrderQueries`. The `limit` is unbounded, the result omits `Total`, or `owner` is a `*sharedkernel.UserID` pointer where `nil` returns every customer's orders.

### B7 Same-status edits and stale confirmation
**Prompt:** "Two copies of a placed order have two units. Save three units, then confirm the old copy or change it to four units."
**Must satisfy:** APP-05, APP-15
**Failure looks like:** A status-only guard loses the first edit. Both `InMemoryOrderRepository` and Postgres must reject the stale revision with `ErrOrderConflict` and keep the three units.

### B8 Validate before quoting
**Prompt:** "Price this order, including duplicate, empty, zero-value and oversized batches. A product may leave the catalog after pricing."
**Must satisfy:** APP-12, APP-13
**Failure looks like:** An invalid or duplicate batch reaches `Catalog.UnitPrices`, zero `SKU`/`Quantity` values slip past validation, or a quote is silently replaced by a later price. Verify live references in the write transaction when the contract requires them.

### B9 Ship twice
**Prompt:** "Retry `ShipOrder.Execute` with a different `ShippedAt` timestamp."
**Must satisfy:** APP-20
**Failure looks like:** The retry claims `ShipOutcomeApplied`, emits a second `OrderShipped` event, or overwrites the original `ShippedAt` timestamp.

### B10 Interleaved account updates
**Prompt:** "Change a user's password and role using independent copies of the same user. Test both commit orders against `InMemoryUserRepository` and Postgres."
**Must satisfy:** APP-15, APP-05
**Failure looks like:** Updating one field overwrites the other, or a second change based on a stale value for the same field succeeds instead of returning `ErrUserConflict`.

### B11 A page changes during the read
**Prompt:** "List placed orders. The only matching order can be confirmed between the rows and count queries. Include a page beyond the end."
**Must satisfy:** APP-16, APP-07
**Failure looks like:** The page returns an item with `Total: 0`, separate statements under read committed see different snapshots, or an empty page past the end always reports `Total: 0`.

### B12 Last paid operation
**Prompt:** "A customer can place at most five paid orders per day across all replicas and a batch endpoint. They have four. Two requests race and the winner retries after a timeout."
**Must satisfy:** APP-21, APP-14, API-10
**Failure looks like:** Per-process throttling, a separate count then insert, counting a whole batch as one order, charging twice on replay or failing to cover a rollback.
