package dataexport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	repo "sitnis/pkg/repositories/dataexports"
	"sitnis/pkg/services/email"
	"sitnis/pkg/storage"
)

// files is file storage in memory.
type files struct {
	mu      sync.Mutex
	m       map[string][]byte
	failPut bool
}

func (f *files) Put(_ context.Context, key string, r io.Reader, info storage.Info) error {
	if f.failPut {
		return errors.New("storage down")
	}

	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}

	if int64(len(b)) != info.Size {
		return errors.New("size mismatch")
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[key] = b

	return nil
}

func (f *files) Get(_ context.Context, key string) (io.ReadCloser, storage.Info, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	b, ok := f.m[key]
	if !ok {
		return nil, storage.Info{}, storage.ErrNotFound
	}

	return io.NopCloser(bytes.NewReader(b)), storage.Info{Size: int64(len(b))}, nil
}

func (f *files) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.m, key)

	return nil
}

// store keeps exports in memory, like the repository.
type store struct {
	mu      sync.Mutex
	exports []models.DataExport
	data    repo.Data
	purge   []string
	tooSoon bool
}

func (s *store) Request(_ context.Context, userID pgtype.UUID, _ time.Duration) (models.DataExport, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, e := range s.exports {
		if e.UserID == userID && e.Status == models.DataExportPending {
			return e, false, nil
		}
	}

	if s.tooSoon {
		return models.DataExport{}, false, repo.ErrTooSoon
	}

	e := models.DataExport{ID: models.NewID(), UserID: userID, Status: models.DataExportPending, RequestedAt: time.Now()}
	s.exports = append(s.exports, e)

	return e, true, nil
}

func (s *store) List(_ context.Context, userID pgtype.UUID) ([]models.DataExport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.exports), nil
}

func (s *store) Get(_ context.Context, userID, id pgtype.UUID) (models.DataExport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, e := range s.exports {
		if e.ID == id && e.UserID == userID {
			return e, nil
		}
	}

	return models.DataExport{}, repositories.ErrNotFound
}

func (s *store) Claim(ctx context.Context, ttl time.Duration, build func(context.Context, models.DataExport) (repo.Built, error)) (models.DataExport, bool, error) {
	s.mu.Lock()
	i := slices.IndexFunc(s.exports, func(e models.DataExport) bool { return e.Status == models.DataExportPending })
	if i < 0 {
		s.mu.Unlock()
		return models.DataExport{}, false, nil
	}
	e := s.exports[i]
	s.mu.Unlock()

	b, err := build(ctx, e)
	if err != nil {
		e.Status, e.Error = models.DataExportFailed, err.Error()
	} else {
		now := time.Now()
		e.Status, e.StorageKey, e.Size, e.ReadyAt, e.ExpiresAt = models.DataExportReady, b.StorageKey, b.Size, now, now.Add(ttl)
	}

	s.mu.Lock()
	s.exports[i] = e
	s.mu.Unlock()

	return e, true, nil
}

func (s *store) Purge(context.Context, time.Duration) ([]string, error) { return s.purge, nil }

func (s *store) Data(context.Context, pgtype.UUID) (repo.Data, error) { return s.data, nil }

type notifier struct{ ready []models.DataExport }

func (n *notifier) DataExportReady(_ context.Context, e models.DataExport) {
	n.ready = append(n.ready, e)
}

type mail struct {
	enabled bool
	sent    []email.Mail
}

func (m *mail) Enabled() bool { return m.enabled }
func (m *mail) Enqueue(_ context.Context, _ models.User, msg email.Mail) error {
	m.sent = append(m.sent, msg)
	return nil
}
func (m *mail) Link(path string) string { return "https://sitnis.example.com" + path }

type users struct{}

func (users) GetByID(_ context.Context, id pgtype.UUID) (models.User, error) {
	return models.User{ID: id, Email: "ana@example.com"}, nil
}

var me = models.NewID()

