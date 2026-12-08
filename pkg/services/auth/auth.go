// Package auth implements accounts, login with a password (Argon2id) and
// an optional TOTP code, and sessions.
//
// Login has two steps when TOTP is on. The password step creates an
// unverified session and returns a pending token that only the TOTP step
// accepts: an opaque "<session ID>.<secret>", not a JWT, so PowerSync
// (which only checks JWTs) can never accept it; a correct code verifies the session and returns a session
// token. Without TOTP the password step returns a verified session at
// once.
//
// A session is a row in the sessions table plus a short-lived JWT whose
// hash the row stores. The API checks the row on every request, so
// revoking a session takes effect at once; PowerSync only checks the JWT,
// so it stops accepting a revoked session when the JWT expires.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	"sitnis/pkg/ratelimit"
	"sitnis/pkg/repositories"
	invitesrepo "sitnis/pkg/repositories/invites"
	"sitnis/pkg/repositories/users"
	"sitnis/pkg/security/argon2id"
	"sitnis/pkg/security/seal"
	"sitnis/pkg/security/tokens"
	"sitnis/pkg/security/totp"
	"sitnis/pkg/services/email"
	"sitnis/pkg/services/invites"
	"sitnis/pkg/storage"
)

const (
	// Issuer names the account in authenticator apps.
	Issuer = "Sitniš"

	// SessionLifetime is how long a session lasts without a refresh.
	SessionLifetime = 30 * 24 * time.Hour

	// PendingLifetime is how long the TOTP step may take after the
	// password step; the unverified session expires with it.
	PendingLifetime = 5 * time.Minute

	// TokenLifetime is how long a session token is valid. It bounds how
	// long PowerSync, which cannot see revocations, accepts a revoked
	// session.
	TokenLifetime = 15 * time.Minute

	// SHA256Warning is shown when a user chooses SHA-256 for TOTP.
	SHA256Warning = "Use SHA-256 only if you know your authenticator app supports it; otherwise the codes will not work."
)

// DeletePhrase is what a user types to confirm deleting their account.
// It is compared after trimming spaces, ignoring case.
const DeletePhrase = "obriši moj nalog"

var (
	// ErrEmailTaken means an account with the email already exists.
	ErrEmailTaken = errors.New("email already registered")

	// ErrInvalidCredentials means the email, password or TOTP code is
	// wrong (or the code was already used). It does not say which.
	ErrInvalidCredentials = errors.New("invalid credentials")

	// ErrPendingToken means a token is shaped like a pending one from the
	// password step: it is only for the TOTP step, not other requests.
	ErrPendingToken = errors.New("pending token: complete the totp step")

	// ErrInvalidToken means a token is invalid, expired, superseded, or
	// its session no longer exists.
	ErrInvalidToken = errors.New("invalid token")

	// ErrTooManyAttempts means too many failed logins for the email.
	ErrTooManyAttempts = errors.New("too many failed login attempts")

	// ErrPasswordLength means a new password is too short or too long.
	ErrPasswordLength = argon2id.ErrPasswordLength

	// ErrSessionNotFound means the session does not exist or belongs to
	// someone else.
	ErrSessionNotFound = errors.New("session not found")

	// ErrTOTPAlreadyEnabled and ErrTOTPNotEnabled guard TOTP changes.
	ErrTOTPAlreadyEnabled = errors.New("totp already enabled")
	ErrTOTPNotEnabled     = errors.New("totp not enabled")

	// ErrInvalidInvite means a registration invite is missing, unknown,
	// used or revoked.
	ErrInvalidInvite = errors.New("invalid registration invite")

	// ErrTOTPRequired means two-factor is on and no code was sent.
	ErrTOTPRequired = errors.New("totp code required")

	// ErrInvalidTOTPCode means a code did not match during TOTP setup or
	// removal.
	ErrInvalidTOTPCode = errors.New("invalid totp code")

	// ErrInvalidTOTPSetup means the secret or algorithm sent back to
	// confirm TOTP is malformed.
	ErrInvalidTOTPSetup = errors.New("invalid totp secret or algorithm")

	// ErrConfirmationRequired is an account deletion without the typed
	// phrase DeletePhrase.
	ErrConfirmationRequired = errors.New("account deletion not confirmed")

	// ErrExportPending is an account deletion while a copy of the user's
	// data is still being compiled.
	ErrExportPending = errors.New("data export pending")

	// ErrGiveToNotMember is an account deletion handing the expenses to
	// someone outside the household, or to the user themself.
	ErrGiveToNotMember = errors.New("give_to is not another household member")
)

