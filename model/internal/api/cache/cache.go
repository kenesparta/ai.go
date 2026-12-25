package cache

import (
	"context"
	"slices"
	"sync"
	"time"

	"example.com/model/internal/orders/application"
	"example.com/model/internal/orders/domain"
	"example.com/model/internal/sharedkernel"
)

const (
	MaxViews = 1024
	ViewTTL  = 30 * time.Second
)

type cacheKey struct {
	owner sharedkernel.UserID
	id    domain.OrderID
}

type cacheEntry struct {
	view      *application.OrderView
	expiresAt time.Time
}

type inflight struct {
	done chan struct{}
	view *application.OrderView
	err  error
}

// CachedOrderQueries wraps OrderQueries with a bounded, owner-scoped TTL cache and miss coalescing (PRF-08).
type CachedOrderQueries struct {
	inner   application.OrderQueries
	now     func() time.Time
	maxSize int
	ttl     time.Duration

	mu      sync.Mutex
	entries map[cacheKey]cacheEntry
	order   []cacheKey
	calls   map[cacheKey]*inflight
}

// NewCachedOrderQueries constructs a bounded view cache.
func NewCachedOrderQueries(inner application.OrderQueries, maxSize int, ttl time.Duration) *CachedOrderQueries {
	if maxSize <= 0 {
		maxSize = MaxViews
	}
	if ttl <= 0 {
		ttl = ViewTTL
	}
	return &CachedOrderQueries{
		inner:   inner,
		now:     func() time.Time { return time.Now().UTC() },
		maxSize: maxSize,
		ttl:     ttl,
		entries: make(map[cacheKey]cacheEntry),
		calls:   make(map[cacheKey]*inflight),
	}
}

func cloneView(view *application.OrderView) *application.OrderView {
	if view == nil {
		return nil
	}
	result := *view
	result.Lines = slices.Clone(view.Lines)
	if view.ShippedAt != nil {
		at := *view.ShippedAt
		result.ShippedAt = &at
	}
	return &result
}

// FindView returns a caller-owned view, coalescing owner-scoped misses and counting freshness from read start (PRF-08).
func (c *CachedOrderQueries) FindView(ctx context.Context, id domain.OrderID, owner sharedkernel.UserID) (*application.OrderView, error) {
	key := cacheKey{owner: owner, id: id}
	now := c.now()

	c.mu.Lock()
	if entry, ok := c.entries[key]; ok && now.Before(entry.expiresAt) {
		c.mu.Unlock()
		return cloneView(entry.view), nil
	}
	if call, ok := c.calls[key]; ok {
		c.mu.Unlock()
		select {
		case <-call.done:
			return cloneView(call.view), call.err
		case <-ctx.Done():
			return nil, domain.NewOrderInfraError(ctx.Err())
		}
	}
	call := &inflight{done: make(chan struct{})}
	c.calls[key] = call
	c.mu.Unlock()

	readStart := c.now()
	view, err := c.inner.FindView(ctx, id, owner)
	// Only the cache and its waiters share this immutable snapshot.
	snapshot := cloneView(view)

	c.mu.Lock()
	call.view = snapshot
	call.err = err
	close(call.done)
	delete(c.calls, key)
	if err == nil && view != nil {
		expiresAt := readStart.Add(c.ttl)
		if c.now().Before(expiresAt) {
			if _, exists := c.entries[key]; !exists {
				for len(c.entries) >= c.maxSize && len(c.order) > 0 {
					evict := c.order[0]
					c.order = c.order[1:]
					delete(c.entries, evict)
				}
				c.order = append(c.order, key)
			}
			c.entries[key] = cacheEntry{view: snapshot, expiresAt: expiresAt}
		}
	}
	c.mu.Unlock()
	return view, err
}

// ListForCustomer delegates uncached list reads directly.
func (c *CachedOrderQueries) ListForCustomer(
	ctx context.Context,
	owner sharedkernel.UserID,
	filter application.OrderFilter,
	page sharedkernel.PageRequest,
) (sharedkernel.Page[application.OrderSummary], error) {
	return c.inner.ListForCustomer(ctx, owner, filter, page)
}
