package email

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/storage"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	emailrepo "sitnis/pkg/repositories/email"
)

// memFiles is file storage in memory: key to contents.
type memFiles map[string]string

func (m memFiles) Put(context.Context, string, io.Reader, storage.Info) error { return nil }

func (m memFiles) Get(_ context.Context, key string) (io.ReadCloser, storage.Info, error) {
	data, ok := m[key]
	if !ok {
		return nil, storage.Info{}, storage.ErrNotFound
	}

	return io.NopCloser(strings.NewReader(data)), storage.Info{Size: int64(len(data))}, nil
}

func (m memFiles) Delete(context.Context, string) error { return nil }

// fakeStore is an in-memory outbox.
type fakeStore struct {
	mu     sync.Mutex
	rows   []emailrepo.Queued
	tokens map[pgtype.UUID]string
	usable map[pgtype.UUID]bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{tokens: map[pgtype.UUID]string{}, usable: map[pgtype.UUID]bool{}}
}

func (f *fakeStore) Insert(_ context.Context, q emailrepo.Queued) (pgtype.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	q.ID = models.NewID()
	q.CreatedAt = time.Now() // the column's default
	f.rows = append(f.rows, q)

	return q.ID, nil
}

func (f *fakeStore) EnsureUnsubscribeToken(_ context.Context, userID pgtype.UUID, candidate string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if t, ok := f.tokens[userID]; ok {
		return t, nil
	}

	f.tokens[userID] = candidate

	return candidate, nil
}

func (f *fakeStore) Claim(_ context.Context, now time.Time, lease time.Duration, limit int) ([]emailrepo.Queued, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var out []emailrepo.Queued
	for i := range f.rows {
		q := &f.rows[i]
		if len(out) < limit && q.SentAt.IsZero() && q.FailedAt.IsZero() && !q.NextAttemptAt.After(now) {
			q.NextAttemptAt = now.Add(lease)
			out = append(out, *q)
		}
	}

	return out, nil
}

func (f *fakeStore) update(id pgtype.UUID, fn func(q *emailrepo.Queued)) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	for i := range f.rows {
		if f.rows[i].ID == id {
			fn(&f.rows[i])
			return nil
		}
	}

	return errors.New("no such row")
}

func (f *fakeStore) Release(_ context.Context, ids []pgtype.UUID, now time.Time) error {
	for _, id := range ids {
		_ = f.update(id, func(q *emailrepo.Queued) { q.NextAttemptAt = now })
	}

	return nil
}

func (f *fakeStore) TokenUsable(_ context.Context, id pgtype.UUID, _ time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.usable[id], nil
}

func (f *fakeStore) MarkSent(_ context.Context, id pgtype.UUID, at time.Time) error {
	return f.update(id, func(q *emailrepo.Queued) { q.SentAt, q.Text, q.HTML = at, "", "" })
}

func (f *fakeStore) MarkRetry(_ context.Context, id pgtype.UUID, attempts int, next time.Time, lastErr string) error {
	return f.update(id, func(q *emailrepo.Queued) { q.Attempts, q.NextAttemptAt, q.LastError = attempts, next, lastErr })
}

func (f *fakeStore) MarkFailed(_ context.Context, id pgtype.UUID, attempts int, at time.Time, lastErr string) error {
	return f.update(id, func(q *emailrepo.Queued) {
		q.Attempts, q.FailedAt, q.LastError, q.Text, q.HTML = attempts, at, lastErr, "", ""
	})
}

func (f *fakeStore) Purge(context.Context, time.Time) (int64, int64, error) { return 0, 0, nil }

func (f *fakeStore) all() []emailrepo.Queued {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.rows)
}

// fakeRenderer renders the Common it was given into the bodies, so tests
// can check it.
type fakeRenderer struct{}

func (fakeRenderer) Render(kind models.EmailKind, data mailer.Data) (mailer.Rendered, error) {
	c := data.Base()
	body := fmt.Sprintf("site=%s unsub=%s settings=%s", c.SiteURL, c.UnsubscribeURL, c.SettingsURL)

	return mailer.Rendered{Subject: "subject " + string(kind), Text: body, HTML: "<p>" + body + "</p>"}, nil
}

// fakeBuild "builds" a message as its recipient, subject and attachment
// names, enough for tests to recognise.
func fakeBuild(m mailer.Message) ([]byte, error) {
	var names []string
	for _, a := range m.Attachments {
		names = append(names, a.Name+":"+string(a.Data))
	}

	return fmt.Appendf(nil, "to=%s subject=%s attachments=%s unsub=%s",
		m.To.Address, m.Subject, strings.Join(names, ","), m.UnsubscribeURL), nil
}

