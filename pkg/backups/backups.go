// Package backups reads the report of the server's backups that
// sitnisctl writes after each one (docker/prod/sitnisctl, write_report):
// for each borg repository, local and offsite, its archives as `borg
// list --json` gives them, the newest one's sizes from `borg info --json
// --last 1`, and how the last run went. The app can't read the backups
// themselves (the passphrase stays on the host); the report holds only
// names, times and sizes, for the admin page.
package backups

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"
)

// ErrNoReport means there is no report: sitnisctl hasn't written one yet,
// or backups aren't set up.
var ErrNoReport = errors.New("backups: no report")

// MaxSize is the largest report read. A year of daily archives in two
// repositories is about 150 KB.
const MaxSize = 4 << 20

// Outcomes of the last backup run in a repository.
const (
	OutcomeOK     = "ok"
	OutcomeFailed = "failed"
)

// StaleAfter is how old the newest archive may get: the daily backup
// runs at 03:30 (sitnisctl timers), give or take a missed night's slack.
const StaleAfter = 36 * time.Hour

// Problems a repository can have.
const (
	ProblemUnreadable = "unreadable" // borg couldn't list it
	ProblemFailed     = "failed"     // the last run failed here
	ProblemNone       = "none"       // it has no archives
	ProblemStale      = "stale"      // the newest is older than StaleAfter
)

// Problem is what's wrong with the repository at now; empty when
// nothing.
func (r Repository) Problem(now time.Time) string {
	switch {
	case !r.Readable:
		return ProblemUnreadable
	case r.Outcome == OutcomeFailed:
		return ProblemFailed
	case len(r.Archives) == 0:
		return ProblemNone
	case now.Sub(r.Archives[0].Start) > StaleAfter:
		return ProblemStale
	}

	return ""
}

// Report is the backups as of WrittenAt.
type Report struct {
	WrittenAt time.Time
	// KeepWithin is how long archives are kept (borg prune
	// --keep-within), e.g. 30d.
	KeepWithin   string
	Repositories []Repository
}

// Repository is one borg repository.
type Repository struct {
	// Name is local or offsite; the offsite one's address isn't reported.
	Name string
	// Outcome is how the run that wrote the report went here: OutcomeOK,
	// OutcomeFailed, or empty when it didn't back up (sitnisctl
	// backup-report).
	Outcome string
	// Readable is false when borg couldn't list the repository.
	Readable bool
	// Archives, newest first.
	Archives []Archive
	// Latest is the newest archive's details, when borg gave them.
	Latest *Latest
	// StoredSize is what the repository takes, compressed and
	// deduplicated, in bytes; 0 when unknown.
	StoredSize int64
	// TotalSize is what all its archives hold before compression and
	// deduplication, in bytes; 0 when unknown.
	TotalSize int64
}

// Archive is one backup.
type Archive struct {
	Name  string
	Start time.Time
}

// Latest is the newest archive's details.
type Latest struct {
	Name       string
	Start, End time.Time
	// Duration is how long it took.
	Duration time.Duration
	// OriginalSize is the database dump and stored files' size;
	// CompressedSize compressed; DeduplicatedSize what this archive alone
	// added to the repository.
	OriginalSize, CompressedSize, DeduplicatedSize int64
	Files                                          int64
}

// The report's JSON: sitnisctl's own fields around borg's output.
type rawReport struct {
	WrittenAt    string    `json:"written_at"`
	KeepWithin   string    `json:"keep_within"`
	Repositories []rawRepo `json:"repositories"`
}

type rawRepo struct {
	Name    string   `json:"name"`
	Outcome string   `json:"outcome"`
	List    *rawList `json:"list"`
	Info    *rawInfo `json:"info"`
}

type rawList struct {
	Archives []struct {
		Name  string `json:"name"`
		Start string `json:"start"`
		Time  string `json:"time"`
	} `json:"archives"`
}

type rawInfo struct {
	Archives []struct {
		Name     string  `json:"name"`
		Start    string  `json:"start"`
		End      string  `json:"end"`
		Duration float64 `json:"duration"`
		Stats    struct {
			OriginalSize     int64 `json:"original_size"`
			CompressedSize   int64 `json:"compressed_size"`
			DeduplicatedSize int64 `json:"deduplicated_size"`
			Files            int64 `json:"nfiles"`
		} `json:"stats"`
	} `json:"archives"`
	Cache struct {
		Stats struct {
			TotalSize   int64 `json:"total_size"`
			UniqueCSize int64 `json:"unique_csize"`
		} `json:"stats"`
	} `json:"cache"`
}

// Read reads the report at path. Borg gives times without a zone, in the
// host's; loc is that zone (the container's TZ, the same as the host's).
func Read(path string, loc *time.Location) (Report, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Report{}, ErrNoReport
	}

	if err != nil {
		return Report{}, fmt.Errorf("backups: %w", err)
	}
	defer f.Close()

	var raw rawReport

	dec := json.NewDecoder(&limited{f: f, n: MaxSize})
	if err := dec.Decode(&raw); err != nil {
		return Report{}, fmt.Errorf("backups: reading %s: %w", path, err)
	}

	return parse(raw, loc), nil
}

func parse(raw rawReport, loc *time.Location) Report {
	r := Report{WrittenAt: parseTime(raw.WrittenAt, time.UTC), KeepWithin: raw.KeepWithin}

	for _, rr := range raw.Repositories {
		repo := Repository{Name: rr.Name, Outcome: rr.Outcome, Readable: rr.List != nil}

		if rr.List != nil {
			for _, a := range rr.List.Archives {
				start := a.Start
				if start == "" {
					start = a.Time
				}

				repo.Archives = append(repo.Archives, Archive{Name: a.Name, Start: parseTime(start, loc)})
			}
		}

		// borg lists oldest first.
		slices.SortStableFunc(repo.Archives, func(a, b Archive) int { return b.Start.Compare(a.Start) })

		if rr.Info != nil {
			repo.StoredSize = rr.Info.Cache.Stats.UniqueCSize
			repo.TotalSize = rr.Info.Cache.Stats.TotalSize

			if n := len(rr.Info.Archives); n > 0 {
				a := rr.Info.Archives[n-1]
				repo.Latest = &Latest{
					Name: a.Name, Start: parseTime(a.Start, loc), End: parseTime(a.End, loc),
					Duration:         time.Duration(a.Duration * float64(time.Second)),
					OriginalSize:     a.Stats.OriginalSize,
					CompressedSize:   a.Stats.CompressedSize,
					DeduplicatedSize: a.Stats.DeduplicatedSize,
					Files:            a.Stats.Files,
				}
			}
		}

		r.Repositories = append(r.Repositories, repo)
	}

	return r
}

// parseTime reads a time as borg (2026-12-25T03:30:12.000000, the host's
// zone) or sitnisctl (RFC 3339) writes it; the zero time when it can't.
func parseTime(s string, loc *time.Location) time.Time {
	s = strings.TrimSpace(s)
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}

	if t, err := time.ParseInLocation("2006-01-02T15:04:05.999999999", s, loc); err == nil {
		return t
	}

	return time.Time{}
}

// limited reads at most n bytes and then fails, so a report that grew
// too large is an error rather than a cut-off one read as whole.
type limited struct {
	f interface{ Read([]byte) (int, error) }
	n int64
}

func (l *limited) Read(p []byte) (int, error) {
	if l.n <= 0 {
		return 0, fmt.Errorf("larger than %d bytes", MaxSize)
	}

	if int64(len(p)) > l.n {
		p = p[:l.n]
	}

	n, err := l.f.Read(p)
	l.n -= int64(n)

	return n, err
}
