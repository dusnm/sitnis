package cmd

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"sitnis/pkg/container"
	"sitnis/pkg/storage"
)

// referencedKeys are the file storage keys rows refer to. A new column
// holding a key belongs here, or `storage check -delete` deletes its
// files.
const referencedKeys = `
	SELECT photo_key FROM users WHERE photo_key IS NOT NULL
	UNION SELECT storage_key FROM monthly_reports
	UNION SELECT storage_key FROM data_exports WHERE storage_key IS NOT NULL
	UNION SELECT attachment_key FROM email_outbox WHERE attachment_key IS NOT NULL
	UNION SELECT icon_key FROM subscriptions WHERE icon_key IS NOT NULL`

// StorageCheck lists stored files no row refers to (left behind by a
// crash between deleting a row and its file, or by a write that never
// finished) and, with -delete, deletes them. Files changed in the last
// -min-age are skipped: a file is stored before the row that refers to
// it is committed.
func StorageCheck(res container.Resources, args []string) int {
	if len(args) == 0 || args[0] != "check" {
		fmt.Fprintln(os.Stderr, "usage: storage check [-delete] [-min-age 1h]")
		return 2
	}

	fs := flag.NewFlagSet("storage check", flag.ContinueOnError)
	del := fs.Bool("delete", false, "delete the files found")
	minAge := fs.Duration("min-age", time.Hour, "skip files changed more recently than this")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}

	if *minAge < time.Minute {
		fmt.Fprintln(os.Stderr, "error: -min-age must be at least 1m")
		return 2
	}

	c, err := load(res)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer c.Close()

	lister, ok := c.Files().(storage.Lister)
	if !ok {
		fmt.Fprintln(os.Stderr, "error: this file storage can't list its files")
		return 1
	}

	if err := pingDB(c); err != nil {
		fmt.Fprintln(os.Stderr, "error: connecting to the database:", err)
		return 1
	}

	pool, err := c.DB()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()

	// The cutoff is taken before reading the keys, so a file stored and
	// referred to after the read is younger than it and skipped.
	before := time.Now().Add(-*minAge)

	referenced, err := keys(ctx, pool)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: reading the stored keys:", err)
		return 1
	}

	orphans, err := storage.Orphans(ctx, lister, referenced, before)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: listing files:", err)
		return 1
	}

	var size int64
	failed := 0
	for _, o := range orphans {
		size += o.Size
		if !*del {
			fmt.Printf("%s\t%d\t%s\n", o.Key, o.Size, o.Modified.UTC().Format(time.RFC3339))
			continue
		}

		if err := c.Files().Delete(ctx, o.Key); err != nil {
			fmt.Fprintf(os.Stderr, "error: deleting %s: %v\n", o.Key, err)
			failed++

			continue
		}

		fmt.Printf("deleted %s\n", o.Key)
	}

	switch {
	case len(orphans) == 0:
		fmt.Printf("no orphaned files (%d referenced)\n", len(referenced))
	case !*del:
		fmt.Printf("%d orphaned files, %d bytes; run storage check -delete to delete them\n", len(orphans), size)
	default:
		fmt.Printf("deleted %d of %d orphaned files\n", len(orphans)-failed, len(orphans))
	}

	if failed > 0 {
		return 1
	}

	return 0
}

// keys reads every file storage key rows refer to.
func keys(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	rows, err := pool.Query(ctx, referencedKeys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}

		out[k] = true
	}

	return out, rows.Err()
}
