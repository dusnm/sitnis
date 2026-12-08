package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	authrepo "sitnis/pkg/repositories/auth"
	"sitnis/pkg/repositories/users"
	"sitnis/pkg/security/argon2id"
	"sitnis/pkg/services/email"
	"sitnis/pkg/useragent"
)

// How long mailed links work.
const (
	VerifyLinkLifetime = 48 * time.Hour
	ResetLinkLifetime  = time.Hour
	ChangeLinkLifetime = 24 * time.Hour
)

// EmailTokens stores mailed one-time links' tokens (hashed);
// *repositories/auth.EmailTokens implements it.
type EmailTokens interface {
	// Issue stores a token and revokes the user's unused ones of the same
	// purpose.
	Issue(ctx context.Context, t authrepo.EmailToken) (pgtype.UUID, error)
	// Find returns an unused, unexpired token without using it up.
	Find(ctx context.Context, hash []byte, purpose models.EmailTokenPurpose) (authrepo.EmailToken, error)
	// Use atomically marks an unused, unexpired token used and returns it.
	Use(ctx context.Context, hash []byte, purpose models.EmailTokenPurpose) (authrepo.EmailToken, error)
}

// EmailUsers changes and verifies addresses; *repositories/users.Repository
// implements it.
type EmailUsers interface {
	// SetEmail changes the address and marks it verified
	// (users.ErrEmailTaken when someone has it).
	SetEmail(ctx context.Context, id pgtype.UUID, email string) error
	// MarkVerified marks the address verified if it is still email.
	MarkVerified(ctx context.Context, id pgtype.UUID, email string) error
}

// Domains tells disposable-mail addresses apart;
// *emaildomains.Checker implements it.
type Domains interface {
	Disposable(email string) bool
}

// EmailEnabled reports whether the server sends email: addresses must
// then be verified, and passwords can be reset by email.
func (s *Service) EmailEnabled() bool {
	return s.d.Email != nil && s.d.Email.Enabled() && s.d.EmailTokens != nil && s.d.EmailUsers != nil
}

func (s *Service) disposable(address string) bool {
	return s.d.Domains != nil && s.d.Domains.Disposable(address)
}

// emailTokenSize is the length of a mailed token's random part.
const emailTokenSize = 32

// newEmailToken returns a token for a link (32 random bytes, base64url)
// and its SHA-256, which is all that is stored.
func newEmailToken() (string, []byte) {
	b := make([]byte, emailTokenSize)
	_, _ = rand.Read(b) // never fails (Go 1.24+)

	token := base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(token))

	return token, sum[:]
}

// emailTokenHash hashes a token from a link, or returns nil for one that
// can't be ours, so it is never looked up.
func emailTokenHash(token string) []byte {
	token = strings.TrimSpace(token)
	if b, err := base64.RawURLEncoding.DecodeString(token); err != nil || len(b) != emailTokenSize {
		return nil
	}

	sum := sha256.Sum256([]byte(token))

	return sum[:]
}

// issueToken stores a new link token for the user, revoking older ones of
// the purpose, and returns it with its row ID.
func (s *Service) issueToken(ctx context.Context, userID pgtype.UUID, purpose models.EmailTokenPurpose, address string, lifetime time.Duration) (string, pgtype.UUID, error) {
	token, hash := newEmailToken()

	id, err := s.d.EmailTokens.Issue(ctx, authrepo.EmailToken{
		UserID: userID, Purpose: purpose, Hash: hash, Email: address, ExpiresAt: s.d.Now().Add(lifetime),
	})
	if err != nil {
		return "", pgtype.UUID{}, fmt.Errorf("storing the link: %w", err)
	}

	return token, id, nil
}

// useToken uses up a link's token of a purpose; unknown, expired and used
// ones are ErrInvalidEmailToken.
func (s *Service) useToken(ctx context.Context, token string, purpose models.EmailTokenPurpose) (authrepo.EmailToken, error) {
	return s.tokenLookup(ctx, token, purpose, true)
}

// findToken is useToken without using the token up.
func (s *Service) findToken(ctx context.Context, token string, purpose models.EmailTokenPurpose) (authrepo.EmailToken, error) {
	return s.tokenLookup(ctx, token, purpose, false)
}

