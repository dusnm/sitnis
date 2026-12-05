package repositories

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AdvisoryLock is a Postgres session advisory lock, held on a pooled
// connection of its own, so only one server runs a job at a time.
type AdvisoryLock struct {
	pool *pgxpool.Pool
	key  int64
}

// NewAdvisoryLock creates a lock on key.
func NewAdvisoryLock(pool *pgxpool.Pool, key int64) *AdvisoryLock {
	return &AdvisoryLock{pool: pool, key: key}
}

// TryLock takes the lock if no other session holds it. Call release when
// done (it is a no-op when ok is false).
func (l *AdvisoryLock) TryLock(ctx context.Context) (release func(), ok bool, err error) {
	conn, err := l.pool.Acquire(ctx)
	if err != nil {
		return func() {}, false, err
	}

	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, l.key).Scan(&ok); err != nil || !ok {
		conn.Release()
		return func() {}, false, err
	}

	return func() {
		// Unlock on a fresh context: the run's may be cancelled.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if _, err := conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, l.key); err != nil {
			// The lock lives as long as the connection: drop it.
			_ = conn.Conn().Close(ctx)
		}

		conn.Release()
	}, true, nil
}
