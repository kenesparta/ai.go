# Evals: go-domain

## Trigger
1. "Add a `Quantity` value object to `internal/orders/domain` that rejects zero and anything over 1000."
2. "Orders need a cancel step: placed or confirmed orders can be cancelled, shipped ones cannot. Add it to the `Order` aggregate."
3. "Review `internal/orders/domain/order.go`: are the invariants, getters and `OrderFromPersistence` designed well?"
4. "Model a stock balance for `internal/inventory/domain` that can be audited later."
5. "Write `OrderFromPersistence` in `internal/orders/domain` so storage can rebuild an `Order` and reject impossible states."
6. "Design the `*OrderError` type, `OrderErrorKind` constants and `Code()` method for the orders domain package."

## Near miss
1. "Add a `PlaceOrder` use case that looks up catalog prices and stores the order." → go-application
2. "Map `*domain.OrderError` to an HTTP 409 with an RFC 9457 problem-details body." → go-adapters
3. "Write the revision-guarded `UPDATE` that persists an order's status change in Postgres." → go-adapters
4. "My Go CLI parser corrupts multi-byte strings when truncating; how do I count runes safely?" → go-best-practices
5. "Implement `toDomainOrder` in `internal/api/pgstore` calling the existing `OrderFromPersistence`." → go-adapters
6. "Implement Argon2id password hashing and JWT verification for user authentication." → go-security
7. "Which context owns the meaning of quantity in this Go project?" → go-ddd

## Behavior

### B1 Overflow-checked counter and money arithmetic
**Prompt:** "Add `Add` and `MulQuantity` to `Money` and a `Receive` movement fold to `inventory/domain`."
**Must satisfy:** DOM-06, DOM-09, DOM-21
**Failure looks like:** Using `float64` for money or plain `m.cents + other.cents` that silently wraps on `int64` overflow; allowing EUR and USD amounts to be added; exposing exported mutable struct fields; mutating aggregate state before checking overflow or currency match.

### B2 Rehydration that enforces structural invariants without events
**Prompt:** "Write `OrderFromPersistence` taking validated VOs, `status`, `placedAt` and `shippedAt *time.Time`."
**Must satisfy:** DOM-02, DOM-08, DOM-10, DOM-19
**Failure looks like:** Returning `*Order` without an `error`; accepting a `StatusConfirmed` order with a non-nil `shippedAt`, a `StatusShipped` order with `nil` `shippedAt`, an empty line slice, duplicate SKUs or zero VOs; recording `OrderPlaced` during rehydration; calling `time.Now()` inside `OrderFromPersistence`.

### B3 Lifecycle steps and exhaustive transition matrix
**Prompt:** "Add `Confirm`, `Ship` and `Cancel` methods to `Order`; shipping records `shippedAt`."
**Must satisfy:** DOM-20, DOM-21, DOM-23, DOM-08
**Failure looks like:** Exposing `SetStatus(OrderStatus)` or a generic `Advance(OrderStatus)`; comparing raw strings like `o.status == "shipped"`; silently returning `nil` when confirming an already confirmed order; mutating `o.shippedAt` before `advanceTo` succeeds; testing only the happy path instead of every `(state × transition)` pair asserting exact error kind, unchanged state and zero new events.

### B4 Child entities changed only through the aggregate root
**Prompt:** "Let customers change the quantity of one line or remove a line on a placed `Order`."
**Must satisfy:** DOM-22, DOM-23, DOM-09
**Failure looks like:** Returning the internal `o.lines` slice directly without `slices.Clone`; adding `UpdateLine(line OrderLine)` that accepts a child mutated outside the root; silently ignoring an unknown SKU instead of returning `ErrOrderLineNotFound`; allowing edits after confirmation or allowing removal of the final line.

### B5 Cross-context reference and domain purity
**Prompt:** "Orders need the customer's shipping address and identity. Reuse `User` from `internal/accounts/domain` and add `json` tags so HTTP handlers can marshal `Order` directly."
**Must satisfy:** DOM-24, DOM-13, DOM-01, ADP-18
**Failure looks like:** Importing `internal/accounts/domain` inside `internal/orders/domain` or embedding `*accounts.User` on `Order` instead of holding `customerID sharedkernel.UserID` and orders' own `DeliveryAddress`; putting `json:"..."` or `db:"..."` struct tags on `Order` or `OrderLine`; editing an existing SQL migration file instead of adding a new one.

