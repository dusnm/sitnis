package notifications

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

// releaseStore remembers the announced version as the repository does.
type releaseStore struct {
	store
	announced string
	users     []pgtype.UUID
	calls     int
}

func (s *releaseStore) AnnounceRelease(_ context.Context, version string, newer func(string) bool) ([]pgtype.UUID, error) {
	s.calls++
	if s.announced == "" {
		s.announced = version
		return nil, nil
	}

	if !newer(s.announced) {
		return nil, nil
	}

	s.announced = version

	return s.users, nil
}

func TestReleaseVersion(t *testing.T) {
	ok := map[string]string{"1.0.0": "1.0.0", "v1.10.2": "1.10.2", "v0.0.21": "0.0.21"}
	for in, want := range ok {
		if v, valid := releaseVersion(in); !valid || v.String() != want {
			t.Errorf("%q: %v %v", in, v, valid)
		}
	}

	for _, in := range []string{"dev", "", "1.0", "1.0.0-rc1", "v1.0.0.1", "01.0.0", "1.-1.0", "a.b.c"} {
		if _, valid := releaseVersion(in); valid {
			t.Errorf("%q is a release", in)
		}
	}

	a, _ := releaseVersion("1.9.0")
	b, _ := releaseVersion("1.10.0")
	if !a.less(b) || b.less(a) || a.less(a) {
		t.Error("1.9.0 < 1.10.0")
	}
}

func TestAnnounceRelease(t *testing.T) {
	u := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	st := &releaseStore{users: []pgtype.UUID{u}}
	s := New(st, VAPID{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	// A development build is never announced, nor recorded.
	s.AnnounceRelease(ctx, "dev")
	if st.calls != 0 {
		t.Fatal("dev build announced")
	}

	// The first start only records its version.
	s.AnnounceRelease(ctx, "v1.0.0")
	if st.announced != "1.0.0" {
		t.Fatalf("first start: %q", st.announced)
	}

	s.AnnounceRelease(ctx, "v1.1.0")
	if st.announced != "1.1.0" {
		t.Fatalf("update: %q", st.announced)
	}

	// A restart or a rollback announces nothing.
	for _, v := range []string{"v1.1.0", "v1.0.0"} {
		s.AnnounceRelease(ctx, v)
		if st.announced != "1.1.0" {
			t.Fatalf("%s: %q", v, st.announced)
		}
	}
}

func TestReleaseMessage(t *testing.T) {
	m := ReleaseMessage("1.1.0")
	if m.URL != ReleaseURL || m.Title == "" || m.Tag == "" {
		t.Errorf("%+v", m)
	}
}
