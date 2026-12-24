package admin

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/dusnm/sienna/audit"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/logfile"
	adminrepo "sitnis/pkg/repositories/admin"
)

// people is a Store that only names users.
type people struct {
	Store
	known []adminrepo.Person
	asked []pgtype.UUID
}

func (p *people) People(_ context.Context, ids []pgtype.UUID) ([]adminrepo.Person, error) {
	p.asked = ids

	var out []adminrepo.Person
	for _, k := range p.known {
		for _, id := range ids {
			if k.ID == id {
				out = append(out, k)
			}
		}
	}

	return out, nil
}

func TestAudit(t *testing.T) {
	ana, nikola, gone := uuidOf("01900000-0000-7000-8000-000000000001"),
		uuidOf("01900000-0000-7000-8000-000000000004"), uuidOf("01900000-0000-7000-8000-000000000009")
	dir := t.TempDir()

	opts := logfile.DefaultOptions()
	opts.Name = logfile.Audit
	w, err := logfile.Open(dir, opts)
	if err != nil {
		t.Fatal(err)
	}

	// Events as the server writes them: through sienna's slog sink.
	sink := audit.NewSlogSink(slog.New(slog.NewJSONHandler(w, nil)))
	at := time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC)
	for i, e := range []audit.Event{
		{Action: "auth.unauthenticated", Outcome: audit.Denied, IP: "198.51.100.1"},
		{Action: "auth.login", Outcome: audit.Failure, Reason: "invalid credentials", IP: "203.0.113.9"},
		{Action: "admin.users", Outcome: audit.Success, Actor: "user:" + ana.String(), Status: 200},
		{Action: "admin.users.sign_out", Outcome: audit.Success, Actor: "user:" + ana.String(), Status: 200,
			Attrs: []slog.Attr{slog.String("user", nikola.String()), slog.Int64("sessions", 2)}},
		{Action: "admin.overview", Outcome: audit.Denied, Actor: "user:" + gone.String(), Status: 403},
	} {
		e.Time = at.Add(time.Duration(i) * time.Second)
		sink.Write(context.Background(), e)
	}
	w.Close()

	store := &people{known: []adminrepo.Person{
		{ID: ana, Email: "ana@example.org", DisplayName: "Ana"},
		{ID: nikola, Email: "nikola@example.org", DisplayName: "Nikola"},
	}}
	s := New(Deps{Store: store, AuditDir: dir})

	// Refused tokens are left out unless asked for.
	if p, _ := s.Audit(context.Background(), AuditQuery{Limit: 10, Tokens: true}); len(p.Events) != 5 {
		t.Fatalf("with tokens: %d events, want 5", len(p.Events))
	}

	p, err := s.Audit(context.Background(), AuditQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}

	if len(p.Events) != 4 || p.Events[0].Attrs["action"] != "admin.overview" {
		t.Fatalf("all, newest first: %+v", p.Events)
	}

	// Each user is looked up once; a deleted one keeps their ID only.
	if len(store.asked) != 3 {
		t.Errorf("asked for %d users, want 3", len(store.asked))
	}

	if e := p.Events[0]; e.Actor.ID != gone || e.Actor.Name != "" {
		t.Errorf("deleted actor: %+v", e.Actor)
	}

	if e := p.Events[1]; e.Actor.Name != "Ana" || e.User.Name != "Nikola" || e.User.Email != "nikola@example.org" {
		t.Errorf("sign-out names: actor %+v, user %+v", e.Actor, e.User)
	}

	if e := p.Events[3]; e.Actor.ID.Valid || e.Attrs["ip"] != "203.0.113.9" {
		t.Errorf("anonymous: %+v", e)
	}

	cases := []struct {
		name string
		q    AuditQuery
		want int
	}{
		{"an action and what's under it", AuditQuery{Action: "admin.users"}, 2},
		{"a part of a name doesn't match", AuditQuery{Action: "admin.user"}, 0},
		{"a group", AuditQuery{Action: "Admin"}, 3},
		{"outcome", AuditQuery{Outcome: "denied"}, 1},
		{"actor", AuditQuery{Actor: ana}, 2},
		{"the user acted on", AuditQuery{Actor: nikola}, 1},
		{"text", AuditQuery{Text: "203.0.113"}, 1},
	}
	for _, c := range cases {
		c.q.Limit = 10
		p, err := s.Audit(context.Background(), c.q)
		if err != nil || len(p.Events) != c.want {
			t.Errorf("%s: got %d events (%v), want %d", c.name, len(p.Events), err, c.want)
		}
	}

	// Paging: two at a time, then the rest from before the last.
	p, _ = s.Audit(context.Background(), AuditQuery{Limit: 2})
	if len(p.Events) != 2 || !p.More {
		t.Fatalf("first page: %d, more %v", len(p.Events), p.More)
	}

	p, _ = s.Audit(context.Background(), AuditQuery{Limit: 2, Before: p.Events[1].Time})
	if len(p.Events) != 2 || p.More || p.Events[1].Attrs["action"] != "auth.login" {
		t.Fatalf("second page: %+v, more %v", p.Events, p.More)
	}
}

func TestAuditWithoutFile(t *testing.T) {
	if _, err := New(Deps{}).Audit(context.Background(), AuditQuery{}); !errors.Is(err, ErrNoAudit) {
		t.Fatalf("got %v, want ErrNoAudit", err)
	}
}