func (s *Service) tokenLookup(ctx context.Context, token string, purpose models.EmailTokenPurpose, use bool) (authrepo.EmailToken, error) {
	hash := emailTokenHash(token)
	if hash == nil || s.d.EmailTokens == nil {
		return authrepo.EmailToken{}, ErrInvalidEmailToken
	}

	lookup := s.d.EmailTokens.Find
	if use {
		lookup = s.d.EmailTokens.Use
	}

	t, err := lookup(ctx, hash, purpose)
	if errors.Is(err, repositories.ErrNotFound) {
		return authrepo.EmailToken{}, ErrInvalidEmailToken
	}

	return t, err
}

// enqueue queues a mail, mapping email.ErrDisabled to ErrEmailDisabled.
func (s *Service) enqueue(ctx context.Context, u models.User, m email.Mail) error {
	err := s.d.Email.Enqueue(ctx, u, m)
	if errors.Is(err, email.ErrDisabled) {
		return ErrEmailDisabled
	}

	return err
}

// logMailError logs a mail that could not be queued; the action it is
// about still succeeds.
func (s *Service) logMailError(ctx context.Context, kind models.EmailKind, userID pgtype.UUID, err error) {
	if err == nil || errors.Is(err, ErrEmailDisabled) {
		return
	}

	s.d.Logger.WarnContext(ctx, "queueing a mail", "kind", string(kind), "user", userID.String(), "error", err)
}

func validFor(d time.Duration) string {
	switch h := int(d / time.Hour); {
	case h == 1:
		return "1 sat"
	case h%10 >= 2 && h%10 <= 4 && (h%100 < 12 || h%100 > 14):
		return fmt.Sprintf("%d sata", h)
	default:
		return fmt.Sprintf("%d sati", h)
	}
}

// sendVerification mails u a new verification link.
func (s *Service) sendVerification(ctx context.Context, u models.User) error {
	token, id, err := s.issueToken(ctx, u.ID, models.TokenVerify, u.Email, VerifyLinkLifetime)
	if err != nil {
		return err
	}

	return s.enqueue(ctx, u, email.Mail{
		Kind:    models.EmailVerify,
		TokenID: id,
		Data: &mailer.VerifyData{
			URL:      s.d.Email.Link("/verify-email?token=" + token),
			ValidFor: validFor(VerifyLinkLifetime),
		},
	})
}

// VerifyEmail verifies an address with the token from a verification link
// and returns the address. A link to an address the user has since
// changed, or an unknown, expired or used one, is ErrInvalidEmailToken. It
// works signed in or out, and whether or not the server sends email.
func (s *Service) VerifyEmail(ctx context.Context, token string) (string, error) {
	t, err := s.useToken(ctx, token, models.TokenVerify)
	if err != nil {
		return "", err
	}

	if s.d.EmailUsers == nil {
		return "", ErrInvalidEmailToken
	}

	err = s.d.EmailUsers.MarkVerified(ctx, t.UserID, t.Email)
	if errors.Is(err, repositories.ErrNotFound) {
		return "", ErrInvalidEmailToken
	}

	if err != nil {
		return "", err
	}

	return t.Email, nil
}

// ResendVerification mails the user a new verification link, revoking the
// previous one. It reports false, doing nothing, when the address is
// already verified. At most one a minute and five an hour per user
// (ErrEmailRateLimited); ErrEmailDisabled when the server sends no email.
func (s *Service) ResendVerification(ctx context.Context, userID pgtype.UUID) (bool, error) {
	if !s.EmailEnabled() {
		return false, ErrEmailDisabled
	}

	u, err := s.d.Users.GetByID(ctx, userID)
	if err != nil {
		return false, err
	}

	if u.EmailVerified() {
		return false, nil
	}

	key := userID.String()
	if s.resendMinute.Blocked(key) || s.resendHour.Blocked(key) {
		return false, ErrEmailRateLimited
	}

	s.resendMinute.Hit(key)
	s.resendHour.Hit(key)

	if err := s.sendVerification(ctx, u); err != nil {
		return false, err
	}

	return true, nil
}