// Users reads accounts.
type Users interface {
	GetByID(ctx context.Context, id pgtype.UUID) (models.User, error)
	GetByEmail(ctx context.Context, email string) (models.User, error)
}

// Accounts creates a user, their credentials and default categories
// atomically.
type Accounts interface {
	Create(ctx context.Context, u models.User, a models.Auth, inviteHash []byte) error
	Upsert(ctx context.Context, u models.User, a models.Auth) error
}

// InviteChecker tells whether an invite is usable;
// *repositories/invites.Repository implements it.
type InviteChecker interface {
	Inviter(ctx context.Context, codeHash []byte) (string, error)
}

// Credentials persists password hashes and TOTP keys.
type Credentials interface {
	Get(ctx context.Context, userID pgtype.UUID) (models.Auth, error)
	SetPassword(ctx context.Context, userID pgtype.UUID, hash, salt []byte, params models.Argon2Params) error
	SetTOTP(ctx context.Context, userID pgtype.UUID, sealedKey []byte, algorithm string) error
	UseTOTPStep(ctx context.Context, userID pgtype.UUID, step int64) (bool, error)
}

// Sessions persists sessions.
type Sessions interface {
	Insert(ctx context.Context, s models.Session) error
	Get(ctx context.Context, id pgtype.UUID) (models.Session, error)
	// GetWithEmail is Get plus whether the user's address is verified.
	GetWithEmail(ctx context.Context, id pgtype.UUID) (models.Session, bool, error)
	// KnownDevice reports whether the user signed in on device before,
	// in a session other than except.
	KnownDevice(ctx context.Context, userID, device, except pgtype.UUID) (bool, error)
	Rotate(ctx context.Context, id pgtype.UUID, oldHash, newHash []byte, expiresAt time.Time, ip netip.Addr) (bool, error)
	Verify(ctx context.Context, id pgtype.UUID, oldHash, newHash []byte, expiresAt time.Time, ip netip.Addr) (bool, error)
	List(ctx context.Context, userID pgtype.UUID) ([]models.Session, error)
	Delete(ctx context.Context, userID, id pgtype.UUID) error
	DeleteOthers(ctx context.Context, userID, keep pgtype.UUID) (int64, error)
	DeleteExpired(ctx context.Context) (int64, error)
}

// Deps are the service's collaborators.
type Deps struct {
	Users    Users
	Accounts Accounts
	// Invites checks a registration invite before the password is hashed,
	// so bad codes cost nothing; Accounts.Create is what enforces it. Nil
	// skips the early check.
	Invites     InviteChecker
	Credentials Credentials
	Sessions    Sessions
	Tokens      *tokens.Signer
	// TOTPKeys seals TOTP secrets at rest.
	TOTPKeys *seal.Box
	// FailedLogins limits failed logins per email; nil uses 5 per 15
	// minutes.
	FailedLogins *ratelimit.Limiter
	// Argon2 are the parameters for new hashes; zero uses
	// models.DefaultArgon2Params.
	Argon2 models.Argon2Params
	// Now is the clock; nil uses time.Now.
	Now func() time.Time

	// Email queues mail. Nil, or one that is not Enabled, means the server
	// sends no email: addresses are not verified and nothing is mailed.
	Email email.Enqueuer
	// EmailTokens stores the one-time links mailed for verification,
	// password reset and address change; *repositories/auth.EmailTokens
	// implements it. Email is off without it.
	EmailTokens EmailTokens
	// EmailUsers changes and verifies addresses;
	// *repositories/users.Repository implements it. Email is off without
	// it.
	EmailUsers EmailUsers
	// Domains refuses disposable addresses at registration and address
	// change, with or without email; nil allows every address.
	Domains Domains

	// Deleter deletes accounts (DeleteAccount); nil refuses to.
	Deleter AccountDeleter
	// Files holds the users' files, which DeleteAccount deletes after the
	// account; nil leaves them.
	Files storage.Storage
	// Mail and MailRenderer send the confirmation of a deleted account at
	// once, as the outbox can't hold it; it isn't sent without them or
	// while Email is off.
	Mail         DirectMailer
	MailRenderer MailRenderer

	// Logger logs mail that could not be queued; nil uses slog.Default().
	Logger *slog.Logger
}