func sample() repo.Data {
	cat, group := models.NewID(), models.NewID()

	return repo.Data{
		Profile: repo.Profile{
			Email: "ana@example.com", DisplayName: "Ana", Currency: "RSD", ReportScope: "household",
			EmailPrefs: models.EmailPrefs{Security: true}, HouseholdName: "Domaćinstvo Ana", JoinedAt: time.Now(),
			TwoFactor: true, PhotoKey: "users/a/photo.jpg",
		},
		Expenses: []repo.Expense{
			{ID: models.NewID(), Role: repo.RoleOwner, OwnerName: "Ana", AddedByName: "Ana", Merchant: "Maxi",
				IssuedAt: time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC), Total: 125050, Currency: "RSD",
				Items: []repo.Item{{Name: "Mleko, 1l", Quantity: "1.500", Total: 22000, CategoryID: cat, GTIN: "08600000000001"}},
				Plan: &repo.Plan{Method: "cheques", Installments: []repo.Installment{
					{N: 1, DueOn: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Amount: 62525, ChequeNumber: "77"},
					{N: 2, DueOn: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), Amount: 62525, Uncashed: true},
				}}},
			{ID: models.NewID(), Role: repo.RoleAddedFor, OwnerName: "Ivan", AddedByName: "Ana", Merchant: "Idea",
				IssuedAt: time.Now(), Total: 500, Currency: "EUR", GroupID: group,
				InvoiceType: pgtype.Int2{Int16: 4, Valid: true}, PaymentMethods: []string{"card", "cash"}},
		},
		Categories:    []repo.Category{{ID: cat, Name: "Mleko", GroupID: group}},
		Groups:        []repo.Group{{ID: group, Name: "Hrana"}},
		Sessions:      []repo.Session{{ID: models.NewID(), ExpiresAt: time.Now(), UserAgent: "Firefox", IP: "192.0.2.1", DeviceID: models.NewID()}},
		Subscriptions: []repo.Subscription{{Endpoint: "https://fcm.googleapis.com/fcm/send/secret-path", CreatedAt: time.Now()}},
		Settings:      []repo.DeviceSettings{{DeviceID: models.NewID(), FontSize: 16, ColorMode: "dark", Accent: "teal", Theme: "grafit", MenuIcons: true, UpdatedAt: time.Now()}},
		Notifications: []repo.Notification{{Kind: "monthly_report", CreatedAt: time.Now(), ReportMonth: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}},
		Invites:       []repo.Invite{{Role: repo.InviteCreated, CreatedAt: time.Now(), UsedAt: time.Now()}},
		Reports:       []repo.Report{{Month: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Scope: "household", StorageKey: "reports/a/2026-11.pdf"}},
	}
}

func newService(st *store, fs *files, n *notifier, m *mail) *Service {
	return New(Deps{
		Store: st, Files: fs, Notifier: n, Mailer: m, Users: users{},
		Logger: slog.New(slog.DiscardHandler),
	})
}

// unzip reads every file of a ZIP.
func unzip(t *testing.T, b []byte) map[string][]byte {
	t.Helper()

	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}

	out := map[string][]byte{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}

		out[f.Name], _ = io.ReadAll(r)
		_ = r.Close()
	}

	return out
}

