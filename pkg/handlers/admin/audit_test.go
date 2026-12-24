package admin_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/handlers/admin"
	"sitnis/pkg/logfile"
	adminsvc "sitnis/pkg/services/admin"
)

// auditService answers Audit only, remembering the query.
type auditService struct {
	admin.Service
	got  adminsvc.AuditQuery
	page adminsvc.AuditPage
	err  error
}

func (s *auditService) Audit(_ context.Context, q adminsvc.AuditQuery) (adminsvc.AuditPage, error) {
	s.got = q
	return s.page, s.err
}

func get(t *testing.T, svc admin.Service, query string) *httptest.ResponseRecorder {
	t.Helper()

	r := sienna.New()
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/admin/audit", admin.Handlers{Svc: svc}.Audit())
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit"+query, nil))

	return rec
}

func TestAuditParams(t *testing.T) {
	for _, q := range []string{"?tokens=maybe", "?outcome=maybe", "?actor=ana", "?before=yesterday", "?limit=0", "?limit=201"} {
		if rec := get(t, &auditService{}, q); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d, want 422", q, rec.Code)
		}
	}

	svc := &auditService{}
	rec := get(t, svc, "?outcome=denied&action=+admin+&actor=01900000-0000-7000-8000-000000000001&q=x&limit=5"+
		"&before=2026-12-24T18:00:00Z")
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	if q := svc.got; q.Outcome != "denied" || q.Action != "admin" || !q.Actor.Valid || q.Text != "x" || q.Limit != 5 ||
		!q.Before.Equal(time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC)) {
		t.Errorf("query: %+v", q)
	}
}

func TestAuditBody(t *testing.T) {
	var ana pgtype.UUID
	ana.Scan("01900000-0000-7000-8000-000000000001")
	at := time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)

	svc := &auditService{page: adminsvc.AuditPage{More: true, Events: []adminsvc.AuditEvent{{
		Record: logfile.Record{Time: at, Message: "audit", Attrs: map[string]any{
			"action": "admin.users.sign_out", "outcome": "success", "status": float64(200),
			"ip": "127.0.0.1", "details": map[string]any{"sessions": float64(2)},
		}},
		Actor: adminsvc.Named{ID: ana, Email: "ana@example.org", Name: "Ana"},
	}}}}

	var body struct {
		Data struct {
			Enabled bool   `json:"enabled"`
			More    bool   `json:"more"`
			Before  string `json:"before"`
			Events  []map[string]any
		} `json:"data"`
	}
	if err := json.Unmarshal(get(t, svc, "").Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	d := body.Data
	if !d.Enabled || !d.More || d.Before != "2026-12-24T17:00:00Z" || len(d.Events) != 1 {
		t.Fatalf("page: %+v", d)
	}

	e := d.Events[0]
	if e["action"] != "admin.users.sign_out" || e["status"] != float64(200) || e["user"] != nil {
		t.Errorf("event: %v", e)
	}

	if a, _ := e["actor"].(map[string]any); a["name"] != "Ana" {
		t.Errorf("actor: %v", e["actor"])
	}

	if dt, _ := e["details"].(map[string]any); dt["sessions"] != float64(2) {
		t.Errorf("details: %v", e["details"])
	}

	// Without the file: an empty, disabled page, not an error.
	var off struct {
		Data struct {
			Enabled bool  `json:"enabled"`
			Events  []any `json:"events"`
		} `json:"data"`
	}
	rec := get(t, &auditService{err: adminsvc.ErrNoAudit}, "")
	json.Unmarshal(rec.Body.Bytes(), &off)
	if rec.Code != http.StatusOK || off.Data.Enabled || off.Data.Events == nil {
		t.Errorf("no file: %d %s", rec.Code, rec.Body)
	}
}
