package auth_test

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	invitesrepo "sitnis/pkg/repositories/invites"
	"sitnis/pkg/repositories/users"
	"sitnis/pkg/security/argon2id"
	"sitnis/pkg/security/seal"
	"sitnis/pkg/security/tokens"
	"sitnis/pkg/security/totp"
	"sitnis/pkg/services/auth"
	"sitnis/pkg/services/invites"
)

// store is an in-memory stand-in for the users, accounts, credentials and
// sessions repositories.
type store struct {
	mu       sync.Mutex
	users    map[pgtype.UUID]models.User
	creds    map[pgtype.UUID]models.Auth
	sessions map[pgtype.UUID]models.Session
	now      func() time.Time
}

func newStore(now func() time.Time) *store {
	return &store{
		users:    map[pgtype.UUID]models.User{},
		creds:    map[pgtype.UUID]models.Auth{},
		sessions: map[pgtype.UUID]models.Session{},
		now:      now,
	}
}

// usedInvite is the code the fake store treats as already used.
const usedInvite = "used-invite"

func (s *store) Create(_ context.Context, u models.User, a models.Auth, inviteHash []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(inviteHash) == 0 || bytes.Equal(inviteHash, invites.Hash(usedInvite)) {
		return invitesrepo.ErrInvalid
	}

	for _, other := range s.users {
		if strings.EqualFold(other.Email, u.Email) {
			return users.ErrEmailTaken
		}
	}

	s.users[u.ID], s.creds[u.ID] = u, a

	return nil
}

func (s *store) Upsert(_ context.Context, u models.User, a models.Auth) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for id, other := range s.users {
		if id != u.ID && strings.EqualFold(other.Email, u.Email) {
			return users.ErrEmailTaken
		}
	}

	s.users[u.ID], s.creds[u.ID] = u, a

	return nil
}

func (s *store) GetByID(_ context.Context, id pgtype.UUID) (models.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.users[id]
	if !ok {
		return models.User{}, repositories.ErrNotFound
	}

	return u, nil
}

func (s *store) GetByEmail(_ context.Context, email string) (models.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, u := range s.users {
		if strings.EqualFold(u.Email, email) {
			return u, nil
		}
	}

	return models.User{}, repositories.ErrNotFound
}

func (s *store) Get(_ context.Context, id pgtype.UUID) (models.Auth, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	a, ok := s.creds[id]
	if !ok {
		return models.Auth{}, repositories.ErrNotFound
	}

	return a, nil
}

func (s *store) SetPassword(_ context.Context, id pgtype.UUID, hash, salt []byte, p models.Argon2Params) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	a := s.creds[id]
	a.PasswordHash, a.PasswordSalt, a.Argon2 = hash, salt, p
	s.creds[id] = a

	return nil
}

func (s *store) SetTOTP(_ context.Context, id pgtype.UUID, key []byte, alg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	a := s.creds[id]
	a.TOTPKey, a.TOTPAlgorithm, a.TOTPLastStep = key, alg, nil
	if key == nil {
		a.TOTPAlgorithm = ""
	}
	s.creds[id] = a

	return nil
}

func (s *store) UseTOTPStep(_ context.Context, id pgtype.UUID, step int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	a := s.creds[id]
	if a.TOTPLastStep != nil && *a.TOTPLastStep >= step {
		return false, nil
	}

	a.TOTPLastStep = &step
	s.creds[id] = a

	return true, nil
}

type sessionStore struct{ *store }

func (s sessionStore) Insert(_ context.Context, sess models.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sessions[sess.ID] = sess

	return nil
}

func (s sessionStore) Get(_ context.Context, id pgtype.UUID) (models.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sess, ok := s.sessions[id]
	if !ok {
		return models.Session{}, repositories.ErrNotFound
	}

	return sess, nil
}

func (s sessionStore) Rotate(_ context.Context, id pgtype.UUID, oldHash, newHash []byte, exp time.Time, ip netip.Addr) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sess, ok := s.sessions[id]
	if !ok || !sess.Verified || !bytes.Equal(sess.TokenHash, oldHash) || !s.now().Before(sess.ExpiresAt) {
		return false, nil
	}

	sess.TokenHash, sess.ExpiresAt = newHash, exp
	if ip.IsValid() {
		sess.IP = ip
	}
	s.sessions[id] = sess

	return true, nil
}