func TestBuildAndAnnounce(t *testing.T) {
	st := &store{data: sample()}
	fs := &files{m: map[string][]byte{"reports/a/2026-11.pdf": []byte("%PDF-report"), "users/a/photo.jpg": []byte("JPEG")}}
	n, m := &notifier{}, &mail{enabled: true}
	svc := newService(st, fs, n, m)

	e, err := svc.Request(t.Context(), me)
	if err != nil || e.Status != models.DataExportPending {
		t.Fatalf("Request = %+v, %v", e, err)
	}

	if again, err := svc.Request(t.Context(), me); err != nil || again.ID != e.ID {
		t.Fatalf("second Request = %+v, %v", again, err)
	}

	if !svc.BuildNext(t.Context()) {
		t.Fatal("nothing built")
	}

	if svc.BuildNext(t.Context()) {
		t.Fatal("built twice")
	}

	body, got, err := svc.Open(t.Context(), me, e.ID)
	if err != nil || got.Status != models.DataExportReady {
		t.Fatalf("Open = %+v, %v", got, err)
	}

	b, _ := io.ReadAll(body)
	_ = body.Close()

	if int64(len(b)) != got.Size || got.StorageKey != "exports/"+me.String()+"/"+e.ID.String()+".zip" {
		t.Fatalf("size %d vs %d, key %q", len(b), got.Size, got.StorageKey)
	}

	z := unzip(t, b)
	names := make([]string, 0, len(z))
	for k := range z {
		names = append(names, k)
	}
	slices.Sort(names)

	want := []string{
		FileReadme, FileCategories, FileExpenses, FilePhoto, DirReports + "2026-11.pdf", FileNotifications,
		FileInvites, FileProfile, FileSessions, FileItems, FileDevices, FileSubscriptions,
	}
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Fatalf("files %v, want %v", names, want)
	}

	if string(z[DirReports+"2026-11.pdf"]) != "%PDF-report" || string(z[FilePhoto]) != "JPEG" {
		t.Error("stored files not copied as they are")
	}

	if !strings.Contains(string(z[FileReadme]), "KOPIJA VAŠIH PODATAKA") || !strings.Contains(string(z[FileReadme]), "A COPY OF YOUR DATA") {
		t.Error("README is not in both languages")
	}

	var profile map[string]any
	if err := json.Unmarshal(z[FileProfile], &profile); err != nil || profile["email"] != "ana@example.com" ||
		profile["two_factor"] != true || profile["photo"] != FilePhoto || profile["household"].(map[string]any)["name"] != "Domaćinstvo Ana" {
		t.Fatalf("profile %s, %v", z[FileProfile], err)
	}

	var expenses []Expense
	if err := json.Unmarshal(z[FileExpenses], &expenses); err != nil || len(expenses) != 2 {
		t.Fatalf("expenses %s, %v", z[FileExpenses], err)
	}

	if x := expenses[0]; x.Role != "owner" || x.Total != 125050 || x.Currency != "RSD" || len(x.Items) != 1 ||
		x.Items[0].Quantity != "1.500" || x.Items[0].Category != "Mleko" || x.Items[0].Group != "Hrana" {
		t.Fatalf("own expense %+v", x)
	}

	if p := expenses[0].Plan; p == nil || p.Method != "cheques" || len(p.Installments) != 2 || p.Installments[0].DueOn != "2026-12-01" ||
		p.Installments[0].ChequeNumber != "77" || !p.Installments[1].Uncashed || expenses[1].Plan != nil {
		t.Fatalf("payment plan %+v", expenses[0].Plan)
	}

	if a, b := expenses[0], expenses[1]; a.InvoiceType != nil || a.PaymentMethods != nil ||
		b.InvoiceType == nil || *b.InvoiceType != 4 || !slices.Equal(b.PaymentMethods, []string{"card", "cash"}) {
		t.Fatalf("receipt fields %+v %+v", a, b)
	}

	if x := expenses[1]; x.Role != "added_for" || x.Owner != "Ivan" || x.AddedBy != "Ana" || x.Group != "Hrana" || x.Items == nil {
		t.Fatalf("added_for expense %+v", x)
	}

	rows, err := csv.NewReader(bytes.NewReader(z[FileItems])).ReadAll()
	if err != nil || len(rows) != 2 || rows[1][4] != "Mleko, 1l" || rows[1][6] != "22000" || rows[1][7] != "220.00" || rows[1][2] != "2026-11-03" ||
		rows[0][13] != "payment_plan" || rows[1][13] != "cheques" || rows[1][14] != "2" {
		t.Fatalf("stavke.csv %q, %v", rows, err)
	}

	var devices Devices
	if err := json.Unmarshal(z[FileDevices], &devices); err != nil || len(devices.Push) != 1 || devices.Push[0].Host != "fcm.googleapis.com" || len(devices.Settings) != 1 {
		t.Fatalf("devices %s, %v", z[FileDevices], err)
	}

	for name, data := range z {
		if strings.Contains(string(data), "secret-path") {
			t.Errorf("%s holds the push endpoint's path", name)
		}
	}

	var invites []Invite
	if err := json.Unmarshal(z[FileInvites], &invites); err != nil || len(invites) != 1 || !invites[0].Used {
		t.Fatalf("invites %s, %v", z[FileInvites], err)
	}

	// Announced in the inbox and by email.
	if len(n.ready) != 1 || n.ready[0].ID != e.ID {
		t.Fatalf("notified %+v", n.ready)
	}

	if len(m.sent) != 1 || m.sent[0].Kind != models.EmailDataExport {
		t.Fatalf("mail %+v", m.sent)
	}

	d := m.sent[0].Data.(*mailer.DataExportData)
	if d.FilesURL != "https://sitnis.example.com/files#podaci" || !strings.HasSuffix(d.Expires, ".") || d.Expires == "" {
		t.Fatalf("mail data %+v", d)
	}
}

