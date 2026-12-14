package stats_test

import (
	"context"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"

	"sitnis/pkg/handlers/stats"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	repostats "sitnis/pkg/repositories/stats"
	ratesvc "sitnis/pkg/services/rates"
	"sitnis/pkg/services/reports"
)

var me = identity.User{ID: models.NewID(), SessionID: models.NewID(), HouseholdID: models.NewID()}

type reporter struct{ got reports.Query }

func (r *reporter) Report(_ context.Context, _ models.Scope, q reports.Query) (reports.Report, error) {
	r.got = q
	if _, _, err := reports.Resolve(q.Spec, time.Now(), time.UTC); err != nil {
		return reports.Report{}, err
	}
	return reports.Report{Currency: "RSD", Total: 4200, Bucket: reports.Day}, nil
}

type rates struct{ err error }

func (r rates) Latest(context.Context) (models.RateList, error) {
	if r.err != nil {
		return models.RateList{}, r.err
	}
	return models.RateList{No: 230, Date: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), Rates: map[string]models.Rate{
		"EUR": {Unit: 1, Middle: big.NewRat(11765, 100)},
		"HUF": {Unit: 100, Middle: big.NewRat(318671, 10000)},
	}}, nil
}

func serve(rep stats.Reporter, rt stats.Rates, p auth.Principal, path string) *httptest.ResponseRecorder {
	r := sienna.New()
	r.Use(auth.Identify(auth.AuthenticatorFunc(func(*http.Request) (auth.Principal, error) {
		if p == nil {
			return nil, auth.ErrNoCredentials
		}
		return p, nil
	})))
	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/stats", stats.Get(rep))
		api.Get("/exchange-rates", stats.ExchangeRates(rt))
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestStats(t *testing.T) {
	rep := &reporter{}
	owner := models.NewID()

	rec := serve(rep, rates{}, me, "/api/v1/stats?period=months&n=6&offset=-1&owner_id="+owner.String()+"&currency=RSD")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":4200`) {
		t.Fatalf("stats: %d %s", rec.Code, rec.Body.String())
	}

	if q := rep.got; q.Spec.Kind != reports.Months || q.Spec.N != 6 || q.Spec.Offset != -1 || q.Owner != owner || q.Currency != "RSD" {
		t.Fatalf("query %+v", q)
	}

	if rec := serve(rep, rates{}, me, "/api/v1/stats?currency=EUR"); rec.Code != http.StatusOK || rep.got.Currency != "EUR" {
		t.Fatalf("currency=EUR: %d, query %+v", rec.Code, rep.got)
	}

	if serve(rep, rates{}, me, "/api/v1/stats"); rep.got.Spec.Kind != reports.CalendarMonth || rep.got.Basis != "" {
		t.Fatalf("default period %q, basis %q", rep.got.Spec.Kind, rep.got.Basis)
	}

	if rec := serve(rep, rates{}, me, "/api/v1/stats?basis=bought"); rec.Code != http.StatusOK || rep.got.Basis != repostats.Bought {
		t.Fatalf("basis=bought: %d, query %+v", rec.Code, rep.got)
	}

	for _, path := range []string{
		"/api/v1/stats?basis=later",
		"/api/v1/stats?period=fortnight",
		"/api/v1/stats?period=months&n=x",
		"/api/v1/stats?owner_id=nope",
		"/api/v1/stats?currency=JPY",
		"/api/v1/stats?offset=1",
	} {
		if rec := serve(rep, rates{}, me, path); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
	}

	if rec := serve(rep, rates{}, nil, "/api/v1/stats"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", rec.Code)
	}
}

func TestExchangeRates(t *testing.T) {
	rec := serve(&reporter{}, rates{}, me, "/api/v1/exchange-rates")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `"currency":"EUR","unit":1,"middle":"117.65","minor_units":2`) ||
		!strings.Contains(body, `"currency":"HUF","unit":100,"middle":"31.8671"`) || !strings.Contains(body, `"list_date":"2026-12-02"`) ||
		!strings.Contains(body, `"source":"Narodna banka Srbije"`) {
		t.Fatalf("rates: %d %s", rec.Code, body)
	}

	if rec := serve(&reporter{}, rates{err: ratesvc.ErrNoRates}, me, "/api/v1/exchange-rates"); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "no_rates") {
		t.Fatalf("no rates: %d %s", rec.Code, rec.Body.String())
	}
}