func (s sessionStore) Verify(_ context.Context, id pgtype.UUID, oldHash, newHash []byte, exp time.Time, ip netip.Addr) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sess, ok := s.sessions[id]
	if !ok || sess.Verified || !bytes.Equal(sess.TokenHash, oldHash) || !s.now().Before(sess.ExpiresAt) {
		return false, nil
	}

	sess.Verified, sess.TokenHash, sess.ExpiresAt = true, newHash, exp
	if ip.IsValid() {
		sess.IP = ip
	}
	s.sessions[id] = sess

	return true, nil
}

func (s sessionStore) List(_ context.Context, userID pgtype.UUID) ([]models.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var out []models.Session
	for _, sess := range s.sessions {
		if sess.UserID == userID && sess.Verified && s.now().Before(sess.ExpiresAt) {
			out = append(out, sess)
		}
	}

	return out, nil
}

func (s sessionStore) Delete(_ context.Context, userID, id pgtype.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if sess, ok := s.sessions[id]; !ok || sess.UserID != userID {
		return repositories.ErrNotFound
	}

	delete(s.sessions, id)

	return nil
}

func (s sessionStore) DeleteExpired(context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var n int64
	for id, sess := range s.sessions {
		if !sess.ExpiresAt.After(s.now()) {
			delete(s.sessions, id)
			n++
		}
	}

	return n, nil
}

func (s sessionStore) DeleteOthers(_ context.Context, userID, keep pgtype.UUID) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var n int64
	for id, sess := range s.sessions {
		if sess.UserID == userID && id != keep {
			delete(s.sessions, id)
			n++
		}
	}

	return n, nil
}

type env struct {
	svc    *auth.Service
	store  *store
	signer *tokens.Signer
	now    time.Time
}

func (e *env) clock() time.Time { return e.now }

var cheap = models.Argon2Params{Time: 1, Memory: 64, Threads: 1}

func newEnv(t *testing.T) *env {
	t.Helper()

	return newEnvWith(t, nil)
}

// newEnvWith is newEnv with deps changed by with (nil changes nothing),
// e.g. to send email.
func newEnvWith(t *testing.T, with func(e *env, d *auth.Deps)) *env {
	t.Helper()

	e := &env{now: time.Unix(1_800_000_000, 0)}
	e.store = newStore(e.clock)

	signer, err := tokens.New(bytes.Repeat([]byte{7}, tokens.SeedSize), 15*time.Minute, "sitnis-powersync")
	if err != nil {
		t.Fatal(err)
	}
	signer = signer.WithClock(e.clock)
	e.signer = signer

	box, err := seal.New(bytes.Repeat([]byte{9}, seal.KeySize))
	if err != nil {
		t.Fatal(err)
	}

	d := auth.Deps{
		Users:       e.store,
		Accounts:    e.store,
		Credentials: e.store,
		Sessions:    sessionStore{e.store},
		Tokens:      signer,
		TOTPKeys:    box,
		Argon2:      cheap,
		Now:         e.clock,
	}
	if with != nil {
		with(e, &d)
	}

	e.svc = auth.New(d)

	return e
}

var phone = auth.Client{UserAgent: "Sitnis/1.2.0 (Android 16; Pixel 8)", IP: netip.MustParseAddr("192.0.2.1")}

func (e *env) register(t *testing.T) auth.Session {
	t.Helper()

	s, err := e.svc.Register(t.Context(), "ana@example.com", "Ana", "tajna lozinka", "invite", phone)
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func principal(s auth.Session) auth.Principal {
	return auth.Principal{UserID: s.UserID, SessionID: s.SessionID}
}

func TestRegisterAndAuthenticate(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.register(t)

	p, err := e.svc.Authenticate(ctx, s.Token)
	if err != nil || p.UserID != s.UserID || p.SessionID != s.SessionID {
		t.Fatalf("Authenticate = %+v, %v", p, err)
	}

	if !s.TokenExpiresAt.Equal(e.now.Add(15*time.Minute)) || !s.SessionExpiresAt.Equal(e.now.Add(auth.SessionLifetime)) {
		t.Fatalf("expiries %v %v", s.TokenExpiresAt, s.SessionExpiresAt)
	}

	sess := e.store.sessions[s.SessionID]
	if sess.UserAgent != phone.UserAgent || sess.IP != phone.IP {
		t.Fatalf("session %+v", sess)
	}

	if _, err := e.svc.Register(ctx, "ANA@example.com", "Other", "druga lozinka", "invite", phone); !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("duplicate email: %v", err)
	}

	if _, err := e.svc.Register(ctx, "kratka@example.com", "K", "short", "invite", phone); !errors.Is(err, auth.ErrPasswordLength) {
		t.Fatalf("short password: %v", err)
	}
}

