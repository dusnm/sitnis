package auth_test

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	authrepo "sitnis/pkg/repositories/auth"
	"sitnis/pkg/repositories/users"
	"sitnis/pkg/security/tokens"
	"sitnis/pkg/security/totp"
	"sitnis/pkg/services/auth"
	"sitnis/pkg/services/email"
)

func (s sessionStore) GetWithEmail(ctx context.Context, id pgtype.UUID) (models.Session, bool, error) {
	sess, err := s.Get(ctx, id)
	if err != nil {
		return models.Session{}, false, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return sess, s.users[sess.UserID].EmailVerified(), nil
}

func (s sessionStore) KnownDevice(_ context.Context, userID, device, except pgtype.UUID) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for id, sess := range s.sessions {
		if id != except && sess.UserID == userID && sess.DeviceID == device {
			return true, nil
		}
	}

	return false, nil
}

func (s *store) SetEmail(_ context.Context, id pgtype.UUID, address string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for other, u := range s.users {
		if other != id && strings.EqualFold(u.Email, address) {
			return users.ErrEmailTaken
		}
	}

	u, ok := s.users[id]
	if !ok {
		return repositories.ErrNotFound
	}

	u.Email, u.EmailVerifiedAt = address, s.now()
	s.users[id] = u

	return nil
}

func (s *store) MarkVerified(_ context.Context, id pgtype.UUID, address string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.users[id]
	if !ok || !strings.EqualFold(u.Email, address) {
		return repositories.ErrNotFound
	}

	if u.EmailVerifiedAt.IsZero() {
		u.EmailVerifiedAt = s.now()
	}
	s.users[id] = u

	return nil
}

// emailTokens is an in-memory email_tokens table.
type emailTokens struct {
	mu   sync.Mutex
	now  func() time.Time
	rows []tokenRow
}

type tokenRow struct {
	authrepo.EmailToken
	used bool
}

func (r *emailTokens) Issue(_ context.Context, t authrepo.EmailToken) (pgtype.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.rows {
		if r.rows[i].UserID == t.UserID && r.rows[i].Purpose == t.Purpose {
			r.rows[i].used = true
		}
	}

	t.ID = models.NewID()
	r.rows = append(r.rows, tokenRow{EmailToken: t})

	return t.ID, nil
}

func (r *emailTokens) lookup(hash []byte, purpose models.EmailTokenPurpose, use bool) (authrepo.EmailToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range r.rows {
		row := &r.rows[i]
		if bytes.Equal(row.Hash, hash) && row.Purpose == purpose && !row.used && r.now().Before(row.ExpiresAt) {
			row.used = row.used || use
			return row.EmailToken, nil
		}
	}

	return authrepo.EmailToken{}, repositories.ErrNotFound
}

func (r *emailTokens) Find(_ context.Context, hash []byte, purpose models.EmailTokenPurpose) (authrepo.EmailToken, error) {
	return r.lookup(hash, purpose, false)
}

func (r *emailTokens) Use(_ context.Context, hash []byte, purpose models.EmailTokenPurpose) (authrepo.EmailToken, error) {
	return r.lookup(hash, purpose, true)
}

// outbox records queued mail like email.Service would, minus rendering.
type outbox struct {
	mu      sync.Mutex
	enabled bool
	fail    error
	mails   []sent
}

type sent struct {
	to   models.User
	mail email.Mail
}

func (o *outbox) Enabled() bool { return o.enabled }

func (o *outbox) Enqueue(_ context.Context, u models.User, m email.Mail) error {
	if !o.enabled {
		return email.ErrDisabled
	}

	if o.fail != nil {
		return o.fail
	}

	o.mu.Lock()
	defer o.mu.Unlock()

	o.mails = append(o.mails, sent{u, m})

	return nil
}

func (o *outbox) Link(path string) string { return "https://sitnis.test" + path }

// take returns the mails queued so far and forgets them.
func (o *outbox) take() []sent {
	o.mu.Lock()
	defer o.mu.Unlock()

	m := o.mails
	o.mails = nil

	return m
}

type disposable struct{}

func (disposable) Disposable(address string) bool {
	return strings.HasSuffix(address, "@mailinator.com")
}

type emailEnv struct {
	*env
	out *outbox
}