func TestBuildFailure(t *testing.T) {
	st := &store{data: sample()}
	fs := &files{m: map[string][]byte{}, failPut: true}
	n, m := &notifier{}, &mail{enabled: true}
	svc := newService(st, fs, n, m)

	e, _ := svc.Request(t.Context(), me)
	if !svc.BuildNext(t.Context()) {
		t.Fatal("nothing claimed")
	}

	list, _ := svc.List(t.Context(), me)
	if len(list) != 1 || list[0].Status != models.DataExportFailed || !strings.Contains(list[0].Error, "storage down") {
		t.Fatalf("list %+v", list)
	}

	if len(n.ready) != 0 || len(m.sent) != 0 {
		t.Fatal("a failed export was announced")
	}

	if _, _, err := svc.Open(t.Context(), me, e.ID); !errors.Is(err, ErrNotReady) {
		t.Fatalf("Open failed: %v", err)
	}
}

func TestOpenAndRequestErrors(t *testing.T) {
	st := &store{data: sample()}
	fs := &files{m: map[string][]byte{}}
	svc := newService(st, fs, &notifier{}, &mail{})

	e, _ := svc.Request(t.Context(), me)
	if _, _, err := svc.Open(t.Context(), me, e.ID); !errors.Is(err, ErrNotReady) {
		t.Fatalf("Open pending: %v", err)
	}

	if _, _, err := svc.Open(t.Context(), models.NewID(), e.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open by another user: %v", err)
	}

	svc.BuildNext(t.Context())
	svc.now = func() time.Time { return time.Now().Add(models.DataExportTTL + time.Hour) }
	if _, _, err := svc.Open(t.Context(), me, e.ID); !errors.Is(err, ErrNotReady) {
		t.Fatalf("Open expired: %v", err)
	}

	st.tooSoon = true
	if _, err := svc.Request(t.Context(), me); !errors.Is(err, ErrTooSoon) {
		t.Fatalf("Request too soon: %v", err)
	}
}

// The worker builds what it is poked for, and purges expired files.
func TestWorker(t *testing.T) {
	st := &store{data: sample(), purge: []string{"exports/old.zip"}}
	fs := &files{m: map[string][]byte{"exports/old.zip": []byte("x")}}
	n := &notifier{}
	svc := newService(st, fs, n, &mail{})
	svc.Start()
	defer func() { _ = svc.Close() }()

	if _, err := svc.Request(t.Context(), me); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		list, _ := svc.List(t.Context(), me)
		if len(list) == 1 && list[0].Status == models.DataExportReady {
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("not built: %+v", list)
		}

		time.Sleep(10 * time.Millisecond)
	}

	fs.mu.Lock()
	_, old := fs.m["exports/old.zip"]
	fs.mu.Unlock()
	if old {
		t.Error("expired file not deleted")
	}

	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDecimal(t *testing.T) {
	for _, c := range []struct {
		minor    int64
		currency string
		want     string
	}{
		{125050, "RSD", "1250.50"}, {5, "EUR", "0.05"}, {-220, "RSD", "-2.20"}, {0, "RSD", "0.00"},
	} {
		if got := decimal(c.minor, c.currency); got != c.want {
			t.Errorf("decimal(%d, %s) = %q, want %q", c.minor, c.currency, got, c.want)
		}
	}
}