func TestLogin(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	e.register(t)

	if _, err := e.svc.Login(ctx, "ANA@example.com", "tajna lozinka", phone); err != nil {
		t.Fatalf("login: %v", err)
	}

	for name, c := range map[string][2]string{
		"wrong password": {"ana@example.com", "pogrešna lozinka"},
		"unknown email":  {"nobody@example.com", "tajna lozinka"},
	} {
		if _, err := e.svc.Login(ctx, c[0], c[1], phone); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLoginLockout(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	e.register(t)

	for range 5 {
		if _, err := e.svc.Login(ctx, "ana@example.com", "pogrešna", phone); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}

	// Even the right password is refused while locked out.
	if _, err := e.svc.Login(ctx, "Ana@Example.com", "tajna lozinka", phone); !errors.Is(err, auth.ErrTooManyAttempts) {
		t.Fatalf("after 5 failures: %v", err)
	}
}

func TestLoginRehashesOutdatedParameters(t *testing.T) {
	e := newEnv(t)
	s := e.register(t)

	creds := e.store.creds[s.UserID]
	creds.Argon2 = models.Argon2Params{Time: 1, Memory: 32, Threads: 1}
	// Re-hash the password under the old parameters to simulate an old account.
	old, err := e.oldHash(t, "tajna lozinka", creds.PasswordSalt, creds.Argon2)
	if err != nil {
		t.Fatal(err)
	}
	creds.PasswordHash = old
	e.store.creds[s.UserID] = creds

	if _, err := e.svc.Login(t.Context(), "ana@example.com", "tajna lozinka", phone); err != nil {
		t.Fatal(err)
	}

	if got := e.store.creds[s.UserID].Argon2; got != cheap {
		t.Fatalf("parameters not upgraded: %+v", got)
	}
}

func (e *env) oldHash(t *testing.T, password string, salt []byte, p models.Argon2Params) ([]byte, error) {
	t.Helper()
	return argon2id.Hash(t.Context(), password, salt, p)
}

func TestRefresh(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.register(t)

	// Days later, offline the whole time: the token has expired.
	e.now = e.now.Add(72 * time.Hour)
	if _, err := e.svc.Authenticate(ctx, s.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expired token authenticated: %v", err)
	}

	newIP := netip.MustParseAddr("198.51.100.7")
	r, err := e.svc.Refresh(ctx, s.Token, newIP)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}

	if r.SessionID != s.SessionID || r.Token == s.Token || !r.SessionExpiresAt.Equal(e.now.Add(auth.SessionLifetime)) {
		t.Fatalf("refreshed %+v", r)
	}

	if e.store.sessions[s.SessionID].IP != newIP {
		t.Fatal("IP not updated")
	}

	if _, err := e.svc.Authenticate(ctx, r.Token); err != nil {
		t.Fatalf("new token: %v", err)
	}

	// The replaced token can be used neither to refresh nor to authenticate.
	if _, err := e.svc.Refresh(ctx, s.Token, newIP); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("old token refreshed again: %v", err)
	}

	// After the session itself expires, nothing works.
	e.now = e.now.Add(auth.SessionLifetime + time.Second)
	if _, err := e.svc.Refresh(ctx, r.Token, newIP); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("refresh after session expiry: %v", err)
	}
}

// A refresh at the same instant as login must still replace the token.
func TestRefreshImmediately(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.register(t)

	r, err := e.svc.Refresh(ctx, s.Token, phone.IP)
	if err != nil {
		t.Fatal(err)
	}

	if r.Token == s.Token {
		t.Fatal("refresh returned the same token")
	}

	if _, err := e.svc.Authenticate(ctx, s.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("replaced token still authenticates: %v", err)
	}

	if _, err := e.svc.Refresh(ctx, s.Token, phone.IP); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("replaced token refreshed again: %v", err)
	}
}

