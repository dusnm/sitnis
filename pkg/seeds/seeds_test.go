package seeds_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sitnis/pkg/seeds"
)

func TestListSortsAndFilters(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"002_b.sql", "001_a.sql", "notes.txt", "010_c.sql"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	files, err := seeds.List(dir)
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}

	if strings.Join(names, ",") != "001_a.sql,002_b.sql,010_c.sql" {
		t.Fatalf("List = %v", names)
	}

	if _, err := seeds.List(t.TempDir()); !errors.Is(err, seeds.ErrNoFiles) {
		t.Fatalf("empty dir: %v", err)
	}
}

// Needs a provisioned database (SITNIS_TEST_DATABASE_URL). Everything runs
// in a transaction that is rolled back.
func TestRunAndSeedState(t *testing.T) {
	url := os.Getenv("SITNIS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SITNIS_TEST_DATABASE_URL not set")
	}

	ctx := t.Context()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE seed_probe (n int PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	files := map[string]string{
		"001_ok.sql":   "INSERT INTO seed_probe VALUES (1);\nINSERT INTO seed_probe VALUES (2);",
		"002_bad.sql":  "INSERT INTO seed_probe VALUES (3);\nINSERT INTO seed_probe VALUES (1);", // duplicate key
		"003_more.sql": "INSERT INTO seed_probe VALUES (4);",
	}
	for name, sql := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(sql), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var out bytes.Buffer
	res, err := seeds.Run(ctx, tx, dir, &out)
	if err != nil || res.Files != 3 || res.Failed != 1 {
		t.Fatalf("Run = %+v, %v\n%s", res, err, out.String())
	}

	if !strings.Contains(out.String(), "FAIL 002_bad.sql") || !strings.Contains(out.String(), "ok   003_more.sql") {
		t.Fatalf("output:\n%s", out.String())
	}

	// The failing file left nothing behind (no 3); the others ran.
	var got []int
	rows, _ := tx.Query(ctx, `SELECT n FROM seed_probe ORDER BY n`)
	got, err = pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil || len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 4 {
		t.Fatalf("rows %v, %v", got, err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM seed_state`); err != nil {
		t.Fatal(err)
	}

	if seeded, err := seeds.Seeded(ctx, tx); err != nil || seeded {
		t.Fatalf("Seeded before marking = %v, %v", seeded, err)
	}

	for range 2 { // marking twice is fine
		if err := seeds.MarkSeeded(ctx, tx); err != nil {
			t.Fatal(err)
		}
	}

	if seeded, err := seeds.Seeded(ctx, tx); err != nil || !seeded {
		t.Fatalf("Seeded after marking = %v, %v", seeded, err)
	}
}
