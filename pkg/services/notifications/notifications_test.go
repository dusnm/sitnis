package notifications

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

type store struct {
	subs    []models.PushSubscription
	deleted []pgtype.UUID
	put     []models.PushSubscription
}

func (s *store) List(context.Context, pgtype.UUID, int) ([]models.Notification, error) {
	return nil, nil
}
func (s *store) AddDataExport(context.Context, pgtype.UUID, pgtype.UUID) error { return nil }
func (s *store) AnnounceRelease(context.Context, string, func(string) bool) ([]pgtype.UUID, error) {
	return nil, nil
}

func (s *store) AddExpenseAssigned(context.Context, pgtype.UUID, pgtype.UUID, pgtype.UUID) (string, bool, error) {
	return "", true, nil
}

func (s *store) AddExpenseSplit(context.Context, pgtype.UUID, pgtype.UUID, pgtype.UUID) (string, bool, error) {
	return "", true, nil
}

func (s *store) AddChequeDue(_ context.Context, c models.Obligation) (pgtype.UUID, bool, error) {
	return c.OwnerID, true, nil
}
func (s *store) Unread(context.Context, pgtype.UUID) (int, error)         { return 0, nil }
func (s *store) MarkRead(context.Context, pgtype.UUID, pgtype.UUID) error { return nil }
func (s *store) MarkAllRead(context.Context, pgtype.UUID) error           { return nil }
func (s *store) PutSubscription(_ context.Context, sub models.PushSubscription) error {
	s.put = append(s.put, sub)
	return nil
}
func (s *store) DeleteSessionSubscriptions(context.Context, pgtype.UUID, pgtype.UUID) error {
	return nil
}
func (s *store) SessionSubscribed(context.Context, pgtype.UUID, pgtype.UUID) (bool, error) {
	return false, nil
}
func (s *store) Subscriptions(context.Context, pgtype.UUID) ([]models.PushSubscription, error) {
	return s.subs, nil
}
func (s *store) DeleteSubscription(_ context.Context, id pgtype.UUID) error {
	s.deleted = append(s.deleted, id)
	return nil
}

// client answers pushes by endpoint: status[endpoint].
type client struct {
	status map[string]int
	sent   []*http.Request
}

func (c *client) Do(r *http.Request) (*http.Response, error) {
	c.sent = append(c.sent, r)
	return &http.Response{StatusCode: c.status[r.URL.String()], Body: io.NopCloser(strings.NewReader(""))}, nil
}

func browserKeys(t *testing.T) (p256dh, auth string) {
	t.Helper()

	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	secret := make([]byte, 16)
	_, _ = rand.Read(secret)

	return base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(secret)
}

func vapid(t *testing.T) VAPID {
	t.Helper()

	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}

	return VAPID{PublicKey: pub, PrivateKey: priv, Subject: "mailto:admin@example.com"}
}

func TestCheckSubscription(t *testing.T) {
	p, a := browserKeys(t)

	ok := []string{
		"https://fcm.googleapis.com/fcm/send/abc",
		"https://updates.push.services.mozilla.com/wpush/v2/abc",
		"https://web.push.apple.com/QAbc",
		"https://wns2-db5p.notify.windows.com/w/?token=abc",
	}
	for _, e := range ok {
		if err := CheckSubscription(e, p, a); err != nil {
			t.Errorf("%s: %v", e, err)
		}
	}

	bad := []string{
		"http://fcm.googleapis.com/fcm/send/abc",
		"https://example.com/push",
		"https://fcm.googleapis.com.evil.example/x",
		"https://user@fcm.googleapis.com/x",
		"https://fcm.googleapis.com:8443/x",
		"https://169.254.169.254/latest",
	}
	for _, e := range bad {
		if err := CheckSubscription(e, p, a); !errors.Is(err, ErrSubscription) {
			t.Errorf("%s: %v, want ErrSubscription", e, err)
		}
	}

	if err := CheckSubscription(ok[0], "AAAA", a); !errors.Is(err, ErrSubscription) {
		t.Errorf("short key: %v", err)
	}

	if err := CheckSubscription(ok[0], p, "AAAA"); !errors.Is(err, ErrSubscription) {
		t.Errorf("short auth: %v", err)
	}
}

func TestPushDeletesGoneSubscriptions(t *testing.T) {
	p, a := browserKeys(t)
	live := models.PushSubscription{ID: models.NewID(), Endpoint: "https://fcm.googleapis.com/fcm/send/live", P256DH: p, Auth: a}
	gone := models.PushSubscription{ID: models.NewID(), Endpoint: "https://fcm.googleapis.com/fcm/send/gone", P256DH: p, Auth: a}
	missing := models.PushSubscription{ID: models.NewID(), Endpoint: "https://fcm.googleapis.com/fcm/send/missing", P256DH: p, Auth: a}

	st := &store{subs: []models.PushSubscription{live, gone, missing}}
	cl := &client{status: map[string]int{live.Endpoint: 201, gone.Endpoint: 410, missing.Endpoint: 404}}
	svc := New(st, vapid(t), cl, slog.New(slog.DiscardHandler))

	n, err := svc.Push(context.Background(), models.NewID(), Message{Title: "t", Body: "b", URL: "/inbox", Tag: "report-2026-11"})
	if err != nil {
		t.Fatal(err)
	}

	if n != 1 {
		t.Errorf("sent %d, want 1", n)
	}

	if len(st.deleted) != 2 || st.deleted[0] != gone.ID || st.deleted[1] != missing.ID {
		t.Errorf("deleted %v, want the gone and missing subscriptions", st.deleted)
	}

	r := cl.sent[0]
	if !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") || r.Header.Get("Content-Encoding") != "aes128gcm" {
		t.Errorf("headers %v", r.Header)
	}

	if r.Header.Get("Topic") != "report-2026-11" {
		t.Errorf("Topic = %q", r.Header.Get("Topic"))
	}
}

func TestPushOff(t *testing.T) {
	st := &store{subs: []models.PushSubscription{{Endpoint: "https://fcm.googleapis.com/x"}}}
	cl := &client{}
	svc := New(st, VAPID{}, cl, slog.New(slog.DiscardHandler))

	if n, err := svc.Push(context.Background(), models.NewID(), Message{}); n != 0 || err != nil || len(cl.sent) != 0 {
		t.Errorf("Push without VAPID = %d, %v, %d sent", n, err, len(cl.sent))
	}

	if _, err := svc.PublicKey(); !errors.Is(err, ErrPushDisabled) {
		t.Errorf("PublicKey = %v", err)
	}

	if err := svc.Subscribe(context.Background(), models.PushSubscription{}); !errors.Is(err, ErrPushDisabled) {
		t.Errorf("Subscribe = %v", err)
	}
}

func (s *store) Delete(context.Context, pgtype.UUID, pgtype.UUID) error { return nil }