// fakeSender records sent messages; fail, when set, decides each send's
// error.
type fakeSender struct {
	mu   sync.Mutex
	sent []string
	fail func(to string) error
}

func (f *fakeSender) Send(_ context.Context, _, to string, raw []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.fail != nil {
		if err := f.fail(to); err != nil {
			return err
		}
	}

	f.sent = append(f.sent, string(raw))

	return nil
}

func (f *fakeSender) messages() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.sent)
}

func testService(t *testing.T, store Store, sender mailer.Sender) *Service {
	t.Helper()

	site, _ := url.Parse("https://sitnis.example/")

	return New(Deps{
		Store: store, Renderer: fakeRenderer{}, Build: fakeBuild, Sender: sender,
		From: mailer.Address{Address: "sitnis@sitnis.example", Name: "Sitniš"}, PublicURL: site,
	})
}

func verifiedUser() models.User {
	return models.User{
		ID: models.NewID(), Email: "ana@example.com", DisplayName: "Ana",
		EmailVerifiedAt: time.Now(), EmailPrefs: models.AllEmailPrefs(),
	}
}

func TestEnqueueDisabled(t *testing.T) {
	store := newFakeStore()
	s := New(Deps{Store: store, Renderer: fakeRenderer{}})

	if s.Enabled() {
		t.Fatal("enabled without a public URL")
	}

	err := s.Enqueue(t.Context(), verifiedUser(), Mail{Kind: models.EmailVerify, Data: &mailer.VerifyData{}})
	if !errors.Is(err, ErrDisabled) {
		t.Fatalf("Enqueue = %v, want ErrDisabled", err)
	}

	if s.Link("/inbox") != "/inbox" {
		t.Fatalf("Link = %q", s.Link("/inbox"))
	}
}

func TestEnqueueFillsCommon(t *testing.T) {
	store := newFakeStore()
	s := testService(t, store, &fakeSender{})
	u := verifiedUser()

	if got := s.Link("/inbox?x=1"); got != "https://sitnis.example/inbox?x=1" {
		t.Fatalf("Link = %q", got)
	}

	data := &mailer.ReportData{}
	att := &Attachment{StorageKey: "reports/x.pdf", Name: "sitnis-2026-11.pdf", ContentType: "application/pdf"}
	if err := s.Enqueue(t.Context(), u, Mail{Kind: models.EmailReport, Data: data, Attachment: att}); err != nil {
		t.Fatal(err)
	}

	token := store.tokens[u.ID]
	if len(token) != 43 { // 32 bytes, base64url without padding
		t.Fatalf("token %q", token)
	}

	want := mailer.Common{
		SiteURL:        "https://sitnis.example",
		UnsubscribeURL: "https://sitnis.example/email/unsubscribe/" + token,
		SettingsURL:    "https://sitnis.example/settings#obavestenja",
	}
	if data.Common != want {
		t.Fatalf("Common = %+v\nwant %+v", data.Common, want)
	}

	rows := store.all()
	if len(rows) != 1 {
		t.Fatalf("%d rows", len(rows))
	}

	q := rows[0]
	if q.To != u.Email || q.UserID != u.ID || q.Kind != models.EmailReport || q.Subject != "subject report" ||
		!strings.Contains(q.Text, want.UnsubscribeURL) || q.UnsubscribeURL != want.UnsubscribeURL ||
		q.AttachmentKey != att.StorageKey || q.AttachmentName != att.Name {
		t.Fatalf("queued %+v", q)
	}

	// The token is made once.
	if err := s.Enqueue(t.Context(), u, Mail{Kind: models.EmailSecurity, Data: &mailer.SecurityData{}}); err != nil {
		t.Fatal(err)
	}

	if rows := store.all(); rows[1].UnsubscribeURL != want.UnsubscribeURL {
		t.Fatalf("second mail's link %q", rows[1].UnsubscribeURL)
	}

	select {
	case <-s.poke:
	default:
		t.Fatal("worker not poked")
	}
}

func TestEnqueueTo(t *testing.T) {
	store := newFakeStore()
	s := testService(t, store, &fakeSender{})
	tokenID := models.NewID()

	err := s.Enqueue(t.Context(), verifiedUser(), Mail{
		Kind: models.EmailChangeConfirm, Data: &mailer.ChangeConfirmData{}, To: "new@example.com", TokenID: tokenID,
	})
	if err != nil {
		t.Fatal(err)
	}

	if q := store.all()[0]; q.To != "new@example.com" || q.TokenID != tokenID {
		t.Fatalf("queued %+v", q)
	}
}

func TestEnqueuePreferences(t *testing.T) {
	data := func(k models.EmailKind) mailer.Data {
		switch k {
		case models.EmailVerify:
			return &mailer.VerifyData{}
		case models.EmailReset:
			return &mailer.ResetData{}
		case models.EmailChangeConfirm:
			return &mailer.ChangeConfirmData{}
		case models.EmailChangeNotice:
			return &mailer.ChangeNoticeData{}
		case models.EmailPasswordChanged:
			return &mailer.PasswordChangedData{}
		case models.EmailReport:
			return &mailer.ReportData{}
		case models.EmailSecurity:
			return &mailer.SecurityData{}
		case models.EmailAccountDeleted:
			return &mailer.AccountDeletedData{}
		case models.EmailDataExport:
			return &mailer.DataExportData{}
		}

		return &mailer.HouseholdData{}
	}

	unsubscribed := verifiedUser()
	unsubscribed.EmailPrefs = models.EmailPrefs{}

	unverified := verifiedUser()
	unverified.EmailVerifiedAt = time.Time{}

	onlyReports := verifiedUser()
	onlyReports.EmailPrefs = models.EmailPrefs{Reports: true}

	cases := []struct {
		name string
		user models.User
		// sent are the kinds queued; the rest must be skipped.
		sent []models.EmailKind
	}{
		{"verified, all on", verifiedUser(), models.EmailKinds},
		{"unsubscribed", unsubscribed, []models.EmailKind{
			models.EmailVerify, models.EmailReset, models.EmailChangeConfirm, models.EmailChangeNotice,
			models.EmailPasswordChanged, models.EmailAccountDeleted, models.EmailDataExport,
		}},
		{"unverified", unverified, []models.EmailKind{
			models.EmailVerify, models.EmailReset, models.EmailChangeConfirm, models.EmailChangeNotice,
			models.EmailPasswordChanged, models.EmailAccountDeleted, models.EmailDataExport,
		}},
		{"only reports", onlyReports, []models.EmailKind{
			models.EmailVerify, models.EmailReset, models.EmailChangeConfirm, models.EmailChangeNotice,
			models.EmailPasswordChanged, models.EmailReport, models.EmailAccountDeleted, models.EmailDataExport,
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newFakeStore()
			s := testService(t, store, &fakeSender{})

			for _, k := range models.EmailKinds {
				if err := s.Enqueue(t.Context(), tc.user, Mail{Kind: k, Data: data(k)}); err != nil {
					t.Fatalf("%s: %v", k, err)
				}
			}

			var got []models.EmailKind
			for _, q := range store.all() {
				got = append(got, q.Kind)
			}

			if !slices.Equal(got, tc.sent) {
				t.Fatalf("queued %v, want %v", got, tc.sent)
			}
		})
	}
}

// fastConfig retries without waiting for long.
func fastConfig() WorkerConfig {
	cfg := DefaultWorkerConfig()
	cfg.Backoff = []time.Duration{time.Minute, time.Hour}
	cfg.SendTimeout = 5 * time.Second

	return cfg
}

func TestWorkerFake(t *testing.T) {
	store := newFakeStore()
	sender := &fakeSender{}
	s := testService(t, store, sender)
	now := time.Now()
	s.d.Now = func() time.Time { return now }
	w := NewWorker(s, fastConfig(), nil)
	u := verifiedUser()

	files := memFiles{"reports/ok.pdf": "PDF"}
	s.d.Files = files

	expired := models.NewID()
	live := models.NewID()
	store.usable[live] = true

	enqueue := func(m Mail) {
		t.Helper()
		if err := s.Enqueue(t.Context(), u, m); err != nil {
			t.Fatal(err)
		}
	}

	enqueue(Mail{Kind: models.EmailReport, Data: &mailer.ReportData{},
		Attachment: &Attachment{StorageKey: "reports/ok.pdf", Name: "a.pdf"}})
	enqueue(Mail{Kind: models.EmailReport, Data: &mailer.ReportData{},
		Attachment: &Attachment{StorageKey: "reports/missing.pdf", Name: "b.pdf"}})
	enqueue(Mail{Kind: models.EmailVerify, Data: &mailer.VerifyData{}, TokenID: expired})
	enqueue(Mail{Kind: models.EmailReset, Data: &mailer.ResetData{}, TokenID: live})

	w.RunOnce()

	sent := sender.messages()
	if len(sent) != 3 || !strings.Contains(sent[0], "attachments=a.pdf:PDF") ||
		!strings.Contains(sent[1], "attachments= ") || !strings.Contains(sent[2], "subject=subject reset") {
		t.Fatalf("sent %q", sent)
	}

	if !strings.Contains(sent[0], "unsub=https://sitnis.example/email/unsubscribe/") {
		t.Fatalf("no List-Unsubscribe link: %q", sent[0])
	}

	rows := store.all()
	if rows[2].FailedAt.IsZero() || rows[2].LastError != "link expired" || rows[2].Text != "" {
		t.Fatalf("expired link's mail %+v", rows[2])
	}

	for _, i := range []int{0, 1, 3} {
		if rows[i].SentAt.IsZero() || rows[i].Text != "" || rows[i].HTML != "" {
			t.Fatalf("row %d %+v", i, rows[i])
		}
	}
}

func TestWorkerRetries(t *testing.T) {
	store := newFakeStore()
	sender := &fakeSender{}
	s := testService(t, store, sender)
	now := time.Now()
	s.d.Now = func() time.Time { return now }
	w := NewWorker(s, fastConfig(), nil)

	temporary := errors.New("421 try later")
	sender.fail = func(to string) error {
		if to == "gone@example.com" {
			return fmt.Errorf("550 no such user: %w", mailer.ErrPermanent)
		}

		return temporary
	}

	u := verifiedUser()
	for _, to := range []string{"later@example.com", "gone@example.com"} {
		if err := s.Enqueue(t.Context(), u, Mail{Kind: models.EmailReset, Data: &mailer.ResetData{}, To: to}); err != nil {
			t.Fatal(err)
		}
	}

	w.RunOnce()

	rows := store.all()
	if rows[0].Attempts != 1 || !rows[0].NextAttemptAt.Equal(now.Add(time.Minute)) || !rows[0].FailedAt.IsZero() {
		t.Fatalf("temporary failure %+v", rows[0])
	}

	if rows[1].Attempts != 1 || rows[1].FailedAt.IsZero() || !strings.Contains(rows[1].LastError, "550") {
		t.Fatalf("permanent failure %+v", rows[1])
	}

	// Not due yet: nothing tried.
	w.RunOnce()
	if rows := store.all(); rows[0].Attempts != 1 {
		t.Fatalf("tried before due: %+v", rows[0])
	}

	now = now.Add(time.Minute)
	w.RunOnce()
	if rows := store.all(); rows[0].Attempts != 2 || !rows[0].NextAttemptAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("second attempt %+v", rows[0])
	}

	// Past the last backoff it gives up.
	now = now.Add(time.Hour)
	w.RunOnce()
	if rows := store.all(); rows[0].Attempts != 3 || rows[0].FailedAt.IsZero() || rows[0].Text != "" {
		t.Fatalf("third attempt %+v", rows[0])
	}

	// Mail given up on stays so, even once the server works again.
	sender.fail = nil
	now = now.Add(24 * time.Hour)
	w.RunOnce()
	if len(sender.messages()) != 0 {
		t.Fatal("given-up mail sent")
	}
}

func TestWorkerIdempotency(t *testing.T) {
	store := newFakeStore()
	sender := &fakeSender{}
	s := testService(t, store, sender)
	now := time.Now().Add(time.Hour)
	s.d.Now = func() time.Time { return now }

	var built []mailer.Message
	s.d.Build = func(m mailer.Message) ([]byte, error) {
		built = append(built, m)
		return mailer.Build(m)
	}

	failures := 1
	sender.fail = func(string) error {
		if failures > 0 {
			failures--
			return errors.New("421 try later")
		}

		return nil
	}

	w := NewWorker(s, fastConfig(), nil)
	if err := s.Enqueue(t.Context(), verifiedUser(), Mail{Kind: models.EmailReset, Data: &mailer.ResetData{}}); err != nil {
		t.Fatal(err)
	}

	w.RunOnce()
	now = now.Add(time.Minute)
	w.RunOnce()

	if len(built) != 2 {
		t.Fatalf("built %d times, want 2", len(built))
	}

	q := store.all()[0]
	first, retry := built[0], built[1]
	if want := "reset/" + q.ID.String(); first.IdempotencyKey != want {
		t.Errorf("key %q, want %q", first.IdempotencyKey, want)
	}

	if first.ID != q.ID.String() || !first.Date.Equal(q.CreatedAt) {
		t.Errorf("ID %q, date %v; want the row's %v, %v", first.ID, first.Date, q.ID, q.CreatedAt)
	}

	if retry.IdempotencyKey != first.IdempotencyKey || retry.ID != first.ID || !retry.Date.Equal(first.Date) {
		t.Errorf("the retry differs: %+v", retry)
	}

	sent := sender.messages()
	if len(sent) != 1 || !strings.Contains(sent[0], "Resend-Idempotency-Key: "+first.IdempotencyKey+"\r\n") ||
		!strings.Contains(sent[0], "Message-ID: <"+first.ID+"@sitnis.example>\r\n") {
		t.Fatalf("sent %q", sent)
	}
}

