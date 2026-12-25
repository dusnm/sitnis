package backups

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A report as sitnisctl writes it, with borg 1.2's JSON: the local
// repository backed up, the offsite one failed and couldn't be read.
const sample = `{"written_at":"2026-12-25T02:31:40Z","keep_within":"30d","repositories":[{"name":"local","outcome":"ok","list":{
    "archives": [
        {"archive": "daily-2026-12-24T03-30-04", "barchive": "daily-2026-12-24T03-30-04", "id": "aa", "name": "daily-2026-12-24T03-30-04", "start": "2026-12-24T03:30:05.000000", "time": "2026-12-24T03:30:05.000000"},
        {"archive": "pre-upgrade-1.10.0-2026-12-24T22-18-00", "barchive": "x", "id": "bb", "name": "pre-upgrade-1.10.0-2026-12-24T22-18-00", "start": "2026-12-24T22:18:01.000000", "time": "2026-12-24T22:18:01.000000"},
        {"archive": "daily-2026-12-25T03-30-10", "barchive": "y", "id": "cc", "name": "daily-2026-12-25T03-30-10", "start": "2026-12-25T03:30:11.000000", "time": "2026-12-25T03:30:11.000000"}
    ],
    "encryption": {"mode": "repokey-blake2"},
    "repository": {"id": "r1", "last_modified": "2026-12-25T03:31:39.000000", "location": "/usr/local/docker/sitnis/backups/borg"}
},"info":{
    "archives": [
        {"name": "daily-2026-12-25T03-30-10", "id": "cc", "start": "2026-12-25T03:30:11.000000", "end": "2026-12-25T03:31:38.000000", "duration": 87.5,
         "stats": {"compressed_size": 41000000, "deduplicated_size": 2100000, "nfiles": 312, "original_size": 120000000}}
    ],
    "cache": {"path": "/root/.cache/borg/r1", "stats": {"total_chunks": 9000, "total_csize": 900000000, "total_size": 3600000000, "total_unique_chunks": 700, "unique_csize": 60000000, "unique_size": 150000000}},
    "encryption": {"mode": "repokey-blake2"},
    "repository": {"id": "r1", "last_modified": "2026-12-25T03:31:39.000000", "location": "/usr/local/docker/sitnis/backups/borg"}
}},{"name":"offsite","outcome":"failed","list":null,"info":null}]}
`

func TestRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(path, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}

	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		t.Skip("no time zone data:", err)
	}

	r, err := Read(path, loc)
	if err != nil {
		t.Fatal(err)
	}

	if want := time.Date(2026, 12, 25, 2, 31, 40, 0, time.UTC); !r.WrittenAt.Equal(want) || r.KeepWithin != "30d" {
		t.Errorf("written %v keep %q", r.WrittenAt, r.KeepWithin)
	}

	if len(r.Repositories) != 2 {
		t.Fatalf("repositories: %d", len(r.Repositories))
	}

	local := r.Repositories[0]
	if local.Name != "local" || local.Outcome != OutcomeOK || !local.Readable || len(local.Archives) != 3 {
		t.Fatalf("local: %+v", local)
	}

	// Newest first, in Belgrade's time (UTC+1 in December).
	if a := local.Archives[0]; a.Name != "daily-2026-12-25T03-30-10" || !a.Start.Equal(time.Date(2026, 12, 25, 2, 30, 11, 0, time.UTC)) {
		t.Errorf("newest: %+v", a)
	}

	if local.Archives[1].Name != "pre-upgrade-1.10.0-2026-12-24T22-18-00" {
		t.Errorf("second: %+v", local.Archives[1])
	}

	l := local.Latest
	if l == nil || l.Duration != 87500*time.Millisecond || l.OriginalSize != 120000000 || l.CompressedSize != 41000000 ||
		l.DeduplicatedSize != 2100000 || l.Files != 312 || !l.End.After(l.Start) {
		t.Errorf("latest: %+v", l)
	}

	if local.StoredSize != 60000000 || local.TotalSize != 3600000000 {
		t.Errorf("sizes: %d %d", local.StoredSize, local.TotalSize)
	}

	off := r.Repositories[1]
	if off.Name != "offsite" || off.Outcome != OutcomeFailed || off.Readable || off.Archives != nil || off.Latest != nil {
		t.Errorf("offsite: %+v", off)
	}
}

func TestReadMissing(t *testing.T) {
	if _, err := Read(filepath.Join(t.TempDir(), "report.json"), time.UTC); !errors.Is(err, ErrNoReport) {
		t.Fatalf("got %v, want ErrNoReport", err)
	}
}

func TestReadBroken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.json")
	// What a failed write would leave: cut off.
	if err := os.WriteFile(path, []byte(sample[:200]), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := Read(path, time.UTC); err == nil || errors.Is(err, ErrNoReport) {
		t.Fatalf("got %v, want a read error", err)
	}
}

func TestProblem(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	fresh := []Archive{{Name: "daily-x", Start: now.Add(-9 * time.Hour)}}
	old := []Archive{{Name: "daily-y", Start: now.Add(-40 * time.Hour)}}

	for _, c := range []struct {
		repo Repository
		want string
	}{
		{Repository{Readable: true, Outcome: OutcomeOK, Archives: fresh}, ""},
		{Repository{Readable: true, Archives: fresh}, ""},
		{Repository{Readable: false}, ProblemUnreadable},
		{Repository{Readable: true, Outcome: OutcomeFailed, Archives: fresh}, ProblemFailed},
		{Repository{Readable: true}, ProblemNone},
		{Repository{Readable: true, Outcome: OutcomeOK, Archives: old}, ProblemStale},
	} {
		if got := c.repo.Problem(now); got != c.want {
			t.Errorf("%+v: %q, want %q", c.repo, got, c.want)
		}
	}
}
