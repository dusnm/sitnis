package notifications

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// exportStore records data export notifications.
type exportStore struct {
	store
	added []pgtype.UUID
}

func (s *exportStore) AddDataExport(_ context.Context, _, exportID pgtype.UUID) error {
	s.added = append(s.added, exportID)
	return nil
}

func TestDataExportReady(t *testing.T) {
	p, a := browserKeys(t)
	sub := models.PushSubscription{ID: models.NewID(), Endpoint: "https://fcm.googleapis.com/fcm/send/x", P256DH: p, Auth: a}
	st := &exportStore{store: store{subs: []models.PushSubscription{sub}}}
	cl := &client{status: map[string]int{sub.Endpoint: 201}}
	svc := New(st, vapid(t), cl, slog.New(slog.DiscardHandler))

	e := models.DataExport{ID: models.NewID(), UserID: models.NewID(), ExpiresAt: time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)}
	svc.DataExportReady(context.Background(), e)

	if len(st.added) != 1 || st.added[0] != e.ID {
		t.Fatalf("added %v", st.added)
	}

	if len(cl.sent) != 1 {
		t.Fatalf("pushed %d", len(cl.sent))
	}

	m := DataExportMessage(e)
	want := Message{
		Title: "Vaši podaci su spremni", Body: "Preuzmite ih u Datotekama do 15. decembra 2026.",
		URL: "/files#podaci", Tag: "export-" + e.ID.String(),
	}
	if m != want {
		b, _ := json.Marshal(m)
		t.Fatalf("message %s", b)
	}
}

func TestLongDate(t *testing.T) {
	// Late on the 31st UTC is already the 1st in Belgrade.
	if got := LongDate(time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)); got != "1. januara 2027." {
		t.Fatalf("LongDate = %q", got)
	}
}
