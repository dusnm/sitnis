package households

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	"sitnis/pkg/services/email"
)

// enqueuer records the mail queued.
type enqueuer struct {
	disabled bool
	err      error
	to       []pgtype.UUID
	data     []*mailer.HouseholdData
}

func (e *enqueuer) Enabled() bool { return !e.disabled }

func (e *enqueuer) Enqueue(_ context.Context, u models.User, m email.Mail) error {
	if m.Kind != models.EmailHousehold {
		return errors.New("kind " + string(m.Kind))
	}

	e.to = append(e.to, u.ID)
	e.data = append(e.data, m.Data.(*mailer.HouseholdData))

	return e.err
}

func (e *enqueuer) Link(path string) string { return "https://sitnis.example" + path }

type usersByID struct{}

func (usersByID) GetByID(_ context.Context, id pgtype.UUID) (models.User, error) {
	return models.User{ID: id, Email: id.String() + "@example.com"}, nil
}

// memberStore is a household of members, joined by the last one.
type memberStore struct {
	fakeStore
	h models.Household
}

func (m *memberStore) Get(context.Context, pgtype.UUID) (models.Household, error) { return m.h, nil }

func (m *memberStore) Join(context.Context, pgtype.UUID, []byte) (pgtype.UUID, error) {
	return m.h.ID, m.joinErr
}

func TestHouseholdEmails(t *testing.T) {
	ana, ivan, tea := models.NewID(), models.NewID(), models.NewID()
	store := &memberStore{h: models.Household{ID: models.NewID(), Name: "Kuća", Members: []models.Member{
		{UserID: ana, DisplayName: "Ana"}, {UserID: ivan, DisplayName: "Ivan"}, {UserID: tea, DisplayName: "Tea"},
	}}}
	e := &enqueuer{}
	s := NewWithDeps(Deps{Store: store, Mailer: e, Users: usersByID{}})
	ctx := t.Context()

	// Tea joins: Ana and Ivan hear of it.
	if _, err := s.Join(ctx, models.Scope{UserID: tea}, "CODE"); err != nil {
		t.Fatal(err)
	}

	if len(e.to) != 2 || e.to[0] != ana || e.to[1] != ivan {
		t.Fatalf("join mailed %v, want Ana and Ivan", e.to)
	}

	want := mailer.HouseholdData{Event: mailer.HouseholdMemberJoined, Household: "Kuća", Member: "Tea", HouseholdURL: "https://sitnis.example/household"}
	for _, d := range e.data {
		if *d != want {
			t.Errorf("join data %+v", d)
		}
	}

	// Ana removes Ivan: only he hears of it.
	e.to, e.data = nil, nil
	if err := s.Remove(ctx, models.Scope{UserID: ana, HouseholdID: store.h.ID}, ivan); err != nil {
		t.Fatal(err)
	}

	if len(e.to) != 1 || e.to[0] != ivan || e.data[0].Event != mailer.HouseholdRemoved || e.data[0].Household != "Kuća" ||
		e.data[0].HouseholdURL != "https://sitnis.example/household" {
		t.Fatalf("remove mailed %v %+v", e.to, e.data)
	}

	// A failed join or removal mails nobody.
	e.to = nil
	store.joinErr, store.removeErr = errors.New("join"), errors.New("remove")
	_, joinErr := s.Join(ctx, models.Scope{UserID: tea}, "CODE")
	if removeErr := s.Remove(ctx, models.Scope{UserID: ana, HouseholdID: store.h.ID}, ivan); joinErr == nil || removeErr == nil || len(e.to) != 0 {
		t.Fatalf("failures mailed %v (%v, %v)", e.to, joinErr, removeErr)
	}

	// Failing mail doesn't fail the change; disabled mail sends none.
	store.joinErr, store.removeErr = nil, nil
	e.err = errors.New("queue down")
	if _, err := s.Join(ctx, models.Scope{UserID: tea}, "CODE"); err != nil {
		t.Fatalf("join with the queue down: %v", err)
	}

	if err := s.Remove(ctx, models.Scope{UserID: ana, HouseholdID: store.h.ID}, ivan); err != nil {
		t.Fatalf("remove with the queue down: %v", err)
	}

	e.to, e.err, e.disabled = nil, nil, true
	if _, err := s.Join(ctx, models.Scope{UserID: tea}, "CODE"); err != nil || len(e.to) != 0 {
		t.Fatalf("disabled: %v, mailed %v", err, e.to)
	}

	// Without a Mailer, as New makes it.
	if _, err := New(store).Join(ctx, models.Scope{UserID: tea}, "CODE"); err != nil {
		t.Fatal(err)
	}
}
