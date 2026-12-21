# Comments

Contents:

- [BP-31 Comment only what the code cannot say](#bp-31-comment-only-what-the-code-cannot-say)
- [A comment never excuses a workaround](#a-comment-never-excuses-a-workaround)
- [Pitfalls](#pitfalls)

## BP-31 Comment only what the code cannot say

A comment that repeats the code is an unchecked copy that goes stale while future readers—including agents—still trust it. Write comments only to state what the code itself cannot express:

- **Exported doc comments** start with the exact symbol name (`// PlaceOrder creates ...`) as a complete sentence and state the contract callers cannot infer from the signature: who supplies `id` and `now`, whether a value is computed rather than stored, what the method never does (no events recorded on load), and what error semantics apply.
- **Inline `//` comments** explain *why* (a domain constraint, security invariant, or trade-off), never *what* the next line does. Use `//` line comments rather than `/* ... */` prose blocks.
- Never narrate edits (`// changed to CheckedAddInt64`, `// FIX:`), leave `TODO`/`FIXME`/`HACK`/`XXX`/`WORKAROUND`/`NOCOMMIT` markers, or keep commented-out code (`tools/checkrules` rejects markers and commented-out Go statements).

**Bad**: repeats signatures, narrates an edit, leaves a `TODO`, and retains dead code.

```go
// The Order struct.
type Order struct { /* ... */ }

// GetStatus gets the status of the order.
func (o *Order) Status() OrderStatus {
	return o.status // return the status
}

// Total calculates total.
func (o *Order) Total() Money {
	// FIX: now uses CheckedAddInt64 because plain + overflowed
	// TODO: cache this later
	// var sum int64
	return computeTotal(o.lines)
}
```

**Good**: states contracts callers cannot see, gives reasons inline, and leaves no dead code.

```go
// Order is the aggregate root for customer orders.
// Lines change only through root methods keyed by SKU.
type Order struct { /* ... */ }

// PlaceOrder creates a placed Order. The use case supplies id and now.
func PlaceOrder(id OrderID, customerID sharedkernel.UserID, address DeliveryAddress, lines []OrderLine, now time.Time) (*Order, error) {
	// ...
	return nil, nil
}

// Total computes the order total on read (DOM-14).
func (o *Order) Total() Money {
	// ...
	return Money{}
}

// ParsePlainPassword enforces structural bounds only; new-password policy lives in CheckNewPassword.
func ParsePlainPassword(raw string) (PlainPassword, error) {
	// Never trimmed: leading and trailing spaces are part of a user's password.
	if !utf8.ValidString(raw) {
		return PlainPassword{}, sharedkernel.ValidationError{Field: "password", Reason: "invalid_utf8"}
	}
	// ...
	return PlainPassword{}, nil
}
```

## A comment never excuses a workaround

Explaining a hack in prose turns it into precedent the next contributor copies, and no tool verifies when it becomes obsolete. Fix the underlying bug instead. When a real exception exists (such as a `gosec` false positive on an error code constant or a deliberate bounded cast), record it with `//nolint:<linter> // <reason>` (BP-20), which `nolintlint` checks and flags once the lint stops firing.

**Bad**: hides a race behind a sleep and an explanatory comment.

```go
id, err := place.Execute(ctx, cmd)
if err != nil {
	t.Fatalf("Execute() err = %v", err)
}
// Give the background relay time to commit the outbox row.
time.Sleep(200 * time.Millisecond)
assertOutboxCount(t, pool, id, 1)
```

The outbox row is written in the same transaction as `Insert` (ADP-31); if a test misses it, the bug is reading before `Execute` returns or querying an uncommitted transaction. Fixing the synchronization removes both the sleep and the comment.

**Good**: an intentional, tool-checked exception with its reason.

```go
// MaxOrderLines is 50, so len(lines) always fits in int32.
lineCount := int32(len(lines)) //nolint:gosec // bounded by domain.MaxOrderLines (50)
```

## Pitfalls

- Writing doc comments that enumerate implementation steps (`// 1. Loads row. 2. Validates.`) goes stale on the first refactor; state the contract instead (BP-31).
- Leaving `//nolint` without a linter name or reason fails both `nolintlint` and `tools/checkrules` (BP-20, BP-31).
- Commenting out a flaky assertion or test turns a real bug into invisible tech debt (BP-25, BP-31).
- Starting an exported doc comment with `"Returns ..."` instead of `"Status returns ..."` breaks `go doc` conventions (BP-31).