func newEmailEnv(t *testing.T) *emailEnv {
	t.Helper()

	out := &outbox{enabled: true}
	e := newEnvWith(t, func(e *env, d *auth.Deps) {
		d.Email = out
		d.EmailTokens = &emailTokens{now: e.clock}
		d.EmailUsers = e.store
		d.Domains = disposable{}
	})

	return &emailEnv{env: e, out: out}
}

// linkToken is the token in the only mail of kind queued since the last
// take.
func (e *emailEnv) linkToken(t *testing.T, kind models.EmailKind) string {
	t.Helper()

	var tokens []string
	for _, m := range e.out.take() {
		if m.mail.Kind != kind {
			continue
		}

		var link string
		switch d := m.mail.Data.(type) {
		case *mailer.VerifyData:
			link = d.URL
		case *mailer.ResetData:
			link = d.URL
		case *mailer.ChangeConfirmData:
			link = d.URL
		}

		u, err := url.Parse(link)
		if err != nil || !m.mail.TokenID.Valid {
			t.Fatalf("link %q, token ID %v", link, m.mail.TokenID)
		}

		tokens = append(tokens, u.Query().Get("token"))
	}

	if len(tokens) != 1 {
		t.Fatalf("%d %s mails", len(tokens), kind)
	}

	return tokens[0]
}

func (e *env) verified(id pgtype.UUID) bool {
	e.store.mu.Lock()
	defer e.store.mu.Unlock()

	return e.store.users[id].EmailVerified()
}

func audiences(t *testing.T, signer *tokens.Signer, token string) []string {
	t.Helper()

	c, err := signer.Verify(token)
	if err != nil {
		t.Fatal(err)
	}

	return c.Audience
}

// Without email nothing changes: tokens carry PowerSync's audience though
// the address is unverified, and email-only actions say email is off.
func TestEmailOff(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.register(t)

	if e.svc.EmailEnabled() {
		t.Fatal("email on without an Enqueuer")
	}

	if aud := audiences(t, e.signer, s.Token); len(aud) != 2 {
		t.Fatalf("audience %v", aud)
	}

	p, err := e.svc.Authenticate(ctx, s.Token)
	if err != nil || p.EmailVerified {
		t.Fatalf("Authenticate = %+v, %v", p, err)
	}

	if _, err := e.svc.ResendVerification(ctx, s.UserID); !errors.Is(err, auth.ErrEmailDisabled) {
		t.Fatalf("resend: %v", err)
	}

	if err := e.svc.ForgotPassword(ctx, "ana@example.com"); !errors.Is(err, auth.ErrEmailDisabled) {
		t.Fatalf("forgot: %v", err)
	}

	if err := e.svc.RequestEmailChange(ctx, principal(s), "nova@example.com", "tajna lozinka"); !errors.Is(err, auth.ErrEmailDisabled) {
		t.Fatalf("change: %v", err)
	}

	if _, err := e.svc.VerifyEmail(ctx, "nope"); !errors.Is(err, auth.ErrInvalidEmailToken) {
		t.Fatalf("verify: %v", err)
	}

	// An Enqueuer that is configured off counts as no email too.
	off := newEnvWith(t, func(e *env, d *auth.Deps) {
		d.Email = &outbox{}
		d.EmailTokens = &emailTokens{now: e.clock}
		d.EmailUsers = e.store
	})
	if off.svc.EmailEnabled() {
		t.Fatal("email on with a disabled Enqueuer")
	}
}

func TestRegisterRefusesDisposable(t *testing.T) {
	for _, e := range []*env{newEmailEnv(t).env, newEnvWith(t, func(_ *env, d *auth.Deps) { d.Domains = disposable{} })} {
		_, err := e.svc.Register(t.Context(), "ana@mailinator.com", "Ana", "tajna lozinka", "invite", phone)
		if !errors.Is(err, auth.ErrDisposableEmail) {
			t.Fatalf("register: %v", err)
		}

		if len(e.store.users) != 0 {
			t.Fatal("account created")
		}
	}
}

