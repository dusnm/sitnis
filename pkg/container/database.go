package container

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"sitnis/pkg/config"
	"sitnis/pkg/repositories"
)

// DB is the Postgres connection pool. Creating it does not connect;
// connections are opened on first use. The pool is closed on shutdown.
func (c *Container) DB() (*pgxpool.Pool, error) {
	c.dbOnce.Do(func() {
		if c.Config.DatabaseURL == "" {
			c.dbErr = fmt.Errorf("%s is not set", config.EnvDatabaseURL)
			return
		}

		cfg, err := pgxpool.ParseConfig(c.Config.DatabaseURL)
		if err != nil {
			// The error may contain the URL; do not wrap it verbatim.
			c.dbErr = fmt.Errorf("%s: invalid connection string", config.EnvDatabaseURL)
			return
		}

		cfg.MaxConns = 10
		cfg.MaxConnIdleTime = 5 * time.Minute

		pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
		if err != nil {
			c.dbErr = fmt.Errorf("creating the database pool: %w", err)
			return
		}

		c.db = pool
		c.OnClose(closerFunc(pool.Close))
	})

	return c.db, c.dbErr
}

// closerFunc adapts a Close method without a return value to io.Closer.
type closerFunc func()

func (f closerFunc) Close() error {
	f()
	return nil
}

// dbtx is what repositories are built with: the pool, or, when the
// database is not configured, a DBTX that fails every query with the
// reason. Building repositories never fails, so commands that never query
// (routes, tests) work without a database; serve checks it at startup.
func (c *Container) dbtx() repositories.DBTX {
	pool, err := c.DB()
	if err != nil {
		return unavailableDB{err: err}
	}

	return pool
}

type unavailableDB struct{ err error }

func (u unavailableDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, u.err
}

func (u unavailableDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, u.err
}

func (u unavailableDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return errRow(u)
}

func (u unavailableDB) Begin(context.Context) (pgx.Tx, error) {
	return nil, u.err
}

type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }
