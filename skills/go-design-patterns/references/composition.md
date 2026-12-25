# Structural choices in Go

| Pattern | Use in a Go app | Failure to guard against |
|---|---|---|
| Adapter | Translate carrier data to a worker command, or a stored row to a domain value. | A type conversion can hide an unknown status or unit mismatch. |
| Bridge | Two dimensions vary independently, such as export formats and destinations. Accept an `io.Writer` apart from the format. | A type per format and destination multiplies implementations. |
| Composite | Leaves and groups support one operation, such as a filter tree. | Bound depth and node count. Preserve root-only writes to aggregate children (DOM-22). |
| Decorator | Add metrics or bounded caching to an existing query port using a named inner field. | Promotion silently forwards methods added later without the policy. |
| Facade | Provide a narrow entry point over app startup and cleanup. | A single facade can accumulate unrelated business decisions. |
| Flyweight | Measurements show large numbers of identical immutable values. Consider `unique.Make` (PRF-11). | Sharing mutable data or interning unbounded input adds retention risk. |
| Proxy | Mediate access to a remote resource or defer expensive acquisition. | Callers need explicit cancellation and failures, even if the interface resembles a local object. |

## PAT-04 Protect the whole contract

A wrapper promising owner isolation needs to preserve it on every method. A method promoted by embedding remains callable even when no wrapper was written for it.

**Bad** — A wrapper that promises owner checks by delegating to an unscoped load.

```go
func lookup(ctx context.Context, repo application.OrderRepository,
	id domain.OrderID, owner sharedkernel.UserID,
) (*application.LoadedOrder, error) {
	return repo.FindByIDUnscoped(ctx, id)
}
```

**Good** — Keep an explicit inner dependency and test the real wrapper through its public interface. Give the test a seeded order and a different authenticated customer. This example checks a warmed cache, where the inner repository may never see the second request.

```go
func checkScopedCache(t *testing.T, o *domain.Order, other sharedkernel.UserID) {
	t.Helper()
	store := fakes.NewInMemoryOrderRepository(o)
	var q application.OrderQueries = cache.NewCachedOrderQueries(store, 2, time.Minute)
	view, err := q.FindView(t.Context(), o.ID(), o.CustomerID())
	if err != nil || view == nil || view.ID != o.ID() {
		t.Fatalf("owner lookup = (%v, %v), want order", view, err)
	}
	got, err := q.FindView(t.Context(), o.ID(), other)
	if err != nil || got != nil {
		t.Errorf("other owner lookup returned data = %t, err = %v, want false, nil",
			got != nil, err)
	}
}
```

This checks scoping alone. To prove caching, count the inner reads and require one read for two owner requests within the TTL. Mutate the first result, including `Lines` and `*ShippedAt`, then check the next result against the fixture. Copy the nested data as well as the outer struct for each caller, including coalesced waiters (BP-17). Test the list method, cancellation and typed errors separately. Scope every key and bound growth (PRF-08).

## PAT-05 Short-circuit order

**Bad** — Cache by URL outside authentication. A cached response completes the request before a principal is known.

**Good** — For protected order reads, install request correlation and cleanup outside authentication. Authenticate, check permission, validate the target and call the scoped query. Cache only an authorized projection under all relevant scopes. Finish the response and unwind cleanup once.

| Case | Observable check |
|---|---|
| Missing credential | Authentication fails and neither cache nor query runs. |
| Wrong permission | No query or cache lookup runs. |
| Wrong owner, warm cache | No other owner's view is visible. |
| Canceled miss | The underlying call sees the context. No failed result enters the cache. |
| Inner error | Preserve the cause for the mapper. Emit one response and one completion observation. |
