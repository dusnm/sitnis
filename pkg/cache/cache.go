// Package cache keeps the results of heavy reads in memory, per
// household, for a short while (cache-aside).
//
// Entries aren't invalidated one by one. Each household has a generation
// number that every write to it bumps (see Generations), and an entry's
// key holds the generation it was computed at, so after a bump the old
// entries are never read again; they age out by LRU or TTL. The TTL is
// also the backstop for a write that bumps nothing, such as one made by
// another process (a CLI command) or straight in the database.
//
// The cache is in-process: with several app instances each would keep its
// own, and a write on one wouldn't reach the others before the TTL.
package cache

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Config sizes the caches; the zero value turns them off.
type Config struct {
	// Entries is how many results each kind of read keeps at most; 0
	// turns caching off.
	Entries int
	// TTL is how long a result is kept at most.
	TTL time.Duration
}

// DefaultConfig keeps 2000 results of each kind for up to 5 minutes.
func DefaultConfig() Config {
	return Config{Entries: 2000, TTL: 5 * time.Minute}
}

// Cache is one kind of cached read (e.g. "report"), keyed by household.
// A nil *Cache, or one built with caching off, computes every time.
type Cache[V any] struct {
	kind   string
	gens   *Generations
	lru    *LRU[V]
	logger *slog.Logger
	count  counters
}

// New creates a cache of one kind of read; gens must be the generations
// every writer bumps.
func New[V any](kind string, gens *Generations, cfg Config, logger *slog.Logger) *Cache[V] {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}

	c := &Cache[V]{kind: kind, gens: gens, logger: logger}
	if cfg.Entries > 0 && cfg.TTL > 0 && gens != nil {
		c.lru = NewLRU[V](cfg.Entries, cfg.TTL)
		gens.register(c.stats)
	}

	return c
}

// Get returns the household's result for key, computing it with fn on a
// miss. key must hold everything else the result depends on: the user,
// the parameters, the day. Errors are returned, never cached.
func (c *Cache[V]) Get(ctx context.Context, household pgtype.UUID, key string, fn func(context.Context) (V, error)) (V, error) {
	if c == nil || c.lru == nil || !household.Valid {
		return fn(ctx)
	}

	hg, gg := c.gens.Of(household)
	full := Key(c.kind, household.String(), strconv.FormatUint(hg, 10), strconv.FormatUint(gg, 10), key)

	start := time.Now()
	v, hit, err := c.lru.GetOrCompute(ctx, full, fn)
	if hit {
		c.count.hits.Add(1)
	} else {
		c.count.misses.Add(1)
	}

	if err == nil && c.logger.Enabled(ctx, slog.LevelDebug) {
		c.logger.DebugContext(ctx, "cache",
			slog.String("kind", c.kind), slog.Bool("hit", hit), slog.Duration("took", time.Since(start)))
	}

	return v, err
}

// Key joins the parts of a key; a part may not hold the separator ("|"),
// so give user input (e.g. a currency) through strconv.Quote.
func Key(parts ...string) string {
	return strings.Join(parts, "|")
}
