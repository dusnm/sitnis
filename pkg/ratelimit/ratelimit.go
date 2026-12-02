// Package ratelimit limits how often something may happen per key (a
// client IP, an email address) within a sliding window. State is kept in
// memory, so limits are per process.
package ratelimit

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/dusnm/sienna"
)

// Limiter allows at most Limit events per key within Window. It is safe
// for concurrent use.
type Limiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu     sync.Mutex
	events map[string][]time.Time
	sweep  time.Time
}

// New creates a limiter.
func New(limit int, window time.Duration) *Limiter {
	return &Limiter{limit: limit, window: window, now: time.Now, events: map[string][]time.Time{}}
}

// recent returns key's events inside the window; callers hold mu.
func (l *Limiter) recent(key string, now time.Time) []time.Time {
	ev := l.events[key]
	i := 0
	for i < len(ev) && now.Sub(ev[i]) >= l.window {
		i++
	}

	ev = ev[i:]
	if len(ev) == 0 {
		delete(l.events, key)
	} else {
		l.events[key] = ev
	}

	return ev
}

// sweepLocked drops idle keys once per window so memory stays bounded.
func (l *Limiter) sweepLocked(now time.Time) {
	if now.Sub(l.sweep) < l.window {
		return
	}

	l.sweep = now
	for key := range l.events {
		l.recent(key, now)
	}
}

// Allow records an event for key and reports whether it is within the
// limit. Denied events are not recorded.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweepLocked(now)

	if len(l.recent(key, now)) >= l.limit {
		return false
	}

	l.events[key] = append(l.events[key], now)

	return true
}

// Blocked reports whether key has reached the limit, without recording
// anything. Use with Hit to count only some events, e.g. failed logins.
func (l *Limiter) Blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return len(l.recent(key, l.now())) >= l.limit
}

// Hit records an event for key.
func (l *Limiter) Hit(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweepLocked(now)
	l.recent(key, now)
	l.events[key] = append(l.events[key], now)
}

// Reset forgets key's events, e.g. after a successful login.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	delete(l.events, key)
}

// PerIP limits requests per client address (from middleware.RealIP),
// answering 429 with Retry-After when the limit is reached.
func PerIP(l *Limiter) sienna.Middleware {
	return func(next sienna.HandlerFunc) sienna.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			key := sienna.ClientIP(r.Context()).String()
			if !l.Allow(key) {
				w.Header().Set("Retry-After", strconv.Itoa(int(l.window.Seconds())))

				return sienna.NewError(http.StatusTooManyRequests, "Too many requests; try again later.").
					WithCode("rate_limited")
			}

			return next(w, r)
		}
	}
}