func TestWorkerStartClose(t *testing.T) {
	store := newFakeStore()
	sender := &fakeSender{}
	s := testService(t, store, sender)
	cfg := fastConfig()
	cfg.Interval = time.Hour // only the poke can wake it
	w := NewWorker(s, cfg, nil)

	w.Start()
	w.Start()

	if err := s.Enqueue(t.Context(), verifiedUser(), Mail{Kind: models.EmailVerify, Data: &mailer.VerifyData{}}); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for len(sender.messages()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("poked mail not sent")
		}

		time.Sleep(10 * time.Millisecond)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	w.Start() // after Close: nothing
}

func TestSendNow(t *testing.T) {
	sender := &fakeSender{}
	s := testService(t, newFakeStore(), sender)

	if err := s.SendNow(t.Context(), mailer.Address{Address: "x@example.com"}, mailer.Rendered{Subject: "Test"}); err != nil {
		t.Fatal(err)
	}

	if m := sender.messages(); len(m) != 1 || !strings.Contains(m[0], "to=x@example.com subject=Test") {
		t.Fatalf("sent %q", m)
	}

	// The footer's unsubscribe link becomes the List-Unsubscribe header.
	unsub := "https://sitnis.example/email/unsubscribe/tok"
	s.d.Build = mailer.Build
	if err := s.SendNow(t.Context(), mailer.Address{Address: "x@example.com"}, mailer.Rendered{
		Subject: "Test", Text: "t", HTML: "<p>t</p>", UnsubscribeURL: unsub,
	}); err != nil {
		t.Fatal(err)
	}

	if m := sender.messages(); len(m) != 2 || !strings.Contains(m[1], "List-Unsubscribe: <"+unsub+">\r\n") ||
		!strings.Contains(m[1], "List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n") {
		t.Fatalf("sent %q", m)
	}

	s.d.Build = fakeBuild
	sender.fail = func(string) error { return errors.New("535 auth failed") }
	if err := s.SendNow(t.Context(), mailer.Address{Address: "x@example.com"}, mailer.Rendered{}); err == nil ||
		err.Error() != "535 auth failed" {
		t.Fatalf("SendNow = %v", err)
	}
}

// typedFiles is file storage that reports one content type for every file.
type typedFiles struct {
	memFiles
	contentType string
}

func (f typedFiles) Get(ctx context.Context, key string) (io.ReadCloser, storage.Info, error) {
	r, info, err := f.memFiles.Get(ctx, key)
	info.ContentType = f.contentType

	return r, info, err
}

func TestAttachmentContentType(t *testing.T) {
	for _, tc := range []struct{ stored, name, want string }{
		{"", "sitnis-2026-11.pdf", "application/pdf"},
		{"application/octet-stream", "sitnis-2026-11.pdf", "application/pdf"},
		{"image/jpeg", "photo.pdf", "image/jpeg"},
		{"application/octet-stream", "data.unknownext", "application/octet-stream"},
		{"", "noext", "application/octet-stream"},
	} {
		s := testService(t, newFakeStore(), &fakeSender{})
		s.d.Files = typedFiles{memFiles{"k": "x"}, tc.stored}
		w := NewWorker(s, fastConfig(), nil)

		a, err := w.attachment(t.Context(), emailrepo.Queued{AttachmentKey: "k", AttachmentName: tc.name})
		if err != nil {
			t.Fatal(err)
		}

		if a.ContentType != tc.want {
			t.Errorf("stored %q, name %q: content type %q, want %q", tc.stored, tc.name, a.ContentType, tc.want)
		}
	}
}
