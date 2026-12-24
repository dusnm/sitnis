package migrate_test

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"sitnis/pkg/migrate"
)

func script(body string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("-- A test script.\n\nBEGIN;\n" + body + "\nCOMMIT;\n")}
}

func TestLoadOrdersBySemver(t *testing.T) {
	scripts, err := migrate.Load(fstest.MapFS{
		"1.0.0.sql":  script("SELECT 1;"),
		"0.0.20.sql": script("SELECT 1;"),
		"0.0.5.sql":  script("SELECT 1;"),
		"0.0.19.sql": script("SELECT 1;"),
		"README.md":  {Data: []byte("not a script")},
	})
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, s := range scripts {
		got = append(got, s.Version.String())
	}

	if want := []string{"0.0.5", "0.0.19", "0.0.20", "1.0.0"}; !slices.Equal(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}

	if scripts[0].Body != "SELECT 1;" {
		t.Fatalf("body = %q, want the transaction's contents", scripts[0].Body)
	}
}

func TestLoadRejects(t *testing.T) {
	for name, f := range map[string]fstest.MapFS{
		"bad name":         {"1.0.sql": script("SELECT 1;")},
		"no transaction":   {"1.0.0.sql": {Data: []byte("SELECT 1;\n")}},
		"two transactions": {"1.0.0.sql": {Data: []byte("BEGIN;\nSELECT 1;\nCOMMIT;\nBEGIN;\nSELECT 2;\nCOMMIT;\n")}},
		"after commit":     {"1.0.0.sql": {Data: []byte("BEGIN;\nSELECT 1;\nCOMMIT;\nSELECT 2;\n")}},
		"leading zero":     {"1.01.0.sql": script("SELECT 1;")},
	} {
		if _, err := migrate.Load(f); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

// Every script in docs/upgrade loads, and a fresh database (01-schema.sql)
// records them all as applied.
func TestRepositoryScripts(t *testing.T) {
	scripts, err := migrate.Load(os.DirFS("../../docs/upgrade"))
	if err != nil {
		t.Fatal(err)
	}

	schema, err := os.ReadFile("../../docker/provision/01-schema.sql")
	if err != nil {
		t.Fatal(err)
	}

	m := regexp.MustCompile(`(?s)INSERT INTO schema_migrations \(version\) VALUES(.*?);`).FindSubmatch(schema)
	if m == nil {
		t.Fatal("01-schema.sql doesn't fill schema_migrations")
	}

	var recorded []string
	for _, v := range regexp.MustCompile(`'([0-9.]+)'`).FindAllSubmatch(m[1], -1) {
		recorded = append(recorded, string(v[1]))
	}

	var want []string
	for _, s := range scripts {
		want = append(want, s.Version.String())
	}

	if !slices.Equal(recorded, want) {
		t.Fatalf("01-schema.sql records %v, docs/upgrade has %v", recorded, want)
	}
}

// testConn connects with a schema of its own first on the search path,
// dropped afterwards, so the tests' schema_migrations and app_state don't
// touch the database's.
func testConn(t *testing.T) *pgx.Conn {
	t.Helper()

	url := os.Getenv("SITNIS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SITNIS_TEST_DATABASE_URL not set")
	}

	ctx := t.Context()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}

	schema := fmt.Sprintf("migrate_test_%d", os.Getpid())
	if _, err := conn.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE; CREATE SCHEMA "+schema+"; SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, _ = conn.Exec(t.Context(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
		_ = conn.Close(t.Context())
	})

	return conn
}

func loadTest(t *testing.T, fsys fstest.MapFS) []migrate.Script {
	t.Helper()

	scripts, err := migrate.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}

	return scripts
}

