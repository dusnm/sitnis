package cache

import (
	"container/list"
	"context"
	"sync"
	"time"
)

// LRU keeps at most a number of values, each for at most a TTL, dropping
// the least recently used first. It is safe for concurrent use.
type LRU[V any] struct {
	mu    sync.Mutex
	cap   int
	ttl   time.Duration
	now   func() time.Time
	order *list.List // of *entry[V], most recently used first
	items map[string]*list.Element
	calls map[string]*call[V]
}

type entry[V any] struct {
	key     string
	value   V
	expires time.Time
}

// call is a computation in flight, which concurrent misses on its key
// wait for instead of computing again.
type call[V any] struct {
	done  chan struct{}
	value V
	err   error
}

// NewLRU creates a cache of at most capacity values (at least 1).
func NewLRU[V any](capacity int, ttl time.Duration) *LRU[V] {
	return &LRU[V]{
		cap:   max(capacity, 1),
		ttl:   ttl,
		now:   time.Now,
		order: list.New(),
		items: map[string]*list.Element{},
		calls: map[string]*call[V]{},
	}
}

// Len is how many values are kept, expired ones included until they're
// looked up or pushed out.
func (c *LRU[V]) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.order.Len()
}

// GetOrCompute returns the value for key, and whether it was kept. On a
// miss it computes the value with fn and keeps it, unless fn fails. While
// it is computed, other callers with the same key wait for it; if it
// fails they compute it themselves, so one caller's cancelled request
// doesn't fail the others.
func (c *LRU[V]) GetOrCompute(ctx context.Context, key string, fn func(context.Context) (V, error)) (V, bool, error) {
	c.mu.Lock()
	if v, ok := c.get(key); ok {
		c.mu.Unlock()
		return v, true, nil
	}

	if cl, ok := c.calls[key]; ok {
		c.mu.Unlock()

		select {
		case <-cl.done:
			if cl.err == nil {
				return cl.value, true, nil
			}
		case <-ctx.Done():
			var zero V
			return zero, false, ctx.Err()
		}

		v, err := fn(ctx)
		return v, false, err
	}

	cl := &call[V]{done: make(chan struct{})}
	c.calls[key] = cl
	c.mu.Unlock()

	// A panic in fn must not leave waiters blocked.
	finished := false
	defer func() {
		if !finished {
			c.mu.Lock()
			delete(c.calls, key)
			c.mu.Unlock()
			cl.err = context.Canceled
			close(cl.done)
		}
	}()

	v, err := fn(ctx)

	c.mu.Lock()
	delete(c.calls, key)
	if err == nil {
		c.put(key, v)
	}
	c.mu.Unlock()

	cl.value, cl.err = v, err
	finished = true
	close(cl.done)

	return v, false, err
}

// get looks key up, dropping it when expired; c.mu is held.
func (c *LRU[V]) get(key string) (V, bool) {
	el, ok := c.items[key]
	if !ok {
		var zero V
		return zero, false
	}

	e := el.Value.(*entry[V])
	if !c.now().Before(e.expires) {
		c.order.Remove(el)
		delete(c.items, key)

		var zero V
		return zero, false
	}

	c.order.MoveToFront(el)

	return e.value, true
}

// put keeps a value, pushing out the least recently used past the
// capacity; c.mu is held.
func (c *LRU[V]) put(key string, v V) {
	expires := c.now().Add(c.ttl)
	if el, ok := c.items[key]; ok {
		e := el.Value.(*entry[V])
		e.value, e.expires = v, expires
		c.order.MoveToFront(el)

		return
	}

	c.items[key] = c.order.PushFront(&entry[V]{key: key, value: v, expires: expires})
	for c.order.Len() > c.cap {
		last := c.order.Back()
		c.order.Remove(last)
		delete(c.items, last.Value.(*entry[V]).key)
	}
}