// MaxUserAgent caps the stored User-Agent header, in bytes.
const MaxUserAgent = 1024

// Client describes where a session is used from: the User-Agent header as
// sent and the client address.
type Client struct {
	UserAgent string
	IP        netip.Addr
	// DeviceID identifies the device signing in; invalid if unknown.
	DeviceID pgtype.UUID
}

// userAgent caps a header at MaxUserAgent bytes without splitting a
// UTF-8 sequence.
func userAgent(ua string) string {
	if len(ua) <= MaxUserAgent {
		return ua
	}

	ua = ua[:MaxUserAgent]
	for !utf8.ValidString(ua) {
		ua = ua[:len(ua)-1]
	}

	return ua
}

// Session is an issued session token.
type Session struct {
	UserID           pgtype.UUID
	SessionID        pgtype.UUID
	Token            string
	TokenExpiresAt   time.Time
	SessionExpiresAt time.Time
	// TOTPRequired means the session is not verified yet: Token is a
	// pending token for VerifyTOTP, and nothing else accepts it.
	TOTPRequired bool
}

// Principal is who a valid token belongs to.
type Principal struct {
	UserID    pgtype.UUID
	SessionID pgtype.UUID
	// EmailVerified is whether the user's address is verified. While the
	// server sends email (Service.EmailEnabled), unverified users may only
	// verify it (see pkg/app's gate).
	EmailVerified bool
}

// TOTPSetup is a new, not yet confirmed TOTP secret.
type TOTPSetup struct {
	Algorithm totp.Algorithm
	Secret    string
	URI       string
	// Warning must be shown to the user when non-empty.
	Warning string
}

// Service manages accounts, credentials and sessions.
type Service struct {
	d Deps

	dummyOnce sync.Once
	dummy     models.Auth

	// resendMinute and resendHour limit verification mails per user,
	// forgot limits reset mails per address.
	resendMinute, resendHour, forgot *ratelimit.Limiter
}

