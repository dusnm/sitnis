// Package migrate upgrades a database's schema with the per-release
// scripts in docs/upgrade (X.Y.Z.sql), each applied once, in version
// order, and recorded in schema_migrations.
//
// Each script is one transaction, written between a "BEGIN;" line and a
// "COMMIT;" line so it can also be run by hand with psql. The runner
// replaces those two lines with a transaction of its own, which also
// records the script: a script and its record commit together or not at
// all.
package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// lockKey is the advisory lock held while migrating, so two runs (two
// servers' upgrades) never apply the same script.
const lockKey = 7_302_114_916

// createTable creates schema_migrations. It matches
// docker/provision/01-schema.sql.
const createTable = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version    text PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
)`

// Version is a release's version number.
type Version [3]int

// ParseVersion parses "1.2.3" or "v1.2.3".
func ParseVersion(s string) (Version, error) {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(s), "v"), ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("%q isn't a release version (X.Y.Z)", s)
	}

	var v Version
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p == "" || (len(p) > 1 && p[0] == '0') {
			return Version{}, fmt.Errorf("%q isn't a release version (X.Y.Z)", s)
		}
		v[i] = n
	}

	return v, nil
}

// Compare returns -1, 0 or 1 as v is older than, the same as or newer
// than o.
func (v Version) Compare(o Version) int {
	return slices.Compare(v[:], o[:])
}

func (v Version) String() string {
	return strconv.Itoa(v[0]) + "." + strconv.Itoa(v[1]) + "." + strconv.Itoa(v[2])
}

// Script is one release's upgrade script.
type Script struct {
	Version Version
	// Body is the script without its BEGIN; and COMMIT; lines.
	Body string
}

// Load reads the X.Y.Z.sql files at the root of fsys, oldest first. Every
// file must be one transaction between a "BEGIN;" line and a "COMMIT;"
// line, with nothing but comments outside it.
func Load(fsys fs.FS) ([]Script, error) {
	names, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return nil, err
	}

	scripts := make([]Script, 0, len(names))
	for _, name := range names {
		v, err := ParseVersion(strings.TrimSuffix(path.Base(name), ".sql"))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}

		body, err := unwrap(string(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}

		scripts = append(scripts, Script{Version: v, Body: body})
	}

	slices.SortFunc(scripts, func(a, b Script) int { return a.Version.Compare(b.Version) })

	return scripts, nil
}

// unwrap returns what's between a script's BEGIN; and COMMIT; lines.
func unwrap(sql string) (string, error) {
	lines := strings.Split(sql, "\n")
	begin, commit := -1, -1
	for i, l := range lines {
		switch strings.TrimSpace(l) {
		case "BEGIN;":
			if begin >= 0 {
				return "", errors.New(`more than one "BEGIN;" line`)
			}
			begin = i
		case "COMMIT;":
			if commit >= 0 {
				return "", errors.New(`more than one "COMMIT;" line`)
			}
			commit = i
		}
	}

	if begin < 0 || commit < begin {
		return "", errors.New(`the script must be one transaction, between a "BEGIN;" line and a "COMMIT;" line`)
	}

	for i, l := range lines {
		if i > begin && i < commit {
			continue
		}

		if t := strings.TrimSpace(l); t != "" && t != "BEGIN;" && t != "COMMIT;" && !strings.HasPrefix(t, "--") {
			return "", fmt.Errorf("line %d is outside the transaction", i+1)
		}
	}

	return strings.Join(lines[begin+1:commit], "\n"), nil
}

// Status is what a database has had of the scripts.
type Status struct {
	// Tracked says the database has schema_migrations. One without it
	// predates the runner and needs a baseline first.
	Tracked bool
	Applied []Version
	Pending []Script
}

// Migrator applies scripts to the database on one connection.
type Migrator struct {
	conn    *pgx.Conn
	scripts []Script
}

// New returns a Migrator for scripts (from Load) on conn.
func New(conn *pgx.Conn, scripts []Script) *Migrator {
	return &Migrator{conn: conn, scripts: scripts}
}

// Status reports which scripts are applied and which are pending.
func (m *Migrator) Status(ctx context.Context) (Status, error) {
	var tracked bool
	if err := m.conn.QueryRow(ctx, `SELECT to_regclass('schema_migrations') IS NOT NULL`).Scan(&tracked); err != nil {
		return Status{}, err
	}

	if !tracked {
		return Status{Pending: m.scripts}, nil
	}

	rows, err := m.conn.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return Status{}, err
	}

	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return Status{}, err
	}

	st := Status{Tracked: true}
	have := map[Version]bool{}
	for _, n := range names {
		v, err := ParseVersion(n)
		if err != nil {
			return Status{}, fmt.Errorf("schema_migrations: %w", err)
		}
		have[v] = true
		st.Applied = append(st.Applied, v)
	}
	slices.SortFunc(st.Applied, Version.Compare)

	for _, s := range m.scripts {
		if !have[s.Version] {
			st.Pending = append(st.Pending, s)
		}
	}

	return st, nil
}

// ErrNoBaseline is returned when a database without schema_migrations
// doesn't say which release it runs.
var ErrNoBaseline = errors.New("the database has no schema_migrations and app_state doesn't say which release it ran; give the release whose schema it has with -baseline X.Y.Z")

// Baseline records every script up to and including v as applied, in a
// database without schema_migrations: one whose schema came from an
// older release's provisioning and the scripts run by hand. It creates
// the table. A database that has it is left as it is.
func (m *Migrator) Baseline(ctx context.Context, v Version) (bool, error) {
	return m.inLock(ctx, func() (bool, error) {
		tx, err := m.conn.Begin(ctx)
		if err != nil {
			return false, err
		}
		defer tx.Rollback(context.WithoutCancel(ctx))

		var tracked bool
		if err := tx.QueryRow(ctx, `SELECT to_regclass('schema_migrations') IS NOT NULL`).Scan(&tracked); err != nil {
			return false, err
		}

		if tracked {
			return false, nil
		}

		if _, err := tx.Exec(ctx, createTable); err != nil {
			return false, err
		}

		for _, s := range m.scripts {
			if s.Version.Compare(v) > 0 {
				break
			}

			if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, s.Version.String()); err != nil {
				return false, err
			}
		}

		return true, tx.Commit(ctx)
	})
}

// AnnouncedVersion is the last release a server ran on this database
// (app_state, written at each start), for a baseline. It returns
// ErrNoBaseline when there's none, or it isn't a release.
func (m *Migrator) AnnouncedVersion(ctx context.Context) (Version, error) {
	var exists bool
	if err := m.conn.QueryRow(ctx, `SELECT to_regclass('app_state') IS NOT NULL`).Scan(&exists); err != nil {
		return Version{}, err
	}

	if !exists {
		return Version{}, ErrNoBaseline
	}

	var s string
	err := m.conn.QueryRow(ctx, `SELECT announced_version FROM app_state`).Scan(&s)
	if errors.Is(err, pgx.ErrNoRows) {
		return Version{}, ErrNoBaseline
	}

	if err != nil {
		return Version{}, err
	}

	v, err := ParseVersion(s)
	if err != nil {
		return Version{}, ErrNoBaseline
	}

	return v, nil
}

// Up applies the pending scripts, oldest first, each in a transaction
// with its record, and stops at the first that fails. It returns the
// scripts applied. The database must have schema_migrations (Baseline).
// Before applying, it calls before with each script; before may be nil.
func (m *Migrator) Up(ctx context.Context, before func(Script)) ([]Version, error) {
	var applied []Version
	_, err := m.inLock(ctx, func() (bool, error) {
		st, err := m.Status(ctx)
		if err != nil {
			return false, err
		}

		if !st.Tracked {
			return false, errors.New("the database has no schema_migrations yet: run a baseline first")
		}

		for _, s := range st.Pending {
			if before != nil {
				before(s)
			}

			if err := m.apply(ctx, s); err != nil {
				return false, fmt.Errorf("%s.sql: %w", s.Version, err)
			}

			applied = append(applied, s.Version)
		}

		return true, nil
	})

	return applied, err
}

func (m *Migrator) apply(ctx context.Context, s Script) error {
	tx, err := m.conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))

	// The simple protocol, for a script of many statements.
	if err := tx.Conn().PgConn().Exec(ctx, s.Body).Close(); err != nil {
		return err
	}

	// The script may have recorded itself (the one that added the table
	// records the releases before it).
	if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT DO NOTHING`, s.Version.String()); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// inLock runs fn holding the migration lock.
func (m *Migrator) inLock(ctx context.Context, fn func() (bool, error)) (bool, error) {
	if _, err := m.conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, lockKey); err != nil {
		return false, fmt.Errorf("taking the migration lock: %w", err)
	}
	defer m.conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, lockKey) //nolint:errcheck

	return fn()
}