// The stored User-Agent is capped without splitting a UTF-8 character.
func TestUserAgentCapped(t *testing.T) {
	e := newEnv(t)
	long := strings.Repeat("a", auth.MaxUserAgent-1) + "ž" + "tail"

	s, err := e.svc.Register(t.Context(), "dugi@example.com", "D", "tajna lozinka", "invite", auth.Client{UserAgent: long})
	if err != nil {
		t.Fatal(err)
	}

	got := e.store.sessions[s.SessionID].UserAgent
	if len(got) > auth.MaxUserAgent || !utf8.ValidString(got) || got != strings.Repeat("a", auth.MaxUserAgent-1) {
		t.Fatalf("stored %d bytes, valid UTF-8 %v", len(got), utf8.ValidString(got))
	}
}

func TestRevocation(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	first := e.register(t)
	second, err := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", auth.Client{UserAgent: "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0"})
	if err != nil {
		t.Fatal(err)
	}

	list, _ := e.svc.Sessions(ctx, first.UserID)
	if len(list) != 2 {
		t.Fatalf("%d sessions", len(list))
	}

	if err := e.svc.RevokeSession(ctx, first.UserID, second.SessionID); err != nil {
		t.Fatal(err)
	}

	// Revoked: the still-unexpired token stops working immediately.
	if _, err := e.svc.Authenticate(ctx, second.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("revoked token: %v", err)
	}

	if err := e.svc.RevokeSession(ctx, first.UserID, second.SessionID); !errors.Is(err, auth.ErrSessionNotFound) {
		t.Fatalf("revoking twice: %v", err)
	}

	if err := e.svc.Logout(ctx, principal(first)); err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.Authenticate(ctx, first.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("logged-out token: %v", err)
	}
}

func TestChangePassword(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.register(t)
	other, _ := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone)

	if err := e.svc.ChangePassword(ctx, principal(s), "pogrešna", "nova lozinka", ""); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("wrong current password: %v", err)
	}

	if err := e.svc.ChangePassword(ctx, principal(s), "tajna lozinka", "nova lozinka", ""); err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.Authenticate(ctx, other.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatal("other session survived the password change")
	}

	if _, err := e.svc.Authenticate(ctx, s.Token); err != nil {
		t.Fatalf("current session ended: %v", err)
	}

	if _, err := e.svc.Login(ctx, "ana@example.com", "nova lozinka", phone); err != nil {
		t.Fatalf("login with new password: %v", err)
	}
}

func TestRegisterNeedsInvite(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()

	for _, code := range []string{"", "   ", usedInvite, " " + usedInvite + "\n"} {
		if _, err := e.svc.Register(ctx, "ana@example.com", "Ana", "tajna lozinka", code, phone); !errors.Is(err, auth.ErrInvalidInvite) {
			t.Fatalf("invite %q: %v", code, err)
		}
	}
}

func TestChangePasswordWithTOTP(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.register(t)
	key := e.enableTOTP(t, s)
	code := func() string {
		c, _ := totp.Generate(totp.SHA1, key, totp.Step(e.now), totp.Digits)
		return c
	}

	if err := e.svc.ChangePassword(ctx, principal(s), "tajna lozinka", "nova lozinka", ""); !errors.Is(err, auth.ErrTOTPRequired) {
		t.Fatalf("no code: %v", err)
	}

	if err := e.svc.ChangePassword(ctx, principal(s), "tajna lozinka", "nova lozinka", "000000"); !errors.Is(err, auth.ErrInvalidTOTPCode) {
		t.Fatalf("wrong code: %v", err)
	}

	// The password is checked first: a right code doesn't help a wrong one.
	if err := e.svc.ChangePassword(ctx, principal(s), "pogrešna", "nova lozinka", code()); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}

	e.now = e.now.Add(totp.Period)
	right := code()
	if err := e.svc.ChangePassword(ctx, principal(s), "tajna lozinka", "nova lozinka", right); err != nil {
		t.Fatal(err)
	}

	// A code can't be used twice.
	if err := e.svc.ChangePassword(ctx, principal(s), "nova lozinka", "treća lozinka", right); !errors.Is(err, auth.ErrInvalidTOTPCode) {
		t.Fatalf("reused code: %v", err)
	}
}

