package privacy_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dusnm/sienna"

	"sitnis/pkg/handlers/privacy"
)

func serve(t *testing.T, op privacy.Operator) *httptest.ResponseRecorder {
	t.Helper()

	r := sienna.New()
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/privacy", privacy.Get(op))
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/privacy", nil))

	return rec
}

func TestGet(t *testing.T) {
	rec := serve(t, privacy.Operator{Name: "Ana Anić", Contact: "privatnost@example.com", Country: "Srbija"})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	var got struct {
		Data struct {
			Operator *struct {
				Name, Contact, Country string
			} `json:"operator"`
			Retention struct {
				SessionDays  int    `json:"session_days"`
				SentMailDays int    `json:"sent_mail_days"`
				ExportDays   int    `json:"export_days"`
				LogRotation  string `json:"log_rotation"`
			} `json:"retention"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	if op := got.Data.Operator; op == nil || op.Name != "Ana Anić" || op.Contact != "privatnost@example.com" || op.Country != "Srbija" {
		t.Fatalf("operator = %+v", op)
	}

	if r := got.Data.Retention; r.SessionDays != 30 || r.SentMailDays != 30 || r.ExportDays != 7 || r.LogRotation == "" {
		t.Fatalf("retention = %+v", r)
	}
}

func TestGetWithoutOperator(t *testing.T) {
	rec := serve(t, privacy.Operator{})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}

	if body := rec.Body.String(); strings.Contains(body, "operator") || !strings.Contains(body, `"session_days":30`) {
		t.Fatalf("body = %s", body)
	}
}

func TestGetPartialOperator(t *testing.T) {
	body := serve(t, privacy.Operator{Contact: "Ulica 1, Beograd"}).Body.String()
	if !strings.Contains(body, `"operator":{"contact":"Ulica 1, Beograd"}`) {
		t.Fatalf("body = %s", body)
	}
}