// A new account is unverified and its tokens lack PowerSync's audience
// until the mailed link is opened; refreshing then gives a full token.
func TestVerifyEmail(t *testing.T) {
	e := newEmailEnv(t)
	ctx := t.Context()
	s := e.register(t)

	if aud := audiences(t, e.signer, s.Token); len(aud) != 1 || aud[0] != tokens.Audience {
		t.Fatalf("unverified token audience %v", aud)
	}

	if p, err := e.svc.Authenticate(ctx, s.Token); err != nil || p.EmailVerified {
		t.Fatalf("Authenticate = %+v, %v", p, err)
	}

	token := e.linkToken(t, models.EmailVerify)

	// A refresh before verifying still gets an API-only token.
	s, err := e.svc.Refresh(ctx, s.Token, netip.Addr{})
	if err != nil {
		t.Fatal(err)
	}

	if aud := audiences(t, e.signer, s.Token); len(aud) != 1 {
		t.Fatalf("refreshed unverified audience %v", aud)
	}

	if _, err := e.svc.VerifyEmail(ctx, "garbage"); !errors.Is(err, auth.ErrInvalidEmailToken) {
		t.Fatalf("garbage token: %v", err)
	}

	got, err := e.svc.VerifyEmail(ctx, token)
	if err != nil || got != "ana@example.com" || !e.verified(s.UserID) {
		t.Fatalf("VerifyEmail = %q, %v", got, err)
	}

	if _, err := e.svc.VerifyEmail(ctx, token); !errors.Is(err, auth.ErrInvalidEmailToken) {
		t.Fatalf("reused token: %v", err)
	}

	if p, err := e.svc.Authenticate(ctx, s.Token); err != nil || !p.EmailVerified {
		t.Fatalf("Authenticate after verifying = %+v, %v", p, err)
	}

	s, err = e.svc.Refresh(ctx, s.Token, netip.Addr{})
	if err != nil {
		t.Fatal(err)
	}

	if aud := audiences(t, e.signer, s.Token); len(aud) != 2 {
		t.Fatalf("verified audience %v", aud)
	}

	// Signing in once verified gives a full token at once.
	l, err := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone)
	if err != nil || len(audiences(t, e.signer, l.Token)) != 2 {
		t.Fatalf("login: %v", err)
	}
}

func TestVerifyTokenExpiresAndIsRevoked(t *testing.T) {
	e := newEmailEnv(t)
	ctx := t.Context()
	s := e.register(t)
	first := e.linkToken(t, models.EmailVerify)

	// Asking again revokes the first link.
	if ok, err := e.svc.ResendVerification(ctx, s.UserID); err != nil || !ok {
		t.Fatalf("resend = %v, %v", ok, err)
	}

	second := e.linkToken(t, models.EmailVerify)
	if _, err := e.svc.VerifyEmail(ctx, first); !errors.Is(err, auth.ErrInvalidEmailToken) {
		t.Fatalf("revoked token: %v", err)
	}

	e.now = e.now.Add(auth.VerifyLinkLifetime + time.Second)
	if _, err := e.svc.VerifyEmail(ctx, second); !errors.Is(err, auth.ErrInvalidEmailToken) {
		t.Fatalf("expired token: %v", err)
	}

	if e.verified(s.UserID) {
		t.Fatal("verified by a dead link")
	}
}

func TestResendVerification(t *testing.T) {
	e := newEmailEnv(t)
	ctx := t.Context()
	s := e.register(t)
	e.out.take()

	if ok, err := e.svc.ResendVerification(ctx, s.UserID); err != nil || !ok {
		t.Fatalf("first = %v, %v", ok, err)
	}

	if _, err := e.svc.ResendVerification(ctx, s.UserID); !errors.Is(err, auth.ErrEmailRateLimited) {
		t.Fatalf("second within a minute: %v", err)
	}

	token := e.linkToken(t, models.EmailVerify)
	if _, err := e.svc.VerifyEmail(ctx, token); err != nil {
		t.Fatal(err)
	}

	if ok, err := e.svc.ResendVerification(ctx, s.UserID); err != nil || ok {
		t.Fatalf("already verified = %v, %v", ok, err)
	}

	if len(e.out.take()) != 0 {
		t.Fatal("mailed a verified user")
	}
}

// Registration succeeds even when the verification mail can't be queued.
func TestRegisterSurvivesMailFailure(t *testing.T) {
	e := newEmailEnv(t)
	e.out.fail = errors.New("outbox down")

	if _, err := e.svc.Register(t.Context(), "ana@example.com", "Ana", "tajna lozinka", "invite", phone); err != nil {
		t.Fatal(err)
	}
}

