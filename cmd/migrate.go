package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"sitnis/pkg/container"
	"sitnis/pkg/migrate"
)

// Migrate applies the schema upgrade scripts the database hasn't had
// (docs/upgrade/X.Y.Z.sql, built into the binary), oldest first, each
// once. A database from before schema_migrations is first baselined: from
// -baseline, or else from the last release a server ran on it.
func Migrate(res container.Resources, args []string) int {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	status := fs.Bool("status", false, "list applied and pending scripts, change nothing (exit 3 when some are pending)")
	dryRun := fs.Bool("dry-run", false, "print what would be applied, change nothing")
	baseline := fs.String("baseline", "", "for a database without schema_migrations: the release X.Y.Z whose schema it has (default: the last release a server ran on it)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	var base *migrate.Version
	if *baseline != "" {
		v, err := migrate.ParseVersion(*baseline)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error: -baseline:", err)
			return 2
		}
		base = &v
	}

	c, err := load(res)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer c.Close()

	scripts, err := migrate.Load(c.Migrations())
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: reading the upgrade scripts:", err)
		return 1
	}

	pool, err := c.DB()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: connecting to the database:", err)
		return 1
	}

	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: connecting to the database:", err)
		return 1
	}
	defer conn.Release()

	m := migrate.New(conn.Conn(), scripts)
	st, err := m.Status(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	if !st.Tracked {
		v := base
		if v == nil {
			got, err := m.AnnouncedVersion(ctx)
			if errors.Is(err, migrate.ErrNoBaseline) && *status {
				fmt.Println("no schema_migrations yet, and the release whose schema it has is unknown: run sitnis migrate -baseline X.Y.Z")
				return 3
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				return 1
			}
			v = &got
		}

		if *status || *dryRun {
			fmt.Printf("no schema_migrations yet: would record the scripts up to %s as applied\n", v)
			st = pendingAfter(st, *v)
		} else {
			if _, err := m.Baseline(ctx, *v); err != nil {
				fmt.Fprintln(os.Stderr, "error: recording the baseline:", err)
				return 1
			}
			fmt.Printf("recorded the scripts up to %s as applied (baseline)\n", v)

			if st, err = m.Status(ctx); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				return 1
			}
		}
	} else if base != nil {
		fmt.Fprintln(os.Stderr, "note: -baseline ignored, the database already has schema_migrations")
	}

	if *status {
		applied := make([]string, len(st.Applied))
		for i, v := range st.Applied {
			applied[i] = v.String()
		}
		fmt.Println("applied:", orNone(applied))
		fmt.Println("pending:", orNone(names(st.Pending)))
		if len(st.Pending) > 0 {
			return 3
		}

		return 0
	}

	if *dryRun {
		fmt.Println("would apply:", orNone(names(st.Pending)))
		return 0
	}

	applied, err := m.Up(ctx, func(s migrate.Script) { fmt.Printf("applying %s.sql\n", s.Version) })
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		fmt.Fprintln(os.Stderr, "The failed script was rolled back; the scripts before it stay applied.")
		return 1
	}

	if len(applied) == 0 {
		fmt.Println("the schema is up to date")
	} else {
		fmt.Printf("applied %d script(s); the schema is up to date\n", len(applied))
	}

	return 0
}

func pendingAfter(st migrate.Status, v migrate.Version) migrate.Status {
	var pending []migrate.Script
	for _, s := range st.Pending {
		if s.Version.Compare(v) > 0 {
			pending = append(pending, s)
		} else {
			st.Applied = append(st.Applied, s.Version)
		}
	}
	st.Pending = pending

	return st
}

func names(scripts []migrate.Script) []string {
	out := make([]string, len(scripts))
	for i, s := range scripts {
		out[i] = s.Version.String()
	}

	return out
}

func orNone(s []string) string {
	if len(s) == 0 {
		return "none"
	}

	return strings.Join(s, ", ")
}

// errSchemaBehind is returned by checkSchema when scripts are pending.
var errSchemaBehind = errors.New("the database's schema is older than this release")

// checkSchema returns errSchemaBehind (with which scripts) when the
// database hasn't had every upgrade script built into the binary, so a
// new release never runs on an old schema.
func checkSchema(ctx context.Context, pool *pgxpool.Pool, res *container.Container) error {
	scripts, err := migrate.Load(res.Migrations())
	if err != nil {
		return fmt.Errorf("reading the upgrade scripts: %w", err)
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	st, err := migrate.New(conn.Conn(), scripts).Status(ctx)
	if err != nil {
		return err
	}

	if !st.Tracked {
		return fmt.Errorf("%w: it has no schema_migrations; run `sitnis migrate` (it records what the database has, then upgrades it)", errSchemaBehind)
	}

	if len(st.Pending) > 0 {
		return fmt.Errorf("%w: pending upgrade scripts %s; back up, then run `sitnis migrate`", errSchemaBehind, strings.Join(names(st.Pending), ", "))
	}

	return nil
}
