package email

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	emailrepo "sitnis/pkg/repositories/email"
	"sitnis/pkg/storage"
)

// Store is the outbox; *repositories/email.Repository implements it.
type Store interface {
	Insert(ctx context.Context, q emailrepo.Queued) (pgtype.UUID, error)
	EnsureUnsubscribeToken(ctx context.Context, userID pgtype.UUID, candidate string) (string, error)

	Claim(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]emailrepo.Queued, error)
	Release(ctx context.Context, ids []pgtype.UUID, now time.Time) error
	TokenUsable(ctx context.Context, tokenID pgtype.UUID, now time.Time) (bool, error)
	MarkSent(ctx context.Context, id pgtype.UUID, at time.Time) error
	MarkRetry(ctx context.Context, id pgtype.UUID, attempts int, next time.Time, lastErr string) error
	MarkFailed(ctx context.Context, id pgtype.UUID, attempts int, at time.Time, lastErr string) error
	Purge(ctx context.Context, now time.Time) (mails, tokens int64, err error)
}

// Renderer renders an email; *mailer.Renderer implements it.
type Renderer interface {
	Render(kind models.EmailKind, data mailer.Data) (mailer.Rendered, error)
}

// Builder makes the raw message to send; mailer.Build is one.
type Builder func(mailer.Message) ([]byte, error)

// Deps are what the service needs.
type Deps struct {
	Store    Store
	Renderer Renderer
	Build    Builder
	Sender   mailer.Sender
	// Files holds attachments (monthly report PDFs); nil sends mail
	// without them.
	Files storage.Storage
	// From is the sender (APP_SMTP_FROM).
	From mailer.Address
	// PublicURL is the site's address (APP_PUBLIC_URL) for links; nil
	// turns email off (APP_SMTP_* unset).
	PublicURL *url.URL
	Logger    *slog.Logger
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
}

// Service queues email (Enqueue) for the Worker to send. It implements
// Enqueuer.
type Service struct {
	d    Deps
	site string
	// poke wakes the worker after a mail was queued.
	poke chan struct{}
}

var _ Enqueuer = (*Service)(nil)

// New creates the service. With a nil Deps.PublicURL it is disabled:
// Enqueue returns ErrDisabled.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}

	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}

	s := &Service{d: d, poke: make(chan struct{}, 1)}
	if d.PublicURL != nil {
		s.site = strings.TrimRight(d.PublicURL.String(), "/")
	}

	return s
}

// Enabled reports whether the server sends email.
func (s *Service) Enabled() bool { return s.d.PublicURL != nil }

// Link makes an absolute link to a page of the site: Link("/inbox") is
// APP_PUBLIC_URL + "/inbox". While email is off it returns path as is.
func (s *Service) Link(path string) string {
	if path != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	return s.site + path
}

// Enqueue renders a mail for the user and queues it; the worker sends it
// shortly. It skips (returning nil) mail the user doesn't want: a
// non-critical kind whose preference is off, or any non-critical kind
// while the address is unverified. It returns ErrDisabled when email is
// off.
func (s *Service) Enqueue(ctx context.Context, u models.User, m Mail) error {
	if !s.Enabled() {
		return ErrDisabled
	}

	if !u.EmailPrefs.Wants(m.Kind) || (!m.Kind.Critical() && !u.EmailVerified()) {
		return nil
	}

	if m.Data == nil {
		return fmt.Errorf("queueing %s mail: no data", m.Kind)
	}

	token, err := s.d.Store.EnsureUnsubscribeToken(ctx, u.ID, newToken())
	if err != nil {
		return fmt.Errorf("unsubscribe token: %w", err)
	}

	unsubscribe := s.Link("/email/unsubscribe/" + token)
	c := m.Data.Base()
	c.SiteURL = s.site
	c.UnsubscribeURL = unsubscribe
	c.SettingsURL = s.Link("/settings#obavestenja")

	r, err := s.d.Renderer.Render(m.Kind, m.Data)
	if err != nil {
		return fmt.Errorf("rendering %s mail: %w", m.Kind, err)
	}

	q := emailrepo.Queued{
		UserID: u.ID, Kind: m.Kind, To: m.To, Subject: r.Subject, Text: r.Text, HTML: r.HTML,
		UnsubscribeURL: unsubscribe, TokenID: m.TokenID,
	}
	if q.To == "" {
		q.To = u.Email
	}

	if m.Attachment != nil && m.Attachment.StorageKey != "" {
		q.AttachmentKey, q.AttachmentName = m.Attachment.StorageKey, m.Attachment.Name
		if q.AttachmentName == "" {
			q.AttachmentName = "prilog"
		}
	}

	if _, err := s.d.Store.Insert(ctx, q); err != nil {
		return fmt.Errorf("queueing %s mail: %w", m.Kind, err)
	}

	s.Poke()

	return nil
}

// Poke wakes the worker to send what's due, without waiting.
func (s *Service) Poke() {
	select {
	case s.poke <- struct{}{}:
	default:
	}
}

// SendNow builds and sends one message at once, bypassing the outbox, and
// returns the sender's error as is: it's for `sitnis mail-test`, to check
// the SMTP settings. The message comes from Deps.From; r is usually a
// rendered template. It works only while email is enabled.
func (s *Service) SendNow(ctx context.Context, to mailer.Address, r mailer.Rendered) error {
	if !s.Enabled() {
		return ErrDisabled
	}

	id := models.NewID()
	raw, err := s.d.Build(mailer.Message{
		From: s.d.From, To: to, Subject: r.Subject, Text: r.Text, HTML: r.HTML, Date: s.d.Now(),
		UnsubscribeURL: r.UnsubscribeURL, Inline: mailer.InlineFor(r.HTML),
		ID: id.String(), IdempotencyKey: "direct/" + id.String(),
	})
	if err != nil {
		return fmt.Errorf("building the message: %w", err)
	}

	return s.d.Sender.Send(ctx, s.d.From.Address, to.Address, raw)
}

// Purge deletes mail sent or given up on over 30 days ago and one-time
// links used or expired over 7 days ago. The hourly session purger calls
// it.
func (s *Service) Purge(ctx context.Context) error {
	mails, tokens, err := s.d.Store.Purge(ctx, s.d.Now())
	if err != nil {
		return fmt.Errorf("purging email: %w", err)
	}

	if mails > 0 || tokens > 0 {
		s.d.Logger.Info("purged old email", slog.Int64("mails", mails), slog.Int64("tokens", tokens))
	}

	return nil
}

// newToken returns 32 random bytes, base64url without padding.
func newToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails (crypto/rand)

	return base64.RawURLEncoding.EncodeToString(b)
}

// errLinkExpired is recorded for mail whose one-time link stopped working
// before it was sent.
var errLinkExpired = errors.New("link expired")