// New creates the service.
func New(d Deps) *Service {
	if d.Argon2 == (models.Argon2Params{}) {
		d.Argon2 = models.DefaultArgon2Params
	}

	if d.Now == nil {
		d.Now = time.Now
	}

	if d.FailedLogins == nil {
		d.FailedLogins = ratelimit.New(5, 15*time.Minute)
	}

	if d.Logger == nil {
		d.Logger = slog.Default()
	}

	return &Service{
		d:            d,
		resendMinute: ratelimit.New(1, time.Minute),
		resendHour:   ratelimit.New(5, time.Hour),
		forgot:       ratelimit.New(3, time.Hour),
	}
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func loginKey(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// Register creates an account with a password (Argon2id with a fresh salt)
// and default categories, using up a registration invite, and signs the
// new user in.
//
// Disposable addresses are refused first (ErrDisposableEmail). While the
// server sends email the new address is unverified: a verification link is
// mailed (a failure to queue it is logged; the user can ask again), and
// the session token lacks PowerSync's audience until it is verified.
func (s *Service) Register(ctx context.Context, email, displayName, password, invite string, c Client) (Session, error) {
	if s.disposable(email) {
		return Session{}, ErrDisposableEmail
	}

	if err := argon2id.CheckLength(password); err != nil {
		return Session{}, err
	}

	// Codes typed by hand may carry spaces around them.
	invite = strings.TrimSpace(invite)
	if invite == "" {
		return Session{}, ErrInvalidInvite
	}

	inviteHash := invites.Hash(invite)
	if s.d.Invites != nil {
		if _, err := s.d.Invites.Inviter(ctx, inviteHash); err != nil {
			if errors.Is(err, invitesrepo.ErrInvalid) {
				return Session{}, ErrInvalidInvite
			}

			return Session{}, err
		}
	}

	salt := argon2id.NewSalt()
	hash, err := argon2id.Hash(ctx, password, salt, s.d.Argon2)
	if err != nil {
		return Session{}, err
	}

	u := models.User{ID: models.NewID(), Email: email, DisplayName: displayName, EmailPrefs: models.AllEmailPrefs()}
	a := models.Auth{UserID: u.ID, PasswordHash: hash, PasswordSalt: salt, Argon2: s.d.Argon2}

	if err := s.d.Accounts.Create(ctx, u, a, inviteHash); err != nil {
		if errors.Is(err, users.ErrEmailTaken) {
			return Session{}, ErrEmailTaken
		}

		if errors.Is(err, invitesrepo.ErrInvalid) {
			return Session{}, ErrInvalidInvite
		}

		return Session{}, fmt.Errorf("creating the account: %w", err)
	}

	sess, err := s.newSession(ctx, u.ID, false, c)
	if err != nil {
		return Session{}, err
	}

	if s.EmailEnabled() {
		if err := s.sendVerification(ctx, u); err != nil {
			s.d.Logger.WarnContext(ctx, "queueing the verification mail", "user", u.ID.String(), "error", err)
		}
	}

	return sess, nil
}

// SeedUser creates or resets a demo account with a fixed ID for
// development seeds. The password is hashed with the current parameters
// and the TOTP key (nil for none) sealed with the configured key, so the
// seeded credentials always work. Existing sessions are left alone.
func (s *Service) SeedUser(ctx context.Context, u models.User, password string, totpKey []byte, algorithm totp.Algorithm) error {
	if err := argon2id.CheckLength(password); err != nil {
		return err
	}

	if totpKey != nil && len(totpKey) != algorithm.KeySize() {
		return fmt.Errorf("%w: a %s key must be %d bytes", ErrInvalidTOTPSetup, algorithm, algorithm.KeySize())
	}

	salt := argon2id.NewSalt()
	hash, err := argon2id.Hash(ctx, password, salt, s.d.Argon2)
	if err != nil {
		return err
	}

	a := models.Auth{UserID: u.ID, PasswordHash: hash, PasswordSalt: salt, Argon2: s.d.Argon2}
	if totpKey != nil {
		a.TOTPKey = s.d.TOTPKeys.Seal(totpKey, u.ID.Bytes[:])
		a.TOTPAlgorithm = string(algorithm)
	}

	err = s.d.Accounts.Upsert(ctx, u, a)
	if errors.Is(err, users.ErrEmailTaken) {
		return ErrEmailTaken
	}

	return err
}

// Login is the password step. Without TOTP it starts a verified session.
// With TOTP it starts an unverified one and returns a pending token
// (Session.TOTPRequired) for VerifyTOTP. Hashes made with outdated
// parameters are replaced. A sign-in on a device the user hasn't used
// before is mailed as a security alert.
func (s *Service) Login(ctx context.Context, email, password string, c Client) (Session, error) {
	key := loginKey(email)
	if s.d.FailedLogins.Blocked(key) {
		return Session{}, ErrTooManyAttempts
	}

	fail := func() (Session, error) {
		s.d.FailedLogins.Hit(key)
		return Session{}, ErrInvalidCredentials
	}

	u, err := s.d.Users.GetByEmail(ctx, email)
	if errors.Is(err, repositories.ErrNotFound) {
		// Spend the same time as for a real account, so the response
		// does not reveal whether the email is registered.
		_ = argon2id.Verify(ctx, password, s.dummyAuth(ctx))
		return fail()
	}

	if err != nil {
		return Session{}, err
	}

	creds, err := s.d.Credentials.Get(ctx, u.ID)
	if err != nil {
		return Session{}, err
	}

	if err := argon2id.Verify(ctx, password, creds); err != nil {
		if errors.Is(err, argon2id.ErrMismatch) {
			return fail()
		}

		return Session{}, err
	}

	if creds.NeedsRehash(s.d.Argon2) {
		if err := s.setPassword(ctx, u.ID, password); err != nil {
			return Session{}, fmt.Errorf("rehashing the password: %w", err)
		}
	}

	s.d.FailedLogins.Reset(key)

	if creds.TOTPEnabled() {
		return s.newPendingSession(ctx, u.ID, c)
	}

	sess, err := s.newSession(ctx, u.ID, u.EmailVerified(), c)
	if err != nil {
		return Session{}, err
	}

	s.alertNewDevice(ctx, u, sess.SessionID, c)

	return sess, nil
}

// totpKey counts failed TOTP steps per user, separately from passwords.
func totpKey(userID pgtype.UUID) string {
	return "totp:" + userID.String()
}

// VerifyTOTP is the second login step: it checks a code for the session a
// pending token belongs to and, if it matches, verifies the session and
// returns a session token. Too many wrong codes end the session.
func (s *Service) VerifyTOTP(ctx context.Context, pendingToken, code string, ip netip.Addr) (Session, error) {
	sess, err := s.pendingSession(ctx, pendingToken)
	if err != nil {
		return Session{}, err
	}

	key := totpKey(sess.UserID)
	if s.d.FailedLogins.Blocked(key) {
		_ = s.d.Sessions.Delete(ctx, sess.UserID, sess.ID)
		return Session{}, ErrTooManyAttempts
	}

	creds, err := s.d.Credentials.Get(ctx, sess.UserID)
	if err != nil {
		return Session{}, err
	}

	ok := false
	if creds.TOTPEnabled() {
		if ok, err = s.checkTOTP(ctx, creds, code); err != nil {
			return Session{}, err
		}
	}

	if !ok {
		s.d.FailedLogins.Hit(key)
		if s.d.FailedLogins.Blocked(key) {
			_ = s.d.Sessions.Delete(ctx, sess.UserID, sess.ID)
		}

		return Session{}, ErrInvalidCredentials
	}

	s.d.FailedLogins.Reset(key)

	u, err := s.d.Users.GetByID(ctx, sess.UserID)
	if err != nil {
		return Session{}, err
	}

	token, tokenExp, err := s.issue(sess.UserID, sess.ID, u.EmailVerified())
	if err != nil {
		return Session{}, err
	}

	exp := s.d.Now().Add(SessionLifetime)
	verified, err := s.d.Sessions.Verify(ctx, sess.ID, sess.TokenHash, tokenHash(token), exp, ip)
	if err != nil {
		return Session{}, err
	}

	if !verified {
		// The session expired, was revoked, or another request verified
		// it first.
		return Session{}, ErrInvalidToken
	}

	if !ip.IsValid() {
		ip = sess.IP
	}

	s.alertNewDevice(ctx, u, sess.ID, Client{UserAgent: sess.UserAgent, IP: ip, DeviceID: sess.DeviceID})

	return Session{UserID: sess.UserID, SessionID: sess.ID, Token: token, TokenExpiresAt: tokenExp, SessionExpiresAt: exp}, nil
}

// dummyAuth is a hash of a password nobody has, made once with the
// current parameters.
func (s *Service) dummyAuth(ctx context.Context) models.Auth {
	s.dummyOnce.Do(func() {
		salt := argon2id.NewSalt()
		hash, _ := argon2id.Hash(ctx, "sitnis dummy password", salt, s.d.Argon2)
		s.dummy = models.Auth{PasswordHash: hash, PasswordSalt: salt, Argon2: s.d.Argon2}
	})

	return s.dummy
}

// checkTOTP verifies a code and marks its step used; a reused code fails.
func (s *Service) checkTOTP(ctx context.Context, creds models.Auth, code string) (bool, error) {
	key, err := s.d.TOTPKeys.Open(creds.TOTPKey, creds.UserID.Bytes[:])
	if err != nil {
		return false, fmt.Errorf("opening the TOTP key: %w", err)
	}

	step, ok := totp.Verify(totp.Algorithm(creds.TOTPAlgorithm), key, code, s.d.Now())
	if !ok {
		return false, nil
	}

	return s.d.Credentials.UseTOTPStep(ctx, creds.UserID, step)
}

func (s *Service) setPassword(ctx context.Context, userID pgtype.UUID, password string) error {
	salt := argon2id.NewSalt()
	hash, err := argon2id.Hash(ctx, password, salt, s.d.Argon2)
	if err != nil {
		return err
	}

	return s.d.Credentials.SetPassword(ctx, userID, hash, salt, s.d.Argon2)
}

// issue signs a session token. While the server sends email, a user whose
// address is unverified gets an API-only token, which PowerSync refuses;
// Refresh after verifying gives a full one.
func (s *Service) issue(userID, sessionID pgtype.UUID, emailVerified bool) (string, time.Time, error) {
	if s.EmailEnabled() && !emailVerified {
		return s.d.Tokens.Issue(userID.String(), sessionID.String(), tokens.APIOnly())
	}

	return s.d.Tokens.Issue(userID.String(), sessionID.String())
}

// newSession starts a verified session.
func (s *Service) newSession(ctx context.Context, userID pgtype.UUID, emailVerified bool, c Client) (Session, error) {
	id := models.NewID()

	token, tokenExp, err := s.issue(userID, id, emailVerified)
	if err != nil {
		return Session{}, err
	}

	return s.insertSession(ctx, id, userID, token, tokenExp, s.d.Now().Add(SessionLifetime), true, c)
}

// newPendingSession starts an unverified session that expires with its
// pending token unless the TOTP step verifies it.
func (s *Service) newPendingSession(ctx context.Context, userID pgtype.UUID, c Client) (Session, error) {
	id := models.NewID()
	exp := s.d.Now().Add(PendingLifetime)

	return s.insertSession(ctx, id, userID, pendingToken(id), exp, exp, false, c)
}

// pendingSecretSize is the length of a pending token's random part.
const pendingSecretSize = 32

// pendingToken is "<session ID>.<secret>": 32 random bytes, base64url.
// Only its SHA-256 is stored. It is deliberately not a JWT, so PowerSync
// cannot accept it.
func pendingToken(sessionID pgtype.UUID) string {
	secret := make([]byte, pendingSecretSize)
	_, _ = rand.Read(secret) // never fails (Go 1.24+)

	return sessionID.String() + "." + base64.RawURLEncoding.EncodeToString(secret)
}

// parsePending returns the session ID of a well-formed pending token.
// It checks the shape only; the stored hash decides whether it is valid.
func parsePending(token string) (pgtype.UUID, bool) {
	idPart, secret, ok := strings.Cut(token, ".")
	if !ok || base64.RawURLEncoding.DecodedLen(len(secret)) != pendingSecretSize {
		return pgtype.UUID{}, false
	}

	if b, err := base64.RawURLEncoding.DecodeString(secret); err != nil || len(b) != pendingSecretSize {
		return pgtype.UUID{}, false
	}

	var id pgtype.UUID
	if id.Scan(idPart) != nil || !id.Valid {
		return pgtype.UUID{}, false
	}

	return id, true
}

// pendingSession loads the unverified, unexpired session a pending token
// belongs to, checking the token against the stored hash.
func (s *Service) pendingSession(ctx context.Context, token string) (models.Session, error) {
	id, ok := parsePending(token)
	if !ok {
		return models.Session{}, ErrInvalidToken
	}

	sess, err := s.d.Sessions.Get(ctx, id)
	if errors.Is(err, repositories.ErrNotFound) {
		return models.Session{}, ErrInvalidToken
	}

	if err != nil {
		return models.Session{}, err
	}

	if sess.Verified ||
		subtle.ConstantTimeCompare(sess.TokenHash, tokenHash(token)) != 1 ||
		!s.d.Now().Before(sess.ExpiresAt) {
		return models.Session{}, ErrInvalidToken
	}

	return sess, nil
}

func (s *Service) insertSession(ctx context.Context, id, userID pgtype.UUID, token string, tokenExp, exp time.Time, verified bool, c Client) (Session, error) {
	err := s.d.Sessions.Insert(ctx, models.Session{
		ID: id, UserID: userID, TokenHash: tokenHash(token),
		UserAgent: userAgent(c.UserAgent), IP: c.IP, ExpiresAt: exp, Verified: verified, DeviceID: c.DeviceID,
	})
	if err != nil {
		return Session{}, fmt.Errorf("storing the session: %w", err)
	}

	return Session{
		UserID: userID, SessionID: id, Token: token,
		TokenExpiresAt: tokenExp, SessionExpiresAt: exp, TOTPRequired: !verified,
	}, nil
}

// session loads the session a token names and checks it is the current
// token of a live, verified session for the token's user. It also reports
// whether the user's email address is verified.
func (s *Service) session(ctx context.Context, token string, c tokens.Claims) (models.Session, bool, error) {
	var sid, sub pgtype.UUID
	if sid.Scan(c.SessionID) != nil || sub.Scan(c.Subject) != nil {
		return models.Session{}, false, ErrInvalidToken
	}

	sess, emailVerified, err := s.d.Sessions.GetWithEmail(ctx, sid)
	if errors.Is(err, repositories.ErrNotFound) {
		return models.Session{}, false, ErrInvalidToken
	}

	if err != nil {
		return models.Session{}, false, err
	}

	if !sess.Verified || sess.UserID != sub ||
		subtle.ConstantTimeCompare(sess.TokenHash, tokenHash(token)) != 1 ||
		!s.d.Now().Before(sess.ExpiresAt) {
		return models.Session{}, false, ErrInvalidToken
	}

	return sess, emailVerified, nil
}

// Authenticate checks a token for an API request: a valid, unexpired JWT
// that is the current token of a live session.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	c, err := s.d.Tokens.Verify(token)
	if err != nil {
		if _, ok := parsePending(token); ok {
			return Principal{}, ErrPendingToken
		}

		return Principal{}, ErrInvalidToken
	}

	sess, emailVerified, err := s.session(ctx, token, c)
	if err != nil {
		return Principal{}, err
	}

	return Principal{UserID: sess.UserID, SessionID: sess.ID, EmailVerified: emailVerified}, nil
}

// Refresh exchanges a session's current token, even an expired one, for a
// new one and extends the session. An older, already replaced token is
// rejected. The new token carries PowerSync's audience only once the
// address is verified (while the server sends email).
func (s *Service) Refresh(ctx context.Context, token string, ip netip.Addr) (Session, error) {
	c, err := s.d.Tokens.VerifyIgnoringExpiry(token)
	if err != nil {
		return Session{}, ErrInvalidToken
	}

	sess, emailVerified, err := s.session(ctx, token, c)
	if err != nil {
		return Session{}, err
	}

	newToken, tokenExp, err := s.issue(sess.UserID, sess.ID, emailVerified)
	if err != nil {
		return Session{}, err
	}

	exp := s.d.Now().Add(SessionLifetime)
	ok, err := s.d.Sessions.Rotate(ctx, sess.ID, sess.TokenHash, tokenHash(newToken), exp, ip)
	if err != nil {
		return Session{}, err
	}

	if !ok {
		// Another refresh with the same token won the race.
		return Session{}, ErrInvalidToken
	}

	return Session{UserID: sess.UserID, SessionID: sess.ID, Token: newToken, TokenExpiresAt: tokenExp, SessionExpiresAt: exp}, nil
}

// Logout ends the current session.
func (s *Service) Logout(ctx context.Context, p Principal) error {
	return s.RevokeSession(ctx, p.UserID, p.SessionID)
}

// Sessions lists a user's live sessions.
func (s *Service) Sessions(ctx context.Context, userID pgtype.UUID) ([]models.Session, error) {
	return s.d.Sessions.List(ctx, userID)
}

// RevokeSession ends one of the user's sessions.
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID pgtype.UUID) error {
	err := s.d.Sessions.Delete(ctx, userID, sessionID)
	if errors.Is(err, repositories.ErrNotFound) {
		return ErrSessionNotFound
	}

	return err
}