func TestBaselineFromAppState(t *testing.T) {
	conn := testConn(t)
	ctx := t.Context()

	m := migrate.New(conn, loadTest(t, fstest.MapFS{
		"1.0.0.sql": script("CREATE TABLE a (id int);"),
		"1.1.0.sql": script("CREATE TABLE b (id int);"),
		"1.2.0.sql": script("CREATE TABLE c (id int);"),
	}))

	if _, err := m.AnnouncedVersion(ctx); err != migrate.ErrNoBaseline {
		t.Fatalf("without app_state: %v, want ErrNoBaseline", err)
	}

	if _, err := conn.Exec(ctx, `CREATE TABLE app_state (id boolean PRIMARY KEY DEFAULT true, announced_version text NOT NULL)`); err != nil {
		t.Fatal(err)
	}

	if _, err := m.AnnouncedVersion(ctx); err != migrate.ErrNoBaseline {
		t.Fatalf("empty app_state: %v, want ErrNoBaseline", err)
	}

	if _, err := conn.Exec(ctx, `INSERT INTO app_state (announced_version) VALUES ('1.1.3')`); err != nil {
		t.Fatal(err)
	}

	v, err := m.AnnouncedVersion(ctx)
	if err != nil || v.String() != "1.1.3" {
		t.Fatalf("AnnouncedVersion = %v, %v", v, err)
	}

	if done, err := m.Baseline(ctx, v); err != nil || !done {
		t.Fatalf("Baseline = %v, %v", done, err)
	}

	// A second baseline leaves the table alone.
	if done, err := m.Baseline(ctx, migrate.Version{9, 9, 9}); err != nil || done {
		t.Fatalf("second Baseline = %v, %v", done, err)
	}

	st, err := m.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if !st.Tracked || len(st.Applied) != 2 || len(st.Pending) != 1 || st.Pending[0].Version.String() != "1.2.0" {
		t.Fatalf("status = %+v", st)
	}
}

func TestUpAppliesOnceInOrder(t *testing.T) {
	conn := testConn(t)
	ctx := t.Context()

	scripts := fstest.MapFS{
		"1.0.0.sql":  script("CREATE TABLE log (n int);"),
		"1.0.10.sql": script("INSERT INTO log VALUES (10);"),
		"1.0.2.sql":  script("INSERT INTO log VALUES (2);"),
	}

	m := migrate.New(conn, loadTest(t, scripts))
	if _, err := m.Up(ctx, nil); err == nil {
		t.Fatal("Up without schema_migrations succeeded")
	}

	if _, err := m.Baseline(ctx, migrate.Version{0, 0, 1}); err != nil {
		t.Fatal(err)
	}

	applied, err := m.Up(ctx, nil)
	if err != nil || len(applied) != 3 {
		t.Fatalf("Up = %v, %v", applied, err)
	}

	// Nothing again.
	if applied, err := m.Up(ctx, nil); err != nil || len(applied) != 0 {
		t.Fatalf("second Up = %v, %v", applied, err)
	}

	// A new release's script only.
	scripts["1.1.0.sql"] = script("INSERT INTO log VALUES (110);")
	if applied, err := migrate.New(conn, loadTest(t, scripts)).Up(ctx, nil); err != nil || len(applied) != 1 {
		t.Fatalf("Up after a release = %v, %v", applied, err)
	}

	rows, err := conn.Query(ctx, `SELECT n FROM log`)
	if err != nil {
		t.Fatal(err)
	}

	got, err := pgx.CollectRows(rows, pgx.RowTo[int32])
	if err != nil || !slices.Equal(got, []int32{2, 10, 110}) {
		t.Fatalf("log = %v, %v; want 2, 10, 110", got, err)
	}
}

func TestFailedScriptLeavesNoRow(t *testing.T) {
	conn := testConn(t)
	ctx := t.Context()

	m := migrate.New(conn, loadTest(t, fstest.MapFS{
		"1.0.0.sql": script("CREATE TABLE ok (id int);"),
		"1.1.0.sql": script("CREATE TABLE half (id int);\nSELECT no_such_column FROM ok;"),
		"1.2.0.sql": script("CREATE TABLE never (id int);"),
	}))

	if _, err := m.Baseline(ctx, migrate.Version{0, 0, 1}); err != nil {
		t.Fatal(err)
	}

	applied, err := m.Up(ctx, nil)
	if err == nil || len(applied) != 1 {
		t.Fatalf("Up = %v, %v; want 1.0.0 applied, then an error", applied, err)
	}

	st, err := m.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(st.Applied) != 1 || len(st.Pending) != 2 {
		t.Fatalf("status = %+v", st)
	}

	var half, never bool
	if err := conn.QueryRow(ctx, `SELECT to_regclass('half') IS NOT NULL, to_regclass('never') IS NOT NULL`).Scan(&half, &never); err != nil {
		t.Fatal(err)
	}

	if half || never {
		t.Fatalf("tables of failed or later scripts exist: half %v, never %v", half, never)
	}

	// The connection is usable afterwards.
	if _, err := conn.Exec(ctx, `SELECT 1`); err != nil {
		t.Fatal(err)
	}
}
