package monthlyreports

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	repo "sitnis/pkg/repositories/monthlyreports"
	"sitnis/pkg/services/email"
)

// enqueuer records the mail queued.
type enqueuer struct {
	disabled bool
	err      error
	to       []models.User
	mail     []email.Mail
}

func (e *enqueuer) Enabled() bool { return !e.disabled }

func (e *enqueuer) Enqueue(_ context.Context, u models.User, m email.Mail) error {
	e.to = append(e.to, u)
	e.mail = append(e.mail, m)

	return e.err
}

func (e *enqueuer) Link(path string) string { return "https://sitnis.example" + path }

type usersByID map[pgtype.UUID]models.User

func (u usersByID) GetByID(_ context.Context, id pgtype.UUID) (models.User, error) {
	if x, ok := u[id]; ok {
		return x, nil
	}

	return models.User{}, errors.New("no such user")
}

func withMailer(f *fixture, e *enqueuer) {
	f.svc.d.Mailer = e
	f.svc.d.Users = usersByID{
		f.ana.UserID:  {ID: f.ana.UserID, Email: "ana@example.com", DisplayName: "Ana"},
		f.ivan.UserID: {ID: f.ivan.UserID, Email: "ivan@example.com", DisplayName: "Ivan"},
		f.tea.UserID:  {ID: f.tea.UserID, Email: "tea@example.com", DisplayName: "Tea"},
	}
}

func TestReportEmail(t *testing.T) {
	f := newFixture()
	e := &enqueuer{}
	withMailer(f, e)

	if _, err := f.svc.Generate(context.Background(), Options{}); err != nil {
		t.Fatal(err)
	}

	// Only Ana had a report.
	if len(e.mail) != 1 || e.to[0].ID != f.ana.UserID {
		t.Fatalf("mailed %+v", e.to)
	}

	m := e.mail[0]
	d, ok := m.Data.(*mailer.ReportData)
	if m.Kind != models.EmailReport || !ok {
		t.Fatalf("mail %+v", m)
	}

	if d.MonthName != "novembar 2026." || d.Month.Month() != 11 || d.Total != "100,00 RSD" ||
		d.Household != "Kuća" || d.InboxURL != "https://sitnis.example/inbox" || !d.Attached {
		t.Errorf("data %+v", d)
	}

	key := f.store.reports[0].StorageKey
	want := email.Attachment{StorageKey: key, Name: "sitnis-2026-11.pdf", ContentType: "application/pdf"}
	if m.Attachment == nil || *m.Attachment != want {
		t.Errorf("attachment %+v, want %+v", m.Attachment, want)
	}
}

func TestReportEmailOwn(t *testing.T) {
	f := newFixture()
	f.ana.Scope = models.ReportOwn
	f.store.users = []repo.Candidate{f.ana}
	e := &enqueuer{}
	withMailer(f, e)

	if _, err := f.svc.Generate(context.Background(), Options{}); err != nil {
		t.Fatal(err)
	}

	if len(e.mail) != 1 || e.mail[0].Data.(*mailer.ReportData).Household != "" {
		t.Fatalf("own report's mail %+v", e.mail)
	}
}

func TestReportEmailOff(t *testing.T) {
	// No Mailer: nothing to send, the report is made.
	f := newFixture()
	if sum, err := f.svc.Generate(context.Background(), Options{}); err != nil || sum.Made != 1 {
		t.Fatalf("without a mailer: %+v, %v", sum, err)
	}

	// Disabled: nothing queued.
	f = newFixture()
	e := &enqueuer{disabled: true}
	withMailer(f, e)
	if sum, err := f.svc.Generate(context.Background(), Options{}); err != nil || sum.Made != 1 || len(e.mail) != 0 {
		t.Fatalf("disabled: %+v, %v, %d mails", sum, err, len(e.mail))
	}

	// A failing queue doesn't fail the report.
	f = newFixture()
	e = &enqueuer{err: errors.New("database down")}
	withMailer(f, e)
	if sum, err := f.svc.Generate(context.Background(), Options{}); err != nil || sum.Made != 1 || sum.Failed != 0 || len(f.pusher.to) != 1 {
		t.Fatalf("enqueue failing: %+v, %v", sum, err)
	}
}
