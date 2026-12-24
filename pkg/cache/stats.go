package cache

import (
	"slices"
	"strings"
	"sync/atomic"
)

// Stats is how one kind of cached read is doing since the server started.
type Stats struct {
	Kind    string
	Entries int
	Hits    int64
	Misses  int64
}

type counters struct {
	hits, misses atomic.Int64
}

// stats reports the cache's numbers.
func (c *Cache[V]) stats() Stats {
	s := Stats{Kind: c.kind, Hits: c.count.hits.Load(), Misses: c.count.misses.Load()}
	if c.lru != nil {
		s.Entries = c.lru.Len()
	}

	return s
}

// register makes the cache's numbers part of Stats.
func (g *Generations) register(fn func() Stats) {
	g.mu.Lock()
	g.stats = append(g.stats, fn)
	g.mu.Unlock()
}

// Stats reports each kind of cached read made with these generations
// (and caching on), by kind.
func (g *Generations) Stats() []Stats {
	g.mu.Lock()
	fns := slices.Clone(g.stats)
	g.mu.Unlock()

	out := make([]Stats, 0, len(fns))
	for _, fn := range fns {
		out = append(out, fn())
	}

	slices.SortFunc(out, func(a, b Stats) int { return strings.Compare(a.Kind, b.Kind) })

	return out
}
