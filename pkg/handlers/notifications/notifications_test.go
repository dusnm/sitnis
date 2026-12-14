package notifications_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	handlers "sitnis/pkg/handlers/notifications"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	"sitnis/pkg/services/notifications"
)

var me = identity.User{ID: models.NewID(), SessionID: models.NewID(), HouseholdID: models.NewID()}

// store keeps subscriptions; the rest of the inbox is empty.
type store struct{ subs []models.PushSubscription }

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

func (s *store) AddChequeDue(context.Context, models.Obligation) (pgtype.UUID, bool, error) {
	return pgtype.UUID{}, false, nil
}

func (s *store) AddExpenseSplit(context.Context, pgtype.UUID, pgtype.UUID, pgtype.UUID) (string, bool, error) {
	return "", true, nil
}
func (s *store) Unread(context.Context, pgtype.UUID) (int, error)         { return 0, nil }
func (s *store) MarkRead(context.Context, pgtype.UUID, pgtype.UUID) error { return nil }
func (s *store) MarkAllRead(context.Context, pgtype.UUID) error           { return nil }
func (s *store) Delete(context.Context, pgtype.UUID, pgtype.UUID) error   { return nil }
func (s *store) PutSubscription(_ context.Context, sub models.PushSubscription) error {
	s.subs = append(s.subs, sub)
	return nil
}
func (s *store) DeleteSessionSubscriptions(context.Context, pgtype.UUID, pgtype.UUID) error {
	return nil
}
func (s *store) SessionSubscribed(context.Context, pgtype.UUID, pgtype.UUID) (bool, error) {
	return len(s.subs) > 0, nil
}
func (s *store) Subscriptions(context.Context, pgtype.UUID) ([]models.PushSubscription, error) {
	return s.subs, nil
}
func (s *store) DeleteSubscription(context.Context, pgtype.UUID) error { return nil }

func serve(svc handlers.Inbox, method, path, body string) *httptest.ResponseRecorder {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) { return me, nil })))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Put("/push/subscription", handlers.Subscribe(svc))
	})

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	return rec
}

// TestSubscribeBrowserPayload sends what PushSubscription.toJSON() gives
// in Chrome and Firefox, expirationTime included.
func TestSubscribeBrowserPayload(t *testing.T) {
	priv, pub, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}

	k, _ := ecdh.P256().GenerateKey(rand.Reader)
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	p256dh := base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes())
	authKey := base64.RawURLEncoding.EncodeToString(secret)

	st := &store{}
	svc := notifications.New(st, notifications.VAPID{PublicKey: pub, PrivateKey: priv, Subject: "mailto:a@example.com"}, nil, slog.New(slog.DiscardHandler))

	for _, exp := range []string{"null", "1796500000000"} {
		body := `{"endpoint":"https://fcm.googleapis.com/fcm/send/dQw4w9WgXcQ:APA91b","expirationTime":` + exp +
			`,"keys":{"p256dh":"` + p256dh + `","auth":"` + authKey + `"}}`
		if rec := serve(svc, http.MethodPut, "/api/v1/push/subscription", body); rec.Code != http.StatusNoContent {
			t.Fatalf("expirationTime %s: %d %s", exp, rec.Code, rec.Body)
		}
	}

	if len(st.subs) != 2 || st.subs[0].SessionID != me.SessionID || st.subs[0].UserID != me.ID || st.subs[0].P256DH != p256dh {
		t.Fatalf("stored %+v", st.subs)
	}

	bad := `{"endpoint":"https://example.com/push","expirationTime":null,"keys":{"p256dh":"` + p256dh + `","auth":"` + authKey + `"}}`
	if rec := serve(svc, http.MethodPut, "/api/v1/push/subscription", bad); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown push service: %d %s", rec.Code, rec.Body)
	}
}