func TestTOTP(t *testing.T) {
	for _, alg := range []totp.Algorithm{totp.SHA1, totp.SHA256} {
		t.Run(string(alg), func(t *testing.T) {
			e := newEnv(t)
			ctx := t.Context()
			s := e.register(t)
			other, _ := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone)

			arg := string(alg)
			if alg == totp.SHA1 {
				arg = "" // the default
			}

			setup, err := e.svc.StartTOTP(ctx, s.UserID, arg)
			if err != nil || setup.Algorithm != alg || !strings.Contains(setup.URI, "algorithm="+string(alg)) {
				t.Fatalf("StartTOTP = %+v, %v", setup, err)
			}

			if (setup.Warning != "") != (alg == totp.SHA256) {
				t.Fatalf("warning %q for %s", setup.Warning, alg)
			}

			key, _ := totp.ParseSecret(setup.Secret)
			code := func() string {
				c, _ := totp.Generate(alg, key, totp.Step(e.now), totp.Digits)
				return c
			}

			if err := e.svc.ConfirmTOTP(ctx, principal(s), setup.Secret, arg, "000000"); !errors.Is(err, auth.ErrInvalidTOTPCode) && code() != "000000" {
				t.Fatalf("wrong confirm code: %v", err)
			}

			if err := e.svc.ConfirmTOTP(ctx, principal(s), setup.Secret, arg, code()); err != nil {
				t.Fatalf("confirm: %v", err)
			}

			if _, err := e.svc.Authenticate(ctx, other.Token); !errors.Is(err, auth.ErrInvalidToken) {
				t.Fatal("other session survived enabling TOTP")
			}

			// The key is stored sealed, never in plain text.
			if bytes.Contains(e.store.creds[s.UserID].TOTPKey, key) {
				t.Fatal("TOTP key stored in plain text")
			}

			// Step 1: the password starts an unverified session with a
			// pending token that authorizes nothing yet.
			pending, err := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone)
			if err != nil || !pending.TOTPRequired {
				t.Fatalf("password step = %+v, %v", pending, err)
			}

			if !pending.SessionExpiresAt.Equal(e.now.Add(auth.PendingLifetime)) {
				t.Fatalf("pending session expires %v", pending.SessionExpiresAt)
			}

			if e.store.sessions[pending.SessionID].Verified {
				t.Fatal("pending session stored as verified")
			}

			if _, err := e.svc.Authenticate(ctx, pending.Token); !errors.Is(err, auth.ErrPendingToken) {
				t.Fatalf("pending token authenticated: %v", err)
			}

			if _, err := e.svc.Refresh(ctx, pending.Token, phone.IP); !errors.Is(err, auth.ErrInvalidToken) {
				t.Fatalf("pending token refreshed: %v", err)
			}

			if list, _ := e.svc.Sessions(ctx, s.UserID); len(list) != 1 {
				t.Fatalf("%d sessions listed; the pending one must not be", len(list))
			}

			// Step 2: the code used to confirm TOTP cannot be reused.
			if _, err := e.svc.VerifyTOTP(ctx, pending.Token, code(), phone.IP); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("replayed confirm code: %v", err)
			}

			// A session token is not accepted by the TOTP step.
			if _, err := e.svc.VerifyTOTP(ctx, s.Token, code(), phone.IP); !errors.Is(err, auth.ErrInvalidToken) {
				t.Fatalf("session token accepted by the TOTP step: %v", err)
			}

			e.now = e.now.Add(totp.Period)
			verified, err := e.svc.VerifyTOTP(ctx, pending.Token, code(), phone.IP)
			if err != nil || verified.TOTPRequired || verified.SessionID != pending.SessionID || verified.Token == pending.Token {
				t.Fatalf("TOTP step = %+v, %v", verified, err)
			}

			if !e.store.sessions[pending.SessionID].Verified || !verified.SessionExpiresAt.Equal(e.now.Add(auth.SessionLifetime)) {
				t.Fatal("session not verified or not extended")
			}

			if _, err := e.svc.Authenticate(ctx, verified.Token); err != nil {
				t.Fatalf("verified token: %v", err)
			}

			// The pending token is spent.
			if _, err := e.svc.VerifyTOTP(ctx, pending.Token, code(), phone.IP); !errors.Is(err, auth.ErrInvalidToken) {
				t.Fatalf("pending token reused: %v", err)
			}

			if _, err := e.svc.StartTOTP(ctx, s.UserID, ""); !errors.Is(err, auth.ErrTOTPAlreadyEnabled) {
				t.Fatalf("start while enabled: %v", err)
			}

			e.now = e.now.Add(totp.Period)
			if err := e.svc.DisableTOTP(ctx, principal(s), "pogrešna", code()); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("disable with wrong password: %v", err)
			}

			if err := e.svc.DisableTOTP(ctx, principal(s), "tajna lozinka", code()); err != nil {
				t.Fatalf("disable: %v", err)
			}

			if _, err := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone); err != nil {
				t.Fatalf("login after disabling TOTP: %v", err)
			}
		})
	}
}