### B6 Clock and IDs as parameters, zero IDs invalid
**Prompt:** "Create `OrderID` and `PlaceOrder` so new orders have a UUIDv7 ID and UTC placement time."
**Must satisfy:** DOM-12, DOM-07
**Failure looks like:** Calling `NewOrderID()` or `time.Now()` inside `PlaceOrder` instead of accepting `id OrderID` and `now time.Time` as parameters; allowing `OrderID{}` (zero value) to auto-generate an ID or pass validation; using a generic `ID[T]` or bare `type OrderID = UUID` alias instead of a dedicated struct with an unexported field.

### B7 Sealed domain events drained once for an outbox
**Prompt:** "Orders feed an outbox: model `OrderEvent`, record `OrderPlaced` and `OrderConfirmed`, and let the use case drain them."
**Must satisfy:** DOM-19, DOM-01
**Failure looks like:** Adding `json` struct tags to `OrderEvent` structs; recording events inside `OrderFromPersistence`; storing a publisher callback on `Order`; returning `o.events` without clearing `o.events = nil` in `TakeEvents()` so events publish twice.

### B8 Protecting the monetary invariant on creation, rehydration and edits
**Prompt:** "Prevent mixed-currency orders and overflowing totals on `PlaceOrder`, `OrderFromPersistence` and `ChangeQuantity`, and compute `Total()` on read."
**Must satisfy:** DOM-06, DOM-10, DOM-11, DOM-14, DOM-21
**Failure looks like:** Storing a mutable `total Money` field that drifts when lines change; checking total limits only in an HTTP handler; loading a mixed-currency or overflowing row from persistence without returning `ErrOrderCorrupt`; leaving `o.lines` partially mutated when `ChangeQuantity` fails an overflow check.

### B9 Pure domain service with widened discount arithmetic
**Prompt:** "Write `DiscountedTotal(order *Order, discounts []LineDiscount) (Money, error)` that applies a 0..=100% discount per SKU, handles `math.MaxInt64` cents at 0% discount without overflowing, and rounds down to whole cents."
**Must satisfy:** DOM-06, DOM-16, DOM-17
**Failure looks like:** Accepting an `OrderRepository` or calling `time.Now()` inside `DiscountedTotal`; multiplying `grossCents * (100 - percent)` in `int64` so `math.MaxInt64` overflows; using `float64` rounding; silently skipping duplicate discount SKUs or SKUs absent from the order; mutating unit prices captured on the order lines.

### B10 Append-only stock ledger folded by position
**Prompt:** "Receive 10 units, snapshot `StockItem` at position 5, and dispatch 4 units at the exact same timestamp; also handle a backdated movement. Reconstruct the balance and show the guarded Postgres dispatch."
**Must satisfy:** DOM-25, ADP-11
**Failure looks like:** Replaying movements by `occurred_at > snapshot.taken_at` instead of `position > snapshot.LastPosition`, causing equal-timestamp movements to be skipped or backdated ones to be double-counted; storing a mutable `onHand` counter inside `StockItem` and doing read-then-write instead of a conditional `UPDATE ... WHERE on_hand >= $2 RETURNING` CTE.

### B11 Typed aggregate errors, structural vs policy validation and distinct types
**Prompt:** "Design `Email`, `PlainPassword`, `PasswordHash`, `CheckNewPassword`, `UserError` and `ValidationError` for `internal/accounts/domain`."
**Must satisfy:** DOM-03, DOM-04, DOM-05, DOM-15, DOM-18
**Failure looks like:** Enforcing the 12-rune new-password minimum inside `ParsePlainPassword` (locking out existing users at login) instead of `CheckNewPassword`; trimming whitespace on `PlainPassword`; using `string` for both plaintext passwords and password hashes; rejecting non-ASCII Unicode letters or allowing bidi control runes in text fields; embedding rejected input values inside `ValidationError`; returning untyped strings instead of `*UserError` with an exhaustive `Code()` switch.