// RevokeOtherSessions ends every session of the user except the current
// one and returns how many were ended.
func (s *Service) RevokeOtherSessions(ctx context.Context, p Principal) (int64, error) {
	return s.d.Sessions.DeleteOthers(ctx, p.UserID, p.SessionID)
}

// PurgeExpiredSessions deletes sessions past their expiry, unfinished
// two-factor sign-ins included, and reports how many. Expired sessions
// already authorize nothing; this keeps the table from growing.
func (s *Service) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	return s.d.Sessions.DeleteExpired(ctx)
}

// ChangePassword replaces the password after checking the current one
// and, when two-factor is on, a code (ErrTOTPRequired without one), ends
// the user's other sessions and mails a security alert.
func (s *Service) ChangePassword(ctx context.Context, p Principal, current, next, code string) error {
	if err := argon2id.CheckLength(next); err != nil {
		return err
	}

	if err := s.verifyPassword(ctx, p.UserID, current); err != nil {
		return err
	}

	// With two-factor on, the password alone isn't enough.
	creds, err := s.d.Credentials.Get(ctx, p.UserID)
	if err != nil {
		return err
	}

	if creds.TOTPEnabled() {
		if strings.TrimSpace(code) == "" {
			return ErrTOTPRequired
		}

		ok, err := s.checkTOTP(ctx, creds, code)
		if err != nil {
			return err
		}

		if !ok {
			return ErrInvalidTOTPCode
		}
	}

	if err := s.setPassword(ctx, p.UserID, next); err != nil {
		return err
	}

	if _, err := s.RevokeOtherSessions(ctx, p); err != nil {
		return err
	}

	s.alert(ctx, p.UserID, mailer.SecurityPasswordChanged)

	return nil
}