// ForgotPassword mails a password reset link to the account with the
// address, if there is one and its address is verified. It says nothing
// about whether there is: nil either way, except ErrEmailDisabled when the
// server sends no email and ErrEmailRateLimited after three requests for
// the address in an hour. A mail that can't be queued is logged.
func (s *Service) ForgotPassword(ctx context.Context, address string) error {
	if !s.EmailEnabled() {
		return ErrEmailDisabled
	}

	if !s.forgot.Allow(loginKey(address)) {
		return ErrEmailRateLimited
	}

	u, err := s.d.Users.GetByEmail(ctx, address)
	if errors.Is(err, repositories.ErrNotFound) {
		return nil
	}

	if err != nil {
		return err
	}

	// Only an address the user proved they read may take the account over.
	if !u.EmailVerified() {
		return nil
	}

	token, id, err := s.issueToken(ctx, u.ID, models.TokenReset, u.Email, ResetLinkLifetime)
	if err != nil {
		s.logMailError(ctx, models.EmailReset, u.ID, err)
		return nil
	}

	s.logMailError(ctx, models.EmailReset, u.ID, s.enqueue(ctx, u, email.Mail{
		Kind:    models.EmailReset,
		TokenID: id,
		Data: &mailer.ResetData{
			URL:      s.d.Email.Link("/reset-password?token=" + token),
			ValidFor: validFor(ResetLinkLifetime),
		},
	}))

	return nil
}

// ResetPassword sets a new password with the token from a reset link. With
// two-factor on, a current code is needed too (ErrTOTPRequired without one,
// ErrInvalidCredentials for a wrong one; the link stays usable until it
// works), so a mailbox alone can't take an account over. All the user's
// sessions end, and a notice is mailed (regardless of preferences).
func (s *Service) ResetPassword(ctx context.Context, token, password, code string, ip netip.Addr) error {
	if err := argon2id.CheckLength(password); err != nil {
		return err
	}

	t, err := s.findToken(ctx, token, models.TokenReset)
	if err != nil {
		return err
	}

	u, err := s.d.Users.GetByID(ctx, t.UserID)
	if errors.Is(err, repositories.ErrNotFound) {
		return ErrInvalidEmailToken
	}

	if err != nil {
		return err
	}

	// A link sent before the address changed is stale.
	if !strings.EqualFold(u.Email, t.Email) {
		return ErrInvalidEmailToken
	}

	creds, err := s.d.Credentials.Get(ctx, u.ID)
	if err != nil {
		return err
	}

	if creds.TOTPEnabled() {
		if strings.TrimSpace(code) == "" {
			return ErrTOTPRequired
		}

		key := totpKey(u.ID)
		if s.d.FailedLogins.Blocked(key) {
			return ErrTooManyAttempts
		}

		ok, err := s.checkTOTP(ctx, creds, code)
		if err != nil {
			return err
		}

		if !ok {
			s.d.FailedLogins.Hit(key)
			return ErrInvalidCredentials
		}

		s.d.FailedLogins.Reset(key)
	}

	// Use the link up only now, atomically: of two requests with it, one
	// sets the password.
	if _, err := s.useToken(ctx, token, models.TokenReset); err != nil {
		return err
	}

	if err := s.setPassword(ctx, u.ID, password); err != nil {
		return err
	}

	if _, err := s.d.Sessions.DeleteOthers(ctx, u.ID, pgtype.UUID{}); err != nil {
		return fmt.Errorf("ending the sessions: %w", err)
	}

	s.d.FailedLogins.Reset(loginKey(u.Email))

	data := &mailer.PasswordChangedData{When: s.d.Now()}
	if ip.IsValid() {
		data.IP = ip.String()
	}

	s.logMailError(ctx, models.EmailPasswordChanged, u.ID,
		s.enqueue(ctx, u, email.Mail{Kind: models.EmailPasswordChanged, Data: data}))

	return nil
}

// RequestEmailChange asks to change the user's address after checking
// their password: a confirmation link goes to the new address and a notice
// to the current one. The address changes only when the link is opened
// (ConfirmEmailChange). Errors: ErrEmailDisabled, ErrDisposableEmail,
// ErrInvalidCredentials, ErrSameEmail, ErrEmailTaken.
func (s *Service) RequestEmailChange(ctx context.Context, p Principal, newEmail, password string) error {
	if !s.EmailEnabled() {
		return ErrEmailDisabled
	}

	newEmail = strings.TrimSpace(newEmail)
	if s.disposable(newEmail) {
		return ErrDisposableEmail
	}

	if err := s.verifyPassword(ctx, p.UserID, password); err != nil {
		return err
	}

	u, err := s.d.Users.GetByID(ctx, p.UserID)
	if err != nil {
		return err
	}

	if strings.EqualFold(u.Email, newEmail) {
		return ErrSameEmail
	}

	if _, err := s.d.Users.GetByEmail(ctx, newEmail); err == nil {
		return ErrEmailTaken
	} else if !errors.Is(err, repositories.ErrNotFound) {
		return err
	}

	token, id, err := s.issueToken(ctx, u.ID, models.TokenChange, newEmail, ChangeLinkLifetime)
	if err != nil {
		return err
	}

	if err := s.enqueue(ctx, u, email.Mail{
		Kind:    models.EmailChangeConfirm,
		To:      newEmail,
		TokenID: id,
		Data: &mailer.ChangeConfirmData{
			URL:      s.d.Email.Link("/confirm-email?token=" + token),
			NewEmail: newEmail,
			ValidFor: validFor(ChangeLinkLifetime),
		},
	}); err != nil {
		return err
	}

	s.logMailError(ctx, models.EmailChangeNotice, u.ID, s.enqueue(ctx, u, email.Mail{
		Kind: models.EmailChangeNotice,
		Data: &mailer.ChangeNoticeData{NewEmail: newEmail, When: s.d.Now()},
	}))

	return nil
}

