package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func uuid(b byte) pgtype.UUID { return pgtype.UUID{Bytes: [16]byte{b}, Valid: true} }

func counting(n *atomic.Int32, v int) func(context.Context) (int, error) {
	return func(context.Context) (int, error) {
		n.Add(1)
		return v, nil
	}
}

func TestLRUKeepsAndEvicts(t *testing.T) {
	c := NewLRU[int](2, time.Minute)
	ctx := context.Background()

	var n atomic.Int32
	for _, k := range []string{"a", "b", "a", "c"} { // c pushes out b
		if _, _, err := c.GetOrCompute(ctx, k, counting(&n, 1)); err != nil {
			t.Fatal(err)
		}
	}

	if got := n.Load(); got != 3 {
		t.Fatalf("computed %d times, want 3", got)
	}

	if _, hit, _ := c.GetOrCompute(ctx, "a", counting(&n, 1)); !hit {
		t.Error("a was pushed out; it was used more recently than b")
	}

	if _, hit, _ := c.GetOrCompute(ctx, "b", counting(&n, 1)); hit {
		t.Error("b is still kept past the capacity")
	}

	if c.Len() != 2 {
		t.Errorf("Len = %d, want 2", c.Len())
	}
}

func TestLRUExpires(t *testing.T) {
	c := NewLRU[int](10, time.Minute)
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	ctx := context.Background()

	var n atomic.Int32
	c.GetOrCompute(ctx, "k", counting(&n, 1))
	now = now.Add(59 * time.Second)
	if _, hit, _ := c.GetOrCompute(ctx, "k", counting(&n, 1)); !hit {
		t.Error("expired before its TTL")
	}

	now = now.Add(time.Second)
	if _, hit, _ := c.GetOrCompute(ctx, "k", counting(&n, 1)); hit {
		t.Error("kept past its TTL")
	}
}

func TestLRUDoesNotKeepErrors(t *testing.T) {
	c := NewLRU[int](10, time.Minute)
	ctx := context.Background()
	boom := errors.New("boom")

	if _, _, err := c.GetOrCompute(ctx, "k", func(context.Context) (int, error) { return 0, boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}

	v, hit, err := c.GetOrCompute(ctx, "k", func(context.Context) (int, error) { return 7, nil })
	if err != nil || hit || v != 7 {
		t.Errorf("got %d, %v, %v; want 7 computed again", v, hit, err)
	}
}

func TestLRUComputesOnceForConcurrentMisses(t *testing.T) {
	c := NewLRU[int](10, time.Minute)
	ctx := context.Background()

	release := make(chan struct{})
	var n atomic.Int32
	slow := func(context.Context) (int, error) {
		n.Add(1)
		<-release
		return 42, nil
	}

	var wg sync.WaitGroup
	results := make([]int, 8)
	for i := range results {
		wg.Go(func() {
			v, _, err := c.GetOrCompute(ctx, "k", slow)
			if err != nil {
				t.Error(err)
			}
			results[i] = v
		})
	}

	// Let the callers line up behind the first, then finish it.
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()

	if got := n.Load(); got != 1 {
		t.Errorf("computed %d times, want 1", got)
	}

	for i, v := range results {
		if v != 42 {
			t.Errorf("caller %d got %d", i, v)
		}
	}
}

func TestCacheGenerations(t *testing.T) {
	gens := NewGenerations()
	c := New[int]("report", gens, DefaultConfig(), nil)
	ctx := context.Background()
	a, b := uuid(1), uuid(2)

	var n atomic.Int32
	get := func(h pgtype.UUID, key string) {
		if _, err := c.Get(ctx, h, key, counting(&n, 1)); err != nil {
			t.Fatal(err)
		}
	}

	get(a, "q")
	get(a, "q")
	get(b, "q")
	if got := n.Load(); got != 2 {
		t.Fatalf("computed %d times, want 2 (once per household)", got)
	}

	gens.Bump(b)
	get(a, "q")
	if got := n.Load(); got != 2 {
		t.Error("another household's write invalidated a's result")
	}

	gens.Bump(a)
	get(a, "q")
	if got := n.Load(); got != 3 {
		t.Error("a's write left its old result in use")
	}

	gens.BumpAll()
	get(a, "q")
	get(b, "q")
	if got := n.Load(); got != 5 {
		t.Errorf("computed %d times after BumpAll, want 5", got)
	}

	get(a, "other")
	if got := n.Load(); got != 6 {
		t.Error("a different key shared a result")
	}
}

func TestCacheOff(t *testing.T) {
	ctx := context.Background()
	var n atomic.Int32

	for _, c := range []*Cache[int]{nil, New[int]("report", NewGenerations(), Config{}, nil)} {
		n.Store(0)
		c.Get(ctx, uuid(1), "q", counting(&n, 1))
		c.Get(ctx, uuid(1), "q", counting(&n, 1))
		if got := n.Load(); got != 2 {
			t.Errorf("computed %d times with caching off, want 2", got)
		}
	}
}

func TestBumpInvalidHousehold(t *testing.T) {
	g := NewGenerations()
	g.Bump(pgtype.UUID{})
	if hh, all := g.Of(pgtype.UUID{}); hh != 0 || all != 0 {
		t.Errorf("an invalid household was bumped: %d, %d", hh, all)
	}
}

func TestStats(t *testing.T) {
	gens := NewGenerations()
	c := New[int]("report", gens, DefaultConfig(), nil)
	New[int]("categories", gens, DefaultConfig(), nil)
	New[int]("off", gens, Config{}, nil) // caching off: not counted

	var n atomic.Int32
	ctx := context.Background()
	for range 3 {
		if _, err := c.Get(ctx, uuid(1), "k", counting(&n, 1)); err != nil {
			t.Fatal(err)
		}
	}

	got := gens.Stats()
	if len(got) != 2 || got[0].Kind != "categories" || got[1].Kind != "report" {
		t.Fatalf("Stats = %+v", got)
	}

	if r := got[1]; r.Hits != 2 || r.Misses != 1 || r.Entries != 1 {
		t.Fatalf("report stats = %+v", r)
	}
}
