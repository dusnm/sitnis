package logfile

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteRotateAndRead(t *testing.T) {
	dir := t.TempDir()
	w, err := Open(dir, Options{MaxBytes: 600, Keep: 2, MaxAge: time.Hour})
	if err != nil {
		t.Fatal(err)
	}

	clock := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	w.now = func() time.Time { clock = clock.Add(time.Second); return clock }

	log := slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug}))
	for i := range 30 {
		log.Info("tick", slog.Int("n", i))
	}
	log.Warn("mail not sent", slog.String("error", "550 mailbox unavailable"), slog.String("token", "abc"))
	log.LogAttrs(t.Context(), slog.LevelWarn, RequestMessage, slog.Int("status", 404))

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	names, _ := files(dir, App)
	if len(names) != 3 || names[0] != Current {
		t.Fatalf("files = %v; want the current one and 2 rotated", names)
	}

	for _, n := range names {
		if st, _ := os.Stat(filepath.Join(dir, n)); st.Size() > 600 {
			t.Fatalf("%s is %d bytes", n, st.Size())
		}
	}

	// Warnings, without the request log: the mail one only, its token
	// blanked.
	p, err := Read(dir, Query{Level: slog.LevelWarn, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}

	if len(p.Records) != 1 || p.Records[0].Message != "mail not sent" || p.Records[0].Attrs["token"] != Redacted ||
		p.Records[0].Attrs["error"] != "550 mailbox unavailable" || p.More {
		t.Fatalf("warnings = %+v", p)
	}

	if p, _ := Read(dir, Query{Level: slog.LevelWarn, Requests: true, Limit: 10}); len(p.Records) != 2 ||
		p.Records[0].Message != RequestMessage {
		t.Fatalf("with requests = %+v", p)
	}

	// Paging through everything that's left, newest first.
	var all []Record
	q := Query{Level: slog.LevelDebug, Limit: 4}
	for {
		p, err := Read(dir, q)
		if err != nil {
			t.Fatal(err)
		}

		all = append(all, p.Records...)
		if !p.More {
			break
		}

		q.Before = p.Records[len(p.Records)-1].Time
	}

	if len(all) < 5 {
		t.Fatalf("paged %d records", len(all))
	}

	for i := 1; i < len(all); i++ {
		if !all[i].Time.Before(all[i-1].Time) {
			t.Fatalf("record %d isn't older than the one before", i)
		}
	}

	if p, _ := Read(dir, Query{Text: "MAILBOX", Limit: 5}); len(p.Records) != 1 {
		t.Fatalf("text search = %+v", p)
	}
}

func TestPruneByAge(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "app-20250101T000000.000000000Z.jsonl")
	if err := os.WriteFile(old, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	past := time.Now().Add(-30 * 24 * time.Hour)
	os.Chtimes(old, past, past)

	w, err := Open(dir, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("an old file is kept: %v", err)
	}
}

func TestReadMissingDir(t *testing.T) {
	p, err := Read(filepath.Join(t.TempDir(), "none"), Query{Limit: 10})
	if err != nil || len(p.Records) != 0 {
		t.Fatalf("Read = %+v, %v", p, err)
	}
}

func TestRedactNested(t *testing.T) {
	r, ok := parse([]byte(`{"time":"2026-12-24T10:00:00Z","level":"INFO","msg":"x","smtp":{"password":"p","host":"h"}}`))
	if !ok {
		t.Fatal("not parsed")
	}

	g := r.Attrs["smtp"].(map[string]any)
	if g["password"] != Redacted || g["host"] != "h" {
		t.Fatalf("smtp = %v", g)
	}

	if _, ok := parse([]byte("not json")); ok {
		t.Fatal("parsed a non-record")
	}
}

// The app and audit logs share a directory but never each other's
// files, rotation or pruning.
func TestNamedLogs(t *testing.T) {
	dir := t.TempDir()

	app, err := Open(dir, Options{MaxBytes: 1 << 20, Keep: 5, MaxAge: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	// A tiny limit: every audit record rotates the one before away, and
	// only one rotated audit file is kept.
	aud, err := Open(dir, Options{Name: Audit, MaxBytes: 10, Keep: 1, MaxAge: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	defer aud.Close()

	slog.New(slog.NewJSONHandler(app, nil)).Info("started")
	al := slog.New(slog.NewJSONHandler(aud, nil))
	for _, action := range []string{"auth.login", "admin.users", "admin.users.sign_out"} {
		al.Info("audit", slog.String("action", action), slog.String("outcome", "success"))
	}

	if names, _ := files(dir, App); len(names) != 1 || names[0] != "app.jsonl" {
		t.Fatalf("app files: %v", names)
	}

	if names, _ := files(dir, Audit); len(names) != 2 || names[0] != "audit.jsonl" {
		t.Fatalf("audit files: %v (want the current one and one rotated)", names)
	}

	p, err := Read(dir, Query{Name: Audit, Level: slog.LevelDebug, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}

	if len(p.Records) != 2 || p.Records[0].Attrs["action"] != "admin.users.sign_out" {
		t.Fatalf("audit records: %+v", p.Records)
	}

	// Match narrows on the audit fields.
	p, _ = Read(dir, Query{Name: Audit, Level: slog.LevelDebug, Limit: 10, Match: func(r Record) bool {
		return r.Attrs["action"] == "admin.users"
	}})
	if len(p.Records) != 1 {
		t.Fatalf("matched: %+v", p.Records)
	}

	p, _ = Read(dir, Query{Level: slog.LevelDebug, Limit: 10})
	if len(p.Records) != 1 || p.Records[0].Message != "started" {
		t.Fatalf("app records: %+v", p.Records)
	}
}
