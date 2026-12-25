// Package notifications is the users' inbox, and Web Push (RFC 8030,
// 8291, 8292) to the browsers that turned it on: an inbox entry is also
// pushed to every one of the user's subscribed sessions.
package notifications

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	_ "time/tzdata" // Europe/Belgrade without the system's zoneinfo

	"github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/pdfreport"
	"sitnis/pkg/repositories"
)

var (
	// ErrNotFound means no such notification of the user's.
	ErrNotFound = errors.New("notification not found")
	// ErrPushDisabled means the server has no VAPID keys.
	ErrPushDisabled = errors.New("push notifications are not configured")
	// ErrSubscription means a push subscription is malformed or its
	// endpoint isn't a known push service.
	ErrSubscription = errors.New("invalid push subscription")
)

// InboxLimit is how many notifications the inbox lists.
const InboxLimit = 50

// Store persists inboxes and subscriptions;
// *repositories/notifications.Repository implements it.
type Store interface {
	List(ctx context.Context, userID pgtype.UUID, limit int) ([]models.Notification, error)
	AddExpenseAssigned(ctx context.Context, userID, expenseID, actorID pgtype.UUID) (actorName string, added bool, err error)
	AddExpenseSplit(ctx context.Context, userID, expenseID, actorID pgtype.UUID) (actorName string, added bool, err error)
	AddChequeDue(ctx context.Context, c models.Obligation) (ownerID pgtype.UUID, added bool, err error)
	AddDataExport(ctx context.Context, userID, exportID pgtype.UUID) error
	AnnounceRelease(ctx context.Context, version string, newer func(announced string) bool) ([]pgtype.UUID, error)
	Unread(ctx context.Context, userID pgtype.UUID) (int, error)
	MarkRead(ctx context.Context, userID, id pgtype.UUID) error
	MarkAllRead(ctx context.Context, userID pgtype.UUID) error
	Delete(ctx context.Context, userID, id pgtype.UUID) error
	PutSubscription(ctx context.Context, s models.PushSubscription) error
	DeleteSessionSubscriptions(ctx context.Context, userID, sessionID pgtype.UUID) error
	SessionSubscribed(ctx context.Context, userID, sessionID pgtype.UUID) (bool, error)
	Subscriptions(ctx context.Context, userID pgtype.UUID) ([]models.PushSubscription, error)
	DeleteSubscription(ctx context.Context, id pgtype.UUID) error
}

// VAPID is the server's push identity (see config.VAPID); zero turns
// push off.
type VAPID struct {
	PublicKey, PrivateKey string
	// Subject is a mailto: or https: URL.
	Subject string
}

// Message is what a push shows: a title, a line of text, and the page
// to open when it is tapped.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	// Tag replaces an earlier notification with the same tag.
	Tag string `json:"tag,omitempty"`
}

// Service is the inbox and push sender.
type Service struct {
	store  Store
	vapid  VAPID
	client webpush.HTTPClient
	logger *slog.Logger
}

// New creates the service. client sends pushes (nil: a client with a
// 30-second timeout).
func New(store Store, vapid VAPID, client webpush.HTTPClient, logger *slog.Logger) *Service {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}

	return &Service{store: store, vapid: vapid, client: client, logger: logger.With("component", "notifications")}
}

// List returns the user's newest notifications.
func (s *Service) List(ctx context.Context, userID pgtype.UUID) ([]models.Notification, error) {
	return s.store.List(ctx, userID, InboxLimit)
}

// Unread counts the user's unread notifications.
func (s *Service) Unread(ctx context.Context, userID pgtype.UUID) (int, error) {
	return s.store.Unread(ctx, userID)
}

// MarkRead marks one notification read, or returns ErrNotFound.
func (s *Service) MarkRead(ctx context.Context, userID, id pgtype.UUID) error {
	err := s.store.MarkRead(ctx, userID, id)
	if errors.Is(err, repositories.ErrNotFound) {
		return ErrNotFound
	}

	return err
}

// MarkAllRead marks all the user's notifications read.
func (s *Service) MarkAllRead(ctx context.Context, userID pgtype.UUID) error {
	return s.store.MarkAllRead(ctx, userID)
}

// Dismiss removes one of the user's notifications (its report stays), or
// returns ErrNotFound.
func (s *Service) Dismiss(ctx context.Context, userID, id pgtype.UUID) error {
	err := s.store.Delete(ctx, userID, id)
	if errors.Is(err, repositories.ErrNotFound) {
		return ErrNotFound
	}

	return err
}

// ExpenseAssigned tells e's owner that actorID added e for them or gave
// it to them: an entry in their inbox, pushed to their browsers. It does
// nothing when the actor is the owner, or when the owner turned these off. It never fails the change it
// reports: errors are logged.
func (s *Service) ExpenseAssigned(ctx context.Context, e models.Expense, actorID pgtype.UUID) {
	if !e.OwnerID.Valid || e.OwnerID == actorID {
		return
	}

	name, added, err := s.store.AddExpenseAssigned(ctx, e.OwnerID, e.ID, actorID)
	if err != nil {
		s.logger.Warn("adding an expense notification", slog.Any("error", err))
		return
	}

	if !added {
		return
	}

	if _, err := s.Push(ctx, e.OwnerID, ExpenseMessage(e, name)); err != nil {
		s.logger.Warn("pushing an expense notification", slog.Any("error", err))
	}
}