// verifiedUser registers Ana and verifies her address.
func (e *emailEnv) verifiedUser(t *testing.T) auth.Session {
	t.Helper()

	s := e.register(t)
	if _, err := e.svc.VerifyEmail(t.Context(), e.linkToken(t, models.EmailVerify)); err != nil {
		t.Fatal(err)
	}

	return s
}

// Forgot password says nothing about the account and mails only verified
// addresses.
func TestForgotPassword(t *testing.T) {
	e := newEmailEnv(t)
	ctx := t.Context()

	if err := e.svc.ForgotPassword(ctx, "niko@example.com"); err != nil {
		t.Fatalf("unknown address: %v", err)
	}

	e.register(t)
	e.out.take()

	if err := e.svc.ForgotPassword(ctx, "ana@example.com"); err != nil {
		t.Fatalf("unverified: %v", err)
	}

	if n := len(e.out.take()); n != 0 {
		t.Fatalf("%d mails to an unverified address", n)
	}

	// The third request for the address in an hour is the last.
	if err := e.svc.ForgotPassword(ctx, "ANA@example.com"); err != nil {
		t.Fatal(err)
	}

	if err := e.svc.ForgotPassword(ctx, "ana@example.com "); err != nil {
		t.Fatal(err)
	}

	if err := e.svc.ForgotPassword(ctx, "ana@example.com"); !errors.Is(err, auth.ErrEmailRateLimited) {
		t.Fatalf("fourth: %v", err)
	}
}

func TestResetPassword(t *testing.T) {
	e := newEmailEnv(t)
	ctx := t.Context()
	s := e.verifiedUser(t)
	other, _ := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone)

	if err := e.svc.ForgotPassword(ctx, "ana@example.com"); err != nil {
		t.Fatal(err)
	}

	token := e.linkToken(t, models.EmailReset)
	ip := netip.MustParseAddr("192.0.2.9")

	if err := e.svc.ResetPassword(ctx, token, "short", "", ip); !errors.Is(err, auth.ErrPasswordLength) {
		t.Fatalf("short password: %v", err)
	}

	if err := e.svc.ResetPassword(ctx, token, "nova lozinka", "", ip); err != nil {
		t.Fatal(err)
	}

	for _, tok := range []string{s.Token, other.Token} {
		if _, err := e.svc.Authenticate(ctx, tok); !errors.Is(err, auth.ErrInvalidToken) {
			t.Fatal("a session survived the reset")
		}
	}

	mails := e.out.take()
	if len(mails) != 1 || mails[0].mail.Kind != models.EmailPasswordChanged ||
		mails[0].mail.Data.(*mailer.PasswordChangedData).IP != "192.0.2.9" {
		t.Fatalf("mails %+v", mails)
	}

	if err := e.svc.ResetPassword(ctx, token, "treća lozinka", "", ip); !errors.Is(err, auth.ErrInvalidEmailToken) {
		t.Fatalf("reused link: %v", err)
	}

	if _, err := e.svc.Login(ctx, "ana@example.com", "nova lozinka", phone); err != nil {
		t.Fatalf("login with the new password: %v", err)
	}

	// Links expire after an hour.
	_ = e.svc.ForgotPassword(ctx, "ana@example.com")
	token = e.linkToken(t, models.EmailReset)
	e.now = e.now.Add(auth.ResetLinkLifetime + time.Second)
	if err := e.svc.ResetPassword(ctx, token, "treća lozinka", "", ip); !errors.Is(err, auth.ErrInvalidEmailToken) {
		t.Fatalf("expired link: %v", err)
	}
}