func (s *Service) verifyPassword(ctx context.Context, userID pgtype.UUID, password string) error {
	creds, err := s.d.Credentials.Get(ctx, userID)
	if err != nil {
		return err
	}

	if err := argon2id.Verify(ctx, password, creds); err != nil {
		if errors.Is(err, argon2id.ErrMismatch) {
			return ErrInvalidCredentials
		}

		return err
	}

	return nil
}

// StartTOTP returns a new secret for the user to add to an authenticator
// app. algorithm is "SHA1" (the default, also for "") or "SHA256". Nothing
// is stored until ConfirmTOTP.
func (s *Service) StartTOTP(ctx context.Context, userID pgtype.UUID, algorithm string) (TOTPSetup, error) {
	alg, err := totp.ParseAlgorithm(algorithm)
	if err != nil {
		return TOTPSetup{}, ErrInvalidTOTPSetup
	}

	creds, err := s.d.Credentials.Get(ctx, userID)
	if err != nil {
		return TOTPSetup{}, err
	}

	if creds.TOTPEnabled() {
		return TOTPSetup{}, ErrTOTPAlreadyEnabled
	}

	u, err := s.d.Users.GetByID(ctx, userID)
	if err != nil {
		return TOTPSetup{}, err
	}

	key, err := totp.NewKey(alg)
	if err != nil {
		return TOTPSetup{}, err
	}

	setup := TOTPSetup{Algorithm: alg, Secret: totp.Secret(key), URI: totp.URI(Issuer, u.Email, key, alg)}
	if alg == totp.SHA256 {
		setup.Warning = SHA256Warning
	}

	return setup, nil
}

