package admin

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/logfile"
)

// AuditQuery selects audit events.
type AuditQuery struct {
	// Outcome is "success", "denied" or "failure"; all when empty.
	Outcome string
	// Action, when set, is an action or its start: "admin" matches
	// admin.users and admin.jobs.run, "auth.login" only that one.
	Action string
	// Actor, when set, is the user the events are by or about (they
	// signed in, or an administrator signed them out).
	Actor pgtype.UUID
	// Tokens includes the refused tokens (TokenActions), left out
	// otherwise: an app sends its expired token before refreshing it, so
	// they are most of the log.
	Tokens bool
	// Text, when set, must appear (case ignored) in the event.
	Text   string
	Before time.Time
	Limit  int
}

// AuditEvent is an audit log record, with the users it mentions named.
type AuditEvent struct {
	logfile.Record
	// Actor is who acted; zero ID when no one was signed in.
	Actor Named
	// User is the user acted on (details.user, e.g. signed out by an
	// administrator); zero ID when none.
	User Named
}

// Named is a user's ID with their name and address; both empty when the
// user is gone.
type Named struct {
	ID          pgtype.UUID
	Email, Name string
}

// AuditPage is a page of the audit log, newest first.
type AuditPage struct {
	Events []AuditEvent
	More   bool
}

// TokenActions are what sienna records when a request's token is
// refused: two events for the same request.
var TokenActions = []string{"auth.invalid_credentials", "auth.unauthenticated"}

// actorPrefix starts a signed-in user's actor in sienna's audit events.
const actorPrefix = "user:"

// Audit reads the audit log; ErrNoAudit when the server doesn't write it.
func (s *Service) Audit(ctx context.Context, q AuditQuery) (AuditPage, error) {
	if s.d.AuditDir == "" {
		return AuditPage{}, ErrNoAudit
	}

	action := strings.ToLower(strings.TrimSpace(q.Action))
	actor, about := "", ""
	if q.Actor.Valid {
		about = q.Actor.String()
		actor = actorPrefix + about
	}

	p, err := logfile.Read(s.d.AuditDir, logfile.Query{
		Name: logfile.Audit, Level: slog.LevelDebug, Text: q.Text, Before: q.Before, Limit: q.Limit,
		Match: func(r logfile.Record) bool {
			a, _ := r.Attrs["action"].(string)
			o, _ := r.Attrs["outcome"].(string)
			by, _ := r.Attrs["actor"].(string)
			details, _ := r.Attrs["details"].(map[string]any)
			on, _ := details["user"].(string)

			return (q.Tokens || !slices.Contains(TokenActions, a)) &&
				(q.Outcome == "" || o == q.Outcome) &&
				(action == "" || a == action || strings.HasPrefix(a, action+".")) &&
				(actor == "" || by == actor || on == about)
		},
	})
	if err != nil {
		return AuditPage{}, err
	}

	out := AuditPage{Events: make([]AuditEvent, 0, len(p.Records)), More: p.More}
	var ids []pgtype.UUID
	seen := map[[16]byte]bool{}
	want := func(id pgtype.UUID) {
		if id.Valid && !seen[id.Bytes] {
			seen[id.Bytes] = true
			ids = append(ids, id)
		}
	}

	for _, r := range p.Records {
		by, _ := r.Attrs["actor"].(string)
		// sienna puts what a handler added (audit.Add) under "details".
		details, _ := r.Attrs["details"].(map[string]any)
		on, _ := details["user"].(string)
		e := AuditEvent{Record: r, Actor: Named{ID: uuidOf(strings.TrimPrefix(by, actorPrefix))}, User: Named{ID: uuidOf(on)}}
		if !strings.HasPrefix(by, actorPrefix) {
			e.Actor.ID = pgtype.UUID{}
		}

		want(e.Actor.ID)
		want(e.User.ID)
		out.Events = append(out.Events, e)
	}

	people, err := s.d.Store.People(ctx, ids)
	if err != nil {
		return AuditPage{}, err
	}

	byID := make(map[[16]byte]Named, len(people))
	for _, p := range people {
		byID[p.ID.Bytes] = Named{ID: p.ID, Email: p.Email, Name: p.DisplayName}
	}

	for i := range out.Events {
		e := &out.Events[i]
		if n, ok := byID[e.Actor.ID.Bytes]; ok && e.Actor.ID.Valid {
			e.Actor = n
		}

		if n, ok := byID[e.User.ID.Bytes]; ok && e.User.ID.Valid {
			e.User = n
		}
	}

	return out, nil
}

// uuidOf parses a UUID; an invalid one for anything else.
func uuidOf(s string) pgtype.UUID {
	var id pgtype.UUID
	if s == "" || id.Scan(s) != nil {
		return pgtype.UUID{}
	}

	return id
}