// With two-factor on, a reset link alone isn't enough; the link survives
// a missing or wrong code.
func TestResetPasswordWithTOTP(t *testing.T) {
	e := newEmailEnv(t)
	ctx := t.Context()
	s := e.verifiedUser(t)
	key := e.enableTOTP(t, s)

	if err := e.svc.ForgotPassword(ctx, "ana@example.com"); err != nil {
		t.Fatal(err)
	}

	token := e.linkToken(t, models.EmailReset)

	if err := e.svc.ResetPassword(ctx, token, "nova lozinka", "", netip.Addr{}); !errors.Is(err, auth.ErrTOTPRequired) {
		t.Fatalf("no code: %v", err)
	}

	if err := e.svc.ResetPassword(ctx, token, "nova lozinka", "000000", netip.Addr{}); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("wrong code: %v", err)
	}

	code, _ := totp.Generate(totp.SHA1, key, totp.Step(e.now), totp.Digits)
	if err := e.svc.ResetPassword(ctx, token, "nova lozinka", code, netip.Addr{}); err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.Login(ctx, "ana@example.com", "nova lozinka", phone); err != nil {
		t.Fatalf("login with the new password: %v", err)
	}
}

func TestChangeEmail(t *testing.T) {
	e := newEmailEnv(t)
	ctx := t.Context()
	s := e.verifiedUser(t)
	other, _ := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone)
	p := principal(s)

	// Someone else's account, to collide with.
	if _, err := e.svc.Register(ctx, "zauzeta@example.com", "Zoran", "tajna lozinka", "invite", phone); err != nil {
		t.Fatal(err)
	}
	e.out.take()

	for name, c := range map[string]struct {
		email, password string
		want            error
	}{
		"wrong password": {"nova@example.com", "pogrešna", auth.ErrInvalidCredentials},
		"disposable":     {"ana@mailinator.com", "tajna lozinka", auth.ErrDisposableEmail},
		"same":           {"ANA@example.com", "tajna lozinka", auth.ErrSameEmail},
		"taken":          {"Zauzeta@example.com", "tajna lozinka", auth.ErrEmailTaken},
	} {
		if err := e.svc.RequestEmailChange(ctx, p, c.email, c.password); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}

	if err := e.svc.RequestEmailChange(ctx, p, "nova@example.com", "tajna lozinka"); err != nil {
		t.Fatal(err)
	}

	mails := e.out.take()
	if len(mails) != 2 || mails[0].mail.Kind != models.EmailChangeConfirm || mails[0].mail.To != "nova@example.com" ||
		mails[1].mail.Kind != models.EmailChangeNotice || mails[1].mail.To != "" {
		t.Fatalf("mails %+v", mails)
	}

	e.out.mails = mails[:1]
	token := e.linkToken(t, models.EmailChangeConfirm)

	// Nothing changes until the link is opened.
	if u, _ := e.store.GetByID(ctx, s.UserID); u.Email != "ana@example.com" {
		t.Fatalf("email %q", u.Email)
	}

	got, err := e.svc.ConfirmEmailChange(ctx, token, &p)
	if err != nil || got != "nova@example.com" {
		t.Fatalf("ConfirmEmailChange = %q, %v", got, err)
	}

	if u, _ := e.store.GetByID(ctx, s.UserID); u.Email != "nova@example.com" || !u.EmailVerified() {
		t.Fatalf("user %+v", u)
	}

	if _, err := e.svc.Authenticate(ctx, other.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatal("other session survived")
	}

	if _, err := e.svc.Authenticate(ctx, s.Token); err != nil {
		t.Fatalf("caller's session ended: %v", err)
	}

	if _, err := e.svc.ConfirmEmailChange(ctx, token, nil); !errors.Is(err, auth.ErrInvalidEmailToken) {
		t.Fatalf("reused link: %v", err)
	}
}

// If someone takes the address between the request and the confirmation,
// confirming is a conflict and nothing changes.
func TestChangeEmailRace(t *testing.T) {
	e := newEmailEnv(t)
	ctx := t.Context()
	s := e.verifiedUser(t)

	if err := e.svc.RequestEmailChange(ctx, principal(s), "nova@example.com", "tajna lozinka"); err != nil {
		t.Fatal(err)
	}

	token := e.linkToken(t, models.EmailChangeConfirm)

	if _, err := e.svc.Register(ctx, "Nova@example.com", "Nova", "tajna lozinka", "invite", phone); err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.ConfirmEmailChange(ctx, token, nil); !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("confirm: %v", err)
	}

	if u, _ := e.store.GetByID(ctx, s.UserID); u.Email != "ana@example.com" {
		t.Fatalf("email %q", u.Email)
	}
}