// ConfirmEmailChange changes the address with the token from an
// address-change link, marks it verified, and returns it. The user's other
// sessions end; current, when it is the same user's session (the request
// may come signed in, signed in as someone else, or signed out), is kept.
// ErrEmailTaken when someone took the address meanwhile;
// ErrInvalidEmailToken for an unknown, expired or used link.
func (s *Service) ConfirmEmailChange(ctx context.Context, token string, current *Principal) (string, error) {
	t, err := s.useToken(ctx, token, models.TokenChange)
	if err != nil {
		return "", err
	}

	if s.d.EmailUsers == nil {
		return "", ErrInvalidEmailToken
	}

	err = s.d.EmailUsers.SetEmail(ctx, t.UserID, t.Email)
	if errors.Is(err, users.ErrEmailTaken) {
		return "", ErrEmailTaken
	}

	if errors.Is(err, repositories.ErrNotFound) {
		return "", ErrInvalidEmailToken
	}

	if err != nil {
		return "", err
	}

	var keep pgtype.UUID
	if current != nil && current.UserID == t.UserID {
		keep = current.SessionID
	}

	if _, err := s.d.Sessions.DeleteOthers(ctx, t.UserID, keep); err != nil {
		return "", fmt.Errorf("ending the other sessions: %w", err)
	}

	return t.Email, nil
}

// alert mails the user a security alert, if the server sends email (the
// email service skips it for users who turned security alerts off).
// Failures are logged, never returned.
func (s *Service) alert(ctx context.Context, userID pgtype.UUID, event mailer.SecurityEvent) {
	if !s.EmailEnabled() {
		return
	}

	u, err := s.d.Users.GetByID(ctx, userID)
	if err != nil {
		s.logMailError(ctx, models.EmailSecurity, userID, err)
		return
	}

	s.sendAlert(ctx, u, &mailer.SecurityData{Event: event})
}

func (s *Service) sendAlert(ctx context.Context, u models.User, data *mailer.SecurityData) {
	data.When = s.d.Now()
	data.SessionsURL = s.d.Email.Link("/settings#sesije")

	s.logMailError(ctx, models.EmailSecurity, u.ID,
		s.enqueue(ctx, u, email.Mail{Kind: models.EmailSecurity, Data: data}))
}

// alertNewDevice mails a security alert when the user signed in (session)
// on a device they haven't used before: no other session of theirs has its
// ID and they keep no interface settings for it. Users who would not get
// the alert (alerts off, address unverified) cost no query.
func (s *Service) alertNewDevice(ctx context.Context, u models.User, session pgtype.UUID, c Client) {
	if !s.EmailEnabled() || !u.EmailVerified() || !u.EmailPrefs.Wants(models.EmailSecurity) {
		return
	}

	if c.DeviceID.Valid {
		known, err := s.d.Sessions.KnownDevice(ctx, u.ID, c.DeviceID, session)
		if err != nil {
			s.logMailError(ctx, models.EmailSecurity, u.ID, fmt.Errorf("looking the device up: %w", err))
			return
		}

		if known {
			return
		}
	}

	data := &mailer.SecurityData{Event: mailer.SecurityNewSignIn}
	if c.UserAgent != "" {
		data.Device = useragent.Describe(c.UserAgent).Label()
	}

	if c.IP.IsValid() {
		data.IP = c.IP.String()
	}

	s.sendAlert(ctx, u, data)
}
