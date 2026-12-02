package auth

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// PurgeInterval is how often expired sessions are deleted.
const PurgeInterval = time.Hour

// Purger deletes expired sessions; *Service implements it.
type Purger interface {
	PurgeExpiredSessions(ctx context.Context) (int64, error)
}

// SessionPurger deletes expired sessions at start and then every
// interval, until Close.
type SessionPurger struct {
	purger   Purger
	interval time.Duration
	logger   *slog.Logger

	mu      sync.Mutex
	started bool
	closed  bool
	stop    chan struct{}
	done    chan struct{}
}

// NewSessionPurger creates the purger; Start runs it.
func NewSessionPurger(p Purger, interval time.Duration, logger *slog.Logger) *SessionPurger {
	return &SessionPurger{purger: p, interval: interval, logger: logger.With("component", "session-purge"),
		stop: make(chan struct{}), done: make(chan struct{})}
}

// Start runs the purge in the background; after Close it does nothing.
func (p *SessionPurger) Start() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.started || p.closed {
		return
	}

	p.started = true
	go p.loop()
}

// Close stops it and waits for a running purge. It implements io.Closer.
func (p *SessionPurger) Close() error {
	p.mu.Lock()
	started := p.started
	if !p.closed {
		p.closed = true
		close(p.stop)
	}
	p.mu.Unlock()

	if started {
		<-p.done
	}

	return nil
}

func (p *SessionPurger) purge() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	n, err := p.purger.PurgeExpiredSessions(ctx)
	switch {
	case err != nil:
		p.logger.Warn("deleting expired sessions failed", slog.Any("error", err))
	case n > 0:
		p.logger.Info("deleted expired sessions", slog.Int64("count", n))
	}
}

func (p *SessionPurger) loop() {
	defer close(p.done)

	p.purge()

	t := time.NewTicker(p.interval)
	defer t.Stop()

	for {
		select {
		case <-p.stop:
			return
		case <-t.C:
			p.purge()
		}
	}
}