// A reset link mailed before the address changed no longer works.
func TestResetLinkStaleAfterEmailChange(t *testing.T) {
	e := newEmailEnv(t)
	ctx := t.Context()
	s := e.verifiedUser(t)

	_ = e.svc.ForgotPassword(ctx, "ana@example.com")
	reset := e.linkToken(t, models.EmailReset)

	_ = e.svc.RequestEmailChange(ctx, principal(s), "nova@example.com", "tajna lozinka")
	if _, err := e.svc.ConfirmEmailChange(ctx, e.linkToken(t, models.EmailChangeConfirm), nil); err != nil {
		t.Fatal(err)
	}

	if err := e.svc.ResetPassword(ctx, reset, "nova lozinka", "", netip.Addr{}); !errors.Is(err, auth.ErrInvalidEmailToken) {
		t.Fatalf("stale reset link: %v", err)
	}
}

func (e *emailEnv) alerts() []mailer.SecurityEvent {
	var out []mailer.SecurityEvent
	for _, m := range e.out.take() {
		if m.mail.Kind == models.EmailSecurity {
			out = append(out, m.mail.Data.(*mailer.SecurityData).Event)
		}
	}

	return out
}

func TestSecurityAlerts(t *testing.T) {
	e := newEmailEnv(t)
	ctx := t.Context()

	device := models.NewID()
	laptop := auth.Client{UserAgent: "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0",
		IP: netip.MustParseAddr("192.0.2.7"), DeviceID: device}

	s, err := e.svc.Register(ctx, "ana@example.com", "Ana", "tajna lozinka", "invite", laptop)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.VerifyEmail(ctx, e.linkToken(t, models.EmailVerify)); err != nil {
		t.Fatal(err)
	}

	// The device she registered on is known.
	if _, err := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", laptop); err != nil {
		t.Fatal(err)
	}

	if a := e.alerts(); len(a) != 0 {
		t.Fatalf("alerts for a known device: %v", a)
	}

	newPhone := phone
	newPhone.DeviceID = models.NewID()
	if _, err := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", newPhone); err != nil {
		t.Fatal(err)
	}

	mails := e.out.take()
	if len(mails) != 1 {
		t.Fatalf("mails %+v", mails)
	}

	d := mails[0].mail.Data.(*mailer.SecurityData)
	if d.Event != mailer.SecurityNewSignIn || d.IP != "192.0.2.1" || d.Device == "" ||
		d.SessionsURL != "https://sitnis.test/settings#sesije" {
		t.Fatalf("alert %+v", d)
	}

	if err := e.svc.ChangePassword(ctx, principal(s), "tajna lozinka", "nova lozinka", ""); err != nil {
		t.Fatal(err)
	}

	key := e.enableTOTP(t, s)
	code := func() string {
		e.now = e.now.Add(totp.Period)
		c, _ := totp.Generate(totp.SHA1, key, totp.Step(e.now), totp.Digits)

		return c
	}

	if a := e.alerts(); len(a) != 2 || a[0] != mailer.SecurityPasswordChanged || a[1] != mailer.SecurityTOTPEnabled {
		t.Fatalf("alerts %v", a)
	}

	// With two-factor, the alert for a new device comes after the code.
	tablet := phone
	tablet.DeviceID = models.NewID()
	pending, err := e.svc.Login(ctx, "ana@example.com", "nova lozinka", tablet)
	if err != nil {
		t.Fatal(err)
	}

	if a := e.alerts(); len(a) != 0 {
		t.Fatalf("alert before the code: %v", a)
	}

	if _, err := e.svc.VerifyTOTP(ctx, pending.Token, code(), netip.Addr{}); err != nil {
		t.Fatal(err)
	}

	if a := e.alerts(); len(a) != 1 || a[0] != mailer.SecurityNewSignIn {
		t.Fatalf("alerts %v", a)
	}

	if err := e.svc.DisableTOTP(ctx, principal(s), "nova lozinka", code()); err != nil {
		t.Fatal(err)
	}

	if a := e.alerts(); len(a) != 1 || a[0] != mailer.SecurityTOTPDisabled {
		t.Fatalf("alerts %v", a)
	}

	// An alert that can't be queued doesn't fail the action.
	e.out.fail = errors.New("outbox down")
	if err := e.svc.ChangePassword(ctx, principal(s), "nova lozinka", "treća lozinka", ""); err != nil {
		t.Fatal(err)
	}
}
