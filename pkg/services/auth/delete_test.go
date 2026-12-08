package auth_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/repositories/users"
	"sitnis/pkg/security/totp"
	"sitnis/pkg/services/auth"
	"sitnis/pkg/storage"
)

// deleter stands in for the users repository's Delete: it removes the
// user from the store, or fails with err.
type deleter struct {
	s      *store
	err    error
	files  []string
	giveTo pgtype.UUID
	calls  int
}

func (d *deleter) Delete(_ context.Context, userID, giveTo pgtype.UUID) (users.DeletedAccount, error) {
	d.calls++
	if d.err != nil {
		return users.DeletedAccount{}, d.err
	}

	d.s.mu.Lock()
	defer d.s.mu.Unlock()

	u := d.s.users[userID]
	delete(d.s.users, userID)
	delete(d.s.creds, userID)
	d.giveTo = giveTo

	out := users.DeletedAccount{Email: u.Email, DisplayName: u.DisplayName, Files: d.files}
	if giveTo.Valid {
		out.GivenTo = "Marko"
	}

	return out, nil
}

// files records deleted keys; deleting "broken" fails.
type files struct {
	storage.Storage
	deleted []string
}

func (f *files) Delete(_ context.Context, key string) error {
	if key == "broken" {
		return errors.New("disk on fire")
	}

	f.deleted = append(f.deleted, key)

	return nil
}

// direct records mail sent at once.
type direct struct {
	to   []mailer.Address
	mail []mailer.Rendered
}

func (d *direct) SendNow(_ context.Context, to mailer.Address, r mailer.Rendered) error {
	d.to, d.mail = append(d.to, to), append(d.mail, r)
	return nil
}

type deleteEnv struct {
	*env
	del   *deleter
	files *files
	mail  *direct
	out   *outbox
}

func newDeleteEnv(t *testing.T, emailOn bool) *deleteEnv {
	t.Helper()

	renderer, err := mailer.NewRenderer(false)
	if err != nil {
		t.Fatal(err)
	}

	de := &deleteEnv{files: &files{}, mail: &direct{}, out: &outbox{enabled: emailOn}}
	de.env = newEnvWith(t, func(e *env, d *auth.Deps) {
		de.del = &deleter{s: e.store, files: []string{"users/a/photo.jpg", "broken", "reports/a.pdf"}}
		d.Deleter = de.del
		d.Files = de.files
		d.Mail = de.mail
		d.MailRenderer = renderer
		d.Logger = slog.New(slog.DiscardHandler)
		if emailOn {
			d.Email = de.out
			d.EmailTokens = &emailTokens{now: e.clock}
			d.EmailUsers = e.store
		}
	})

	return de
}

func (e *deleteEnv) gone(id pgtype.UUID) bool {
	e.store.mu.Lock()
	defer e.store.mu.Unlock()

	_, ok := e.store.users[id]

	return !ok
}

func TestDeleteAccount(t *testing.T) {
	e := newDeleteEnv(t, false)
	ctx := t.Context()
	s := e.register(t)

	// A wrong phrase or password deletes nothing.
	for _, c := range []struct {
		password, confirm string
		want              error
	}{
		{"tajna lozinka", "", auth.ErrConfirmationRequired},
		{"tajna lozinka", "obrisi moj nalog", auth.ErrConfirmationRequired},
		{"pogrešna", "obriši moj nalog", auth.ErrInvalidCredentials},
	} {
		if err := e.svc.DeleteAccount(ctx, principal(s), c.password, "", c.confirm, pgtype.UUID{}); !errors.Is(err, c.want) {
			t.Fatalf("%q, %q: %v, want %v", c.password, c.confirm, err, c.want)
		}
	}

	if e.del.calls != 0 || e.gone(s.UserID) {
		t.Fatal("deleted without confirmation")
	}

	// The repository's errors become the service's.
	for repoErr, want := range map[error]error{users.ErrExportPending: auth.ErrExportPending, users.ErrNotMember: auth.ErrGiveToNotMember} {
		e.del.err = repoErr
		if err := e.svc.DeleteAccount(ctx, principal(s), "tajna lozinka", "", "obriši moj nalog", pgtype.UUID{}); !errors.Is(err, want) {
			t.Fatalf("%v: %v", repoErr, err)
		}
	}

	if len(e.files.deleted) != 0 {
		t.Fatal("files deleted after a refusal")
	}

	// Case and spaces around the phrase don't matter; a file that can't
	// be deleted doesn't fail it.
	e.del.err = nil
	giveTo := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	if err := e.svc.DeleteAccount(ctx, principal(s), "tajna lozinka", "", "  Obriši MOJ nalog\n", giveTo); err != nil {
		t.Fatal(err)
	}

	if !e.gone(s.UserID) || e.del.giveTo != giveTo {
		t.Fatalf("not deleted, or given to %v", e.del.giveTo)
	}

	if want := []string{"users/a/photo.jpg", "reports/a.pdf"}; !slices.Equal(e.files.deleted, want) {
		t.Fatalf("deleted files %q, want %q", e.files.deleted, want)
	}

	// Email is off: nothing is sent.
	if len(e.mail.mail) != 0 {
		t.Fatal("mail sent while email is off")
	}
}

func TestDeleteAccountWithTOTP(t *testing.T) {
	e := newDeleteEnv(t, false)
	ctx := t.Context()
	s := e.register(t)
	key := e.enableTOTP(t, s)
	code := func() string {
		c, _ := totp.Generate(totp.SHA1, key, totp.Step(e.now), totp.Digits)
		return c
	}

	if err := e.svc.DeleteAccount(ctx, principal(s), "tajna lozinka", "", "obriši moj nalog", pgtype.UUID{}); !errors.Is(err, auth.ErrTOTPRequired) {
		t.Fatalf("without a code: %v", err)
	}

	if err := e.svc.DeleteAccount(ctx, principal(s), "tajna lozinka", "000000", "obriši moj nalog", pgtype.UUID{}); !errors.Is(err, auth.ErrInvalidTOTPCode) && code() != "000000" {
		t.Fatalf("wrong code: %v", err)
	}

	if e.del.calls != 0 {
		t.Fatal("deleted without a code")
	}

	if err := e.svc.DeleteAccount(ctx, principal(s), "tajna lozinka", code(), "obriši moj nalog", pgtype.UUID{}); err != nil || !e.gone(s.UserID) {
		t.Fatalf("with a code: %v", err)
	}
}

func TestDeleteAccountMail(t *testing.T) {
	e := newDeleteEnv(t, true)
	s := e.register(t)
	e.out.take()

	if err := e.svc.DeleteAccount(t.Context(), principal(s), "tajna lozinka", "", "obriši moj nalog", pgtype.UUID{Bytes: [16]byte{1}, Valid: true}); err != nil {
		t.Fatal(err)
	}

	if len(e.mail.mail) != 1 || e.mail.to[0].Address != "ana@example.com" || e.mail.to[0].Name != "Ana" {
		t.Fatalf("sent to %+v", e.mail.to)
	}

	m := e.mail.mail[0]
	if m.Subject == "" || !strings.Contains(m.Text, "ana@example.com") || !strings.Contains(m.Text, "Marko") || m.UnsubscribeURL != "" {
		t.Fatalf("mail %+v", m)
	}

	if q := e.out.take(); len(q) != 0 {
		t.Fatalf("queued %d mails", len(q))
	}
}
