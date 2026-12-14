package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// chequeStore records cheque reminders, adding them unless off.
type chequeStore struct {
	store
	off   bool
	err   error
	added []models.Obligation
}

func (s *chequeStore) AddChequeDue(_ context.Context, c models.Obligation) (pgtype.UUID, bool, error) {
	if s.err != nil || s.off {
		return pgtype.UUID{}, false, s.err
	}

	s.added = append(s.added, c)

	return c.OwnerID, true, nil
}

func cheque() models.Obligation {
	return models.Obligation{
		ExpenseID: models.NewID(), OwnerID: models.NewID(), Merchant: "Tehnomanija", Currency: "RSD", Method: "cheques",
		N: 3, Count: 12, DueOn: time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), Amount: 500000, Fee: 5000,
	}
}

func TestChequeDue(t *testing.T) {
	p, a := browserKeys(t)
	sub := models.PushSubscription{ID: models.NewID(), Endpoint: "https://fcm.googleapis.com/fcm/send/x", P256DH: p, Auth: a}
	st := &chequeStore{store: store{subs: []models.PushSubscription{sub}}}
	cl := &client{status: map[string]int{sub.Endpoint: 201}}
	svc := New(st, vapid(t), cl, slog.New(slog.DiscardHandler))

	c := cheque()
	told, err := svc.ChequeDue(context.Background(), c)
	if err != nil || !told {
		t.Fatalf("ChequeDue = %v, %v", told, err)
	}

	if len(st.added) != 1 || st.added[0] != c {
		t.Fatalf("added %v", st.added)
	}

	if len(cl.sent) != 1 {
		t.Fatalf("pushed %d", len(cl.sent))
	}

	m := ChequeMessage(c)
	want := Message{
		Title: "Sutra se može unovčiti ček", Body: "Tehnomanija: ček 3 od 12, 5.050,00 RSD",
		URL: "/expenses/" + c.ExpenseID.String(), Tag: "cheque-" + c.ExpenseID.String() + "-3",
	}
	if m != want {
		b, _ := json.Marshal(m)
		t.Fatalf("message %s", b)
	}

	c.Merchant = ""
	if m := ChequeMessage(c); m.Body != "ček 3 od 12, 5.050,00 RSD" {
		t.Errorf("without a merchant %q", m.Body)
	}
}

func TestChequeDueNotWanted(t *testing.T) {
	p, a := browserKeys(t)
	sub := models.PushSubscription{ID: models.NewID(), Endpoint: "https://fcm.googleapis.com/fcm/send/x", P256DH: p, Auth: a}
	st := &chequeStore{store: store{subs: []models.PushSubscription{sub}}, off: true}
	cl := &client{status: map[string]int{sub.Endpoint: 201}}
	svc := New(st, vapid(t), cl, slog.New(slog.DiscardHandler))

	told, err := svc.ChequeDue(context.Background(), cheque())
	if err != nil || told {
		t.Fatalf("ChequeDue = %v, %v", told, err)
	}

	if len(cl.sent) != 0 {
		t.Fatalf("pushed %d without a notification", len(cl.sent))
	}

	st.off, st.err = false, errors.New("db down")
	if told, err := svc.ChequeDue(context.Background(), cheque()); err == nil || told {
		t.Fatalf("on error ChequeDue = %v, %v", told, err)
	}

	if len(cl.sent) != 0 {
		t.Fatalf("pushed %d after an error", len(cl.sent))
	}
}