// enableTOTP turns TOTP on for the registered user and returns the key.
func (e *env) enableTOTP(t *testing.T, s auth.Session) []byte {
	t.Helper()

	setup, err := e.svc.StartTOTP(t.Context(), s.UserID, "")
	if err != nil {
		t.Fatal(err)
	}

	key, _ := totp.ParseSecret(setup.Secret)
	code, _ := totp.Generate(totp.SHA1, key, totp.Step(e.now), totp.Digits)
	if err := e.svc.ConfirmTOTP(t.Context(), principal(s), setup.Secret, "", code); err != nil {
		t.Fatal(err)
	}

	e.now = e.now.Add(totp.Period)

	return key
}

// The pending token is opaque ("<session ID>.<secret>"), never a JWT, so
// PowerSync can't accept it; only its hash is stored, and a changed secret
// or a token for another session fails.
func TestPendingTokenIsOpaque(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	key := e.enableTOTP(t, e.register(t))

	pending, err := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone)
	if err != nil {
		t.Fatal(err)
	}

	id, secret, ok := strings.Cut(pending.Token, ".")
	if !ok || id != pending.SessionID.String() || strings.Count(pending.Token, ".") != 1 {
		t.Fatalf("pending token %q is not <session ID>.<secret>", pending.Token)
	}

	if !pending.TokenExpiresAt.Equal(pending.SessionExpiresAt) || !pending.SessionExpiresAt.Equal(e.now.Add(auth.PendingLifetime)) {
		t.Fatalf("pending expiry %v / %v", pending.TokenExpiresAt, pending.SessionExpiresAt)
	}

	if stored := e.store.sessions[pending.SessionID].TokenHash; bytes.Contains([]byte(pending.Token), stored) || len(stored) != 32 {
		t.Fatal("pending token not stored as a SHA-256 hash")
	}

	if _, err := e.svc.Authenticate(ctx, pending.Token); !errors.Is(err, auth.ErrPendingToken) {
		t.Fatalf("Authenticate(pending) = %v", err)
	}

	code, _ := totp.Generate(totp.SHA1, key, totp.Step(e.now), totp.Digits)

	// Change one character of the secret: well-formed, but the hash differs.
	flipped := []byte(secret)
	if flipped[0] == 'A' {
		flipped[0] = 'B'
	} else {
		flipped[0] = 'A'
	}

	other, _ := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone)
	_, otherSecret, _ := strings.Cut(other.Token, ".")

	for name, tok := range map[string]string{
		"changed secret":         id + "." + string(flipped),
		"other session's secret": id + "." + otherSecret,
		"unknown session":        models.NewID().String() + "." + secret,
		"not a UUID":             "abc." + secret,
		"short secret":           id + ".AAAA",
		"no separator":           id + secret,
	} {
		if _, err := e.svc.VerifyTOTP(ctx, tok, code, phone.IP); !errors.Is(err, auth.ErrInvalidToken) {
			t.Errorf("%s: %v", name, err)
		}
	}

	if _, err := e.svc.VerifyTOTP(ctx, pending.Token, code, phone.IP); err != nil {
		t.Fatalf("genuine pending token: %v", err)
	}
}

// Seeded accounts work with the real login, TOTP included, and seeding
// again resets them.
func TestSeedUser(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()

	key, _ := totp.NewKey(totp.SHA256)
	u := models.User{ID: models.NewID(), Email: "seed@example.org", DisplayName: "Seed"}
	if err := e.svc.SeedUser(ctx, u, "correct horse battery staple", key, totp.SHA256); err != nil {
		t.Fatal(err)
	}

	pending, err := e.svc.Login(ctx, "seed@example.org", "correct horse battery staple", phone)
	if err != nil || !pending.TOTPRequired {
		t.Fatalf("login = %+v, %v", pending, err)
	}

	code, _ := totp.Generate(totp.SHA256, key, totp.Step(e.now), totp.Digits)
	if _, err := e.svc.VerifyTOTP(ctx, pending.Token, code, phone.IP); err != nil {
		t.Fatalf("TOTP step with the seeded secret: %v", err)
	}

	// Reset without TOTP and with a new password.
	if err := e.svc.SeedUser(ctx, u, "a new demo password", nil, totp.SHA1); err != nil {
		t.Fatal(err)
	}

	if s, err := e.svc.Login(ctx, "seed@example.org", "a new demo password", phone); err != nil || s.TOTPRequired {
		t.Fatalf("login after reset = %+v, %v", s, err)
	}

	if err := e.svc.SeedUser(ctx, u, "short", nil, totp.SHA1); !errors.Is(err, auth.ErrPasswordLength) {
		t.Fatalf("short password: %v", err)
	}

	if err := e.svc.SeedUser(ctx, u, "correct horse battery staple", make([]byte, 20), totp.SHA256); !errors.Is(err, auth.ErrInvalidTOTPSetup) {
		t.Fatalf("SHA-1-sized key for SHA-256: %v", err)
	}
}

