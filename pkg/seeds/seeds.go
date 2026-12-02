// Package seeds loads development demo data: it runs .sql seed files and
// records in seed_state that seeding finished. Accounts are seeded from
// users.json by the seed command instead, because passwords must be
// hashed and TOTP keys sealed with the app's own settings.
package seeds

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"sitnis/pkg/repositories"
)

// ErrNoFiles means a seed directory holds no .sql files.
var ErrNoFiles = errors.New("no .sql seed files")

// Result counts the seed files run and how many failed.
type Result struct {
	Files, Failed int
}

// List returns the regular .sql files in dir, sorted by name, or
// ErrNoFiles when there are none.
func List(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var files []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}

	if len(files) == 0 {
		return nil, ErrNoFiles
	}

	slices.Sort(files)

	return files, nil
}

// Run executes every .sql file in dir in name order, each in its own
// transaction so a failing file leaves none of its rows behind. It
// reports each file to out and keeps going after a failure.
func Run(ctx context.Context, db repositories.DBTX, dir string, out io.Writer) (Result, error) {
	files, err := List(dir)
	if err != nil {
		return Result{}, err
	}

	var res Result
	for _, path := range files {
		res.Files++

		if err := runFile(ctx, db, path); err != nil {
			res.Failed++
			fmt.Fprintf(out, "FAIL %s: %s\n", filepath.Base(path), err)

			continue
		}

		fmt.Fprintf(out, "ok   %s\n", filepath.Base(path))
	}

	return res, nil
}

func runFile(ctx context.Context, db repositories.DBTX, path string) error {
	sql, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	return repositories.InTx(ctx, db, func(tx pgx.Tx) error {
		// Without arguments pgx uses the simple protocol, which runs a
		// file of several statements in one call.
		_, err := tx.Exec(ctx, string(sql))
		return err
	})
}

// Seeded tells whether seeding finished on this database before.
func Seeded(ctx context.Context, db repositories.DBTX) (bool, error) {
	var seeded bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM seed_state)`).Scan(&seeded)

	return seeded, err
}

// MarkSeeded records that seeding finished. Call it only when every seed
// succeeded, so a run that failed partway seeds again with -if-empty.
func MarkSeeded(ctx context.Context, db repositories.DBTX) error {
	_, err := db.Exec(ctx, `
		INSERT INTO seed_state (id, seeded_at) VALUES (1, now())
		ON CONFLICT (id) DO UPDATE SET seeded_at = excluded.seeded_at`)

	return err
}