// ExpenseSplit tells members that actorID split e with them: an entry in
// each one's inbox, pushed to their browsers, for those who want them.
// Errors are logged.
func (s *Service) ExpenseSplit(ctx context.Context, e models.Expense, actorID pgtype.UUID, userIDs []pgtype.UUID) {
	for _, u := range userIDs {
		if u == actorID {
			continue
		}

		name, added, err := s.store.AddExpenseSplit(ctx, u, e.ID, actorID)
		if err != nil {
			s.logger.Warn("adding a split notification", slog.Any("error", err))
			continue
		}

		if !added {
			continue
		}

		if _, err := s.Push(ctx, u, SplitMessage(e, u, name)); err != nil {
			s.logger.Warn("pushing a split notification", slog.Any("error", err))
		}
	}
}

// SplitMessage is the push telling user that actor split e with them,
// with their part.
func SplitMessage(e models.Expense, user pgtype.UUID, actor string) Message {
	if actor == "" {
		actor = "Član domaćinstva"
	}

	var part models.Amount
	if e.Split != nil {
		for _, p := range e.Split.Parts {
			if p.UserID == user {
				part = p.Amount
			}
		}
	}

	body := "vaš deo " + pdfreport.Money(int64(part), e.Currency)
	if e.Merchant != "" {
		body = e.Merchant + ", " + body
	}

	return Message{
		Title: actor + " je raspodelio/la račun i na vas",
		Body:  body,
		URL:   "/expenses/" + e.ID.String(),
		Tag:   "expense-" + e.ID.String(),
	}
}

// ExpenseMessage is the push saying actor added e for its owner.
func ExpenseMessage(e models.Expense, actor string) Message {
	if actor == "" {
		actor = "Član domaćinstva"
	}

	body := pdfreport.Money(int64(e.Total), e.Currency)
	if e.Merchant != "" {
		body = e.Merchant + ", " + body
	}

	return Message{
		Title: actor + " je dodao/la trošak za vas",
		Body:  body,
		URL:   "/expenses/" + e.ID.String(),
		Tag:   "expense-" + e.ID.String(),
	}
}

// ChequeDue tells the owner of cheque c's expense that it can be cashed
// tomorrow, and marks it reminded of, so it is told once: an entry in
// their inbox, pushed to their browsers, when they want those. It reports
// whether they were told; a failed push is only logged.
func (s *Service) ChequeDue(ctx context.Context, c models.Obligation) (bool, error) {
	owner, added, err := s.store.AddChequeDue(ctx, c)
	if err != nil || !added {
		return false, err
	}

	if _, err := s.Push(ctx, owner, ChequeMessage(c)); err != nil {
		s.logger.Warn("pushing a cheque reminder", slog.Any("error", err))
	}

	return true, nil
}

// ChequeMessage is the push saying cheque c can be cashed tomorrow.
func ChequeMessage(c models.Obligation) Message {
	body := fmt.Sprintf("ček %d od %d, %s", c.N, c.Count, pdfreport.Money(int64(c.Amount+c.Fee), c.Currency))
	if c.Merchant != "" {
		body = c.Merchant + ": " + body
	}

	return Message{
		Title: "Sutra se može unovčiti ček",
		Body:  body,
		URL:   "/expenses/" + c.ExpenseID.String(),
		Tag:   fmt.Sprintf("cheque-%s-%d", c.ExpenseID.String(), c.N),
	}
}

// DataExportReady tells e's user their copy of their data is ready: an
// entry in their inbox, pushed to their browsers. Errors are logged.
func (s *Service) DataExportReady(ctx context.Context, e models.DataExport) {
	if err := s.store.AddDataExport(ctx, e.UserID, e.ID); err != nil {
		s.logger.Warn("adding a data export notification", slog.Any("error", err))
		return
	}

	if _, err := s.Push(ctx, e.UserID, DataExportMessage(e)); err != nil {
		s.logger.Warn("pushing a data export notification", slog.Any("error", err))
	}
}

// DataExportMessage is the push saying e is ready.
func DataExportMessage(e models.DataExport) Message {
	return Message{
		Title: "Vaši podaci su spremni",
		Body:  "Preuzmite ih u Datotekama do " + LongDate(e.ExpiresAt),
		URL:   "/files#podaci",
		Tag:   "export-" + e.ID.String(),
	}
}

// genitive are the Serbian (Latin) month names as a date says them.
var genitive = [...]string{
	"januara", "februara", "marta", "aprila", "maja", "juna",
	"jula", "avgusta", "septembra", "oktobra", "novembra", "decembra",
}

// belgrade is the time zone dates are told in.
var belgrade = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		return time.FixedZone("CET", 3600)
	}

	return loc
}()

