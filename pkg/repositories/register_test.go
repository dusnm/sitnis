package repositories_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5"

	authhandlers "sitnis/pkg/handlers/auth"
	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/repositories/accounts"
	authrepo "sitnis/pkg/repositories/auth"
	"sitnis/pkg/repositories/invites"
	"sitnis/pkg/repositories/sessions"
	"sitnis/pkg/repositories/users"
	"sitnis/pkg/security/seal"
	"sitnis/pkg/security/tokens"
	authsvc "sitnis/pkg/services/auth"
	invitesvc "sitnis/pkg/services/invites"
)

// TestRegisterEndpoint drives POST /api/v1/auth/register against the
// database: only a valid, unused invite code creates an account, and it
// is used up by that.
func TestRegisterEndpoint(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		signer, err := tokens.New(bytes.Repeat([]byte{7}, tokens.SeedSize), 15*time.Minute, "sitnis-powersync")
		if err != nil {
			t.Fatal(err)
		}

		box, err := seal.New(bytes.Repeat([]byte{9}, seal.KeySize))
		if err != nil {
			t.Fatal(err)
		}

		svc := authsvc.New(authsvc.Deps{
			Users:       users.New(tx),
			Accounts:    accounts.New(tx),
			Invites:     invites.New(tx),
			Credentials: authrepo.New(tx),
			Sessions:    sessions.New(tx),
			Tokens:      signer,
			TOTPKeys:    box,
			Argon2:      models.Argon2Params{Time: 1, Memory: 64, Threads: 1},
		})

		router := sienna.New()
		router.Route("/api/v1", func(api *sienna.Router) {
			api.API()
			api.Post("/auth/register", authhandlers.Register(svc))
		})

		inviter := newUser(t, ctx, tx, "inviter")
		code, _, err := invitesvc.New(invites.New(tx)).Create(ctx, inviter.ID)
		if err != nil {
			t.Fatal(err)
		}

		suffix := models.NewID().String()
		register := func(email, invite string) (int, map[string]any) {
			t.Helper()

			body, _ := json.Marshal(map[string]string{
				"email": email + "-" + suffix + "@example.com", "display_name": "Nova", "password": "tajna lozinka", "invite": invite,
			})
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			var out map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &out)

			return rec.Code, out
		}

		exists := func(email string) bool {
			t.Helper()

			_, err := users.New(tx).GetByEmail(ctx, email+"-"+suffix+"@example.com")
			if err != nil && !errors.Is(err, repositories.ErrNotFound) {
				t.Fatal(err)
			}

			return err == nil
		}

		// No code: refused by validation, before anything else.
		if status, out := register("bez", ""); status != http.StatusUnprocessableEntity || !strings.Contains(toJSON(out), "/invite") {
			t.Fatalf("no invite: %d %v", status, out)
		}

		// A code nobody issued.
		if status, out := register("nepoznat", invitesvc.NewCode()); status != http.StatusUnprocessableEntity || out["code"] != "invalid_invite" {
			t.Fatalf("unknown invite: %d %v", status, out)
		}

		if exists("bez") || exists("nepoznat") {
			t.Fatal("account created without a valid invite")
		}

		// The issued code, typed by hand with spaces around it, works.
		status, out := register("nova", "  "+code+" ")
		if status != http.StatusCreated {
			t.Fatalf("register: %d %v", status, out)
		}

		if data, _ := out["data"].(map[string]any); data == nil || data["token"] == "" || data["token"] == nil {
			t.Fatalf("no session token: %v", out)
		}

		if !exists("nova") {
			t.Fatal("account missing")
		}

		// It's used up now.
		if status, out := register("druga", code); status != http.StatusUnprocessableEntity || out["code"] != "invalid_invite" {
			t.Fatalf("reused invite: %d %v", status, out)
		}

		if exists("druga") {
			t.Fatal("account created with a used invite")
		}
	})
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