func TestTOTPStepLockout(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	e.enableTOTP(t, e.register(t))

	pending, err := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone)
	if err != nil {
		t.Fatal(err)
	}

	for i := range 5 {
		if _, err := e.svc.VerifyTOTP(ctx, pending.Token, "000000", phone.IP); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("wrong code %d: %v", i, err)
		}
	}

	// The fifth wrong code ended the pending session.
	if _, ok := e.store.sessions[pending.SessionID]; ok {
		t.Fatal("pending session survived 5 wrong codes")
	}

	again, err := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.VerifyTOTP(ctx, again.Token, "000000", phone.IP); !errors.Is(err, auth.ErrTooManyAttempts) {
		t.Fatalf("while locked out: %v", err)
	}
}

func TestPendingSessionExpires(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	key := e.enableTOTP(t, e.register(t))

	pending, err := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone)
	if err != nil {
		t.Fatal(err)
	}

	e.now = e.now.Add(auth.PendingLifetime + time.Second)
	code, _ := totp.Generate(totp.SHA1, key, totp.Step(e.now), totp.Digits)
	if _, err := e.svc.VerifyTOTP(ctx, pending.Token, code, phone.IP); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expired pending session verified: %v", err)
	}
}

func TestConfirmTOTPRejectsBadSetup(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.register(t)

	sha1Key, _ := totp.NewKey(totp.SHA1)
	for name, c := range map[string][2]string{
		"unknown algorithm": {totp.Secret(sha1Key), "MD5"},
		"not base32":        {"not base32!", ""},
		"wrong key length":  {totp.Secret(sha1Key), "SHA256"},
	} {
		if err := e.svc.ConfirmTOTP(ctx, principal(s), c[0], c[1], "123456"); !errors.Is(err, auth.ErrInvalidTOTPSetup) {
			t.Errorf("%s: %v", name, err)
		}
	}

	if _, err := e.svc.StartTOTP(ctx, s.UserID, "SHA512"); !errors.Is(err, auth.ErrInvalidTOTPSetup) {
		t.Fatalf("StartTOTP SHA512: %v", err)
	}

	if err := e.svc.DisableTOTP(ctx, principal(s), "tajna lozinka", "123456"); !errors.Is(err, auth.ErrTOTPNotEnabled) {
		t.Fatalf("disable when off: %v", err)
	}
}

func TestAuthenticateRejectsForeignTokens(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.register(t)

	other, _ := tokens.New(bytes.Repeat([]byte{8}, tokens.SeedSize), time.Minute)
	forged, _, _ := other.Issue(s.UserID.String(), s.SessionID.String())

	for name, tok := range map[string]string{"other key": forged, "garbage": "x.y.z", "empty": ""} {
		if _, err := e.svc.Authenticate(ctx, tok); !errors.Is(err, auth.ErrInvalidToken) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPurgeExpiredSessions(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	s := e.register(t)

	// A second sign-in on another device.
	if _, err := e.svc.Login(ctx, "ana@example.com", "tajna lozinka", phone); err != nil {
		t.Fatal(err)
	}

	if n, err := e.svc.PurgeExpiredSessions(ctx); err != nil || n != 0 {
		t.Fatalf("nothing expired yet: %d, %v", n, err)
	}

	e.now = e.now.Add(auth.SessionLifetime + time.Second)
	if n, err := e.svc.PurgeExpiredSessions(ctx); err != nil || n != 2 {
		t.Fatalf("purged %d, %v; want 2", n, err)
	}

	if _, err := e.svc.Authenticate(ctx, s.Token); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("purged session still works: %v", err)
	}
}
