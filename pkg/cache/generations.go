package cache

import (
	"sync"

	"github.com/jackc/pgx/v5/pgtype"
)

// Bumper is told about writes: Bump after a write to one household's
// data, BumpAll after one that may change any household's (a new
// exchange rate list, a member moving between households).
// *Generations implements it.
type Bumper interface {
	Bump(household pgtype.UUID)
	BumpAll()
}

// Nop is a Bumper that does nothing, for when nothing is cached.
type Nop struct{}

// Bump implements Bumper.
func (Nop) Bump(pgtype.UUID) {}

// BumpAll implements Bumper.
func (Nop) BumpAll() {}

// Generations numbers each household's writes, and all writes that
// concern every household. It is safe for concurrent use.
type Generations struct {
	mu     sync.Mutex
	global uint64
	byID   map[pgtype.UUID]uint64
	// stats are the caches' numbers, for Stats.
	stats []func() Stats
}

// NewGenerations creates the counters, all at zero.
func NewGenerations() *Generations {
	return &Generations{byID: map[pgtype.UUID]uint64{}}
}

// Of returns the household's generation and the global one.
func (g *Generations) Of(household pgtype.UUID) (hh, global uint64) {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.byID[household], g.global
}

// Bump implements Bumper; an invalid household bumps nothing.
func (g *Generations) Bump(household pgtype.UUID) {
	if !household.Valid {
		return
	}

	g.mu.Lock()
	g.byID[household]++
	g.mu.Unlock()
}

// BumpAll implements Bumper.
func (g *Generations) BumpAll() {
	g.mu.Lock()
	g.global++
	g.mu.Unlock()
}