// LongDate is a day as Serbian writes it, in Belgrade: "15. decembra
// 2026.".
func LongDate(t time.Time) string {
	t = t.In(belgrade)
	return fmt.Sprintf("%d. %s %d.", t.Day(), genitive[t.Month()-1], t.Year())
}

// PublicKey is the VAPID public key browsers subscribe with (base64url);
// ErrPushDisabled without one.
func (s *Service) PublicKey() (string, error) {
	if s.vapid.PublicKey == "" {
		return "", ErrPushDisabled
	}

	return s.vapid.PublicKey, nil
}

// pushHosts are the browsers' push services: Chrome and Edge (FCM),
// Firefox (Mozilla autopush), Safari (Apple) and Windows (WNS). Pushes go
// only to these, so a subscription can't make the server post to any
// other address.
var pushHosts = []string{
	"fcm.googleapis.com",
	"push.services.mozilla.com",
	"push.apple.com",
	"notify.windows.com",
}

func knownPushHost(host string) bool {
	host = strings.ToLower(host)
	for _, h := range pushHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}

	return false
}

// CheckSubscription checks a subscription's endpoint and keys.
func CheckSubscription(endpoint, p256dh, auth string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || !knownPushHost(u.Hostname()) ||
		(u.Port() != "" && u.Port() != "443") || len(endpoint) > 2048 {
		return fmt.Errorf("%w: the endpoint is not a known push service", ErrSubscription)
	}

	key, err := decode(p256dh)
	if err != nil || len(key) != 65 || key[0] != 4 {
		return fmt.Errorf("%w: p256dh must be an uncompressed P-256 key", ErrSubscription)
	}

	secret, err := decode(auth)
	if err != nil || len(secret) != 16 {
		return fmt.Errorf("%w: auth must be 16 bytes", ErrSubscription)
	}

	return nil
}

// decode reads base64url, padded or not (browsers send it unpadded).
func decode(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

// Subscribe stores the browser's subscription for the user's session.
func (s *Service) Subscribe(ctx context.Context, sub models.PushSubscription) error {
	if s.vapid.PublicKey == "" {
		return ErrPushDisabled
	}

	if err := CheckSubscription(sub.Endpoint, sub.P256DH, sub.Auth); err != nil {
		return err
	}

	return s.store.PutSubscription(ctx, sub)
}

// Unsubscribe removes the session's subscription.
func (s *Service) Unsubscribe(ctx context.Context, userID, sessionID pgtype.UUID) error {
	return s.store.DeleteSessionSubscriptions(ctx, userID, sessionID)
}

// Subscribed reports whether the session has a subscription.
func (s *Service) Subscribed(ctx context.Context, userID, sessionID pgtype.UUID) (bool, error) {
	return s.store.SessionSubscribed(ctx, userID, sessionID)
}

// Push sends msg to all the user's subscribed browsers and returns how
// many accepted it. A subscription the push service says is gone (404,
// 410) is deleted. Without VAPID keys it sends nothing.
func (s *Service) Push(ctx context.Context, userID pgtype.UUID, msg Message) (int, error) {
	if s.vapid.PublicKey == "" {
		return 0, nil
	}

	subs, err := s.store.Subscriptions(ctx, userID)
	if err != nil {
		return 0, err
	}

	payload, err := json.Marshal(msg)
	if err != nil {
		return 0, err
	}

	sent := 0
	for _, sub := range subs {
		if err := CheckSubscription(sub.Endpoint, sub.P256DH, sub.Auth); err != nil {
			continue
		}

		res, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
			Endpoint: sub.Endpoint,
			Keys:     webpush.Keys{P256dh: sub.P256DH, Auth: sub.Auth},
		}, &webpush.Options{
			HTTPClient:      s.client,
			Subscriber:      strings.TrimPrefix(s.vapid.Subject, "mailto:"),
			VAPIDPublicKey:  s.vapid.PublicKey,
			VAPIDPrivateKey: s.vapid.PrivateKey,
			TTL:             int((7 * 24 * time.Hour).Seconds()),
			Urgency:         webpush.UrgencyNormal,
			Topic:           topic(msg.Tag),
		})
		if err != nil {
			s.logger.Warn("sending a push", slog.Any("error", err))
			continue
		}

		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		_ = res.Body.Close()

		switch {
		case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
			if err := s.store.DeleteSubscription(ctx, sub.ID); err != nil {
				s.logger.Warn("deleting an expired push subscription", slog.Any("error", err))
			}
		case res.StatusCode >= 200 && res.StatusCode < 300:
			sent++
		default:
			s.logger.Warn("push service refused a push", slog.Int("status", res.StatusCode))
		}
	}

	return sent, nil
}

// topic makes a tag a valid Topic header (at most 32 base64url
// characters), so a newer push replaces one still undelivered.
func topic(tag string) string {
	var b strings.Builder
	for _, r := range tag {
		if b.Len() == 32 {
			break
		}

		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}

	return b.String()
}