// ConfirmTOTP turns TOTP on once the user proves their app produces
// correct codes for the secret from StartTOTP, ends their other sessions
// and mails a security alert.
func (s *Service) ConfirmTOTP(ctx context.Context, p Principal, secret, algorithm, code string) error {
	alg, err := totp.ParseAlgorithm(algorithm)
	if err != nil {
		return ErrInvalidTOTPSetup
	}

	key, err := totp.ParseSecret(secret)
	if err != nil || len(key) != alg.KeySize() {
		return ErrInvalidTOTPSetup
	}

	creds, err := s.d.Credentials.Get(ctx, p.UserID)
	if err != nil {
		return err
	}

	if creds.TOTPEnabled() {
		return ErrTOTPAlreadyEnabled
	}

	step, ok := totp.Verify(alg, key, code, s.d.Now())
	if !ok {
		return ErrInvalidTOTPCode
	}

	sealed := s.d.TOTPKeys.Seal(key, p.UserID.Bytes[:])
	if err := s.d.Credentials.SetTOTP(ctx, p.UserID, sealed, string(alg)); err != nil {
		return err
	}

	// The confirming code may not be used again to log in.
	if _, err := s.d.Credentials.UseTOTPStep(ctx, p.UserID, step); err != nil {
		return err
	}

	if _, err := s.RevokeOtherSessions(ctx, p); err != nil {
		return err
	}

	s.alert(ctx, p.UserID, mailer.SecurityTOTPEnabled)

	return nil
}

// DisableTOTP turns TOTP off after checking the password and a current
// code, ends the user's other sessions and mails a security alert.
func (s *Service) DisableTOTP(ctx context.Context, p Principal, password, code string) error {
	creds, err := s.d.Credentials.Get(ctx, p.UserID)
	if err != nil {
		return err
	}

	if !creds.TOTPEnabled() {
		return ErrTOTPNotEnabled
	}

	if err := s.verifyPassword(ctx, p.UserID, password); err != nil {
		return err
	}

	ok, err := s.checkTOTP(ctx, creds, code)
	if err != nil {
		return err
	}

	if !ok {
		return ErrInvalidTOTPCode
	}

	if err := s.d.Credentials.SetTOTP(ctx, p.UserID, nil, ""); err != nil {
		return err
	}

	if _, err := s.RevokeOtherSessions(ctx, p); err != nil {
		return err
	}

	s.alert(ctx, p.UserID, mailer.SecurityTOTPDisabled)

	return nil
}
