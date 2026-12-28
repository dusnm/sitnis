// Package stats implements the spending report and exchange rate
// endpoints.
package stats

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dusnm/sienna"

	"sitnis/pkg/dto"
	dtorep "sitnis/pkg/dto/reports"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	"sitnis/pkg/repositories/stats"
	ratesvc "sitnis/pkg/services/rates"
	"sitnis/pkg/services/reports"
)

// Reporter builds reports; *services/reports.Service implements it.
type Reporter interface {
	Report(ctx context.Context, sc models.Scope, q reports.Query) (reports.Report, error)
}

// Rates gives today's list; *services/rates.Service implements it.
type Rates interface {
	Latest(ctx context.Context) (models.RateList, error)
}

// DayRates gives the list in effect on a day; *services/rates.Service
// implements it.
type DayRates interface {
	On(ctx context.Context, day time.Time) (models.RateList, error)
}

// MaxRateDays caps the days one GET /api/v1/exchange-rates/days asks for.
const MaxRateDays = 100

// Get handles GET /api/v1/stats.
//
//	@Summary		Spending report
//	@Description	Your household's spending in a period, in your currency (see the profile): an amount in another currency keeps its dinar value at the National Bank of Serbia's official middle rate in effect on the day it counts, and is shown in a currency other than dinars at today's rate (rates says which lists; unconverted lists what had no rate). Periods are whole days in Belgrade time. Totals, per category (from item lines; what items don't account for is uncategorized), over time (per day up to a month, per week up to 3 months, else per month), the 10 top merchants, the 5 most expensive item lines, per member in a shared household, and the same-length previous period (for a calendar week, month or year still in progress, only up to the same date).
//	@Tags			stats
//	@Produce		json
//	@Security		BearerAuth
//	@Param			period		query		string	false	"week: last 7 days; calendar_week: Monday–Sunday; month: last 30 days; calendar_month; months: last n calendar months; calendar_year; custom: from–to"																																Enums(week, calendar_week, month, calendar_month, months, calendar_year, custom)	default(calendar_month)
//	@Param			n			query		int		false	"Months for period=months"																																																															minimum(1)																			maximum(24)	default(3)
//	@Param			offset		query		int		false	"0 for the current period, -1 the one before, …"																																																									maximum(0)																			default(0)
//	@Param			from		query		string	false	"First day, for period=custom"																																																														format(date)
//	@Param			to			query		string	false	"Last day (included), for period=custom"																																																											format(date)
//	@Param			owner_id	query		string	false	"Only expenses this member added"																																																													format(uuid)
//	@Param			currency	query		string	false	"Report currency (default: yours)"																																																													Enums(RSD, EUR, USD, CHF, GBP)
//	@Param			basis		query		string	false	"paid: an expense with a payment plan counts installment by installment on their dates (midnight, Belgrade time), each with its part of the fee; bought: all of it, and the whole fee, when it was bought. The fees are a line of their own in by_category and by_group (fees)."	Enums(paid, bought)	default(paid)
//	@Success		200			{object}	apidoc.Envelope{data=dtorep.Stats}
//	@Failure		401			{object}	apidoc.Problem	"Not signed in"
//	@Failure		422			{object}	apidoc.Problem	"Invalid parameters (code validation_error)"
//	@Router			/api/v1/stats [get]
func Get(svc Reporter) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, ok := identity.Scope(r.Context())
		if !ok {
			return sienna.Unauthorized("Sign in as a user to see reports.")
		}

		q, err := parse(r)
		if err != nil {
			return err
		}

		rep, err := svc.Report(r.Context(), sc, q)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtorep.FromReport(rep))
	}
}

func parse(r *http.Request) (reports.Query, error) {
	v := r.URL.Query()
	var bad sienna.ValidationError
	q := reports.Query{Spec: reports.Spec{Kind: reports.Kind(strings.TrimSpace(v.Get("period")))}}
	if q.Spec.Kind == "" {
		q.Spec.Kind = reports.CalendarMonth
	}

	num := func(name string, def int) int {
		s := strings.TrimSpace(v.Get(name))
		if s == "" {
			return def
		}

		n, err := strconv.Atoi(s)
		if err != nil {
			bad.AddParam(name, "must be a whole number")
		}

		return n
	}

	q.Spec.N = num("n", 3)
	q.Spec.Offset = num("offset", 0)
	q.Spec.From, q.Spec.To = v.Get("from"), v.Get("to")

	if s := v.Get("owner_id"); s != "" {
		id, err := dto.ParseID(s)
		if err != nil || !id.Valid {
			bad.AddParam("owner_id", "must be a UUID")
		}
		q.Owner = id
	}

	if c := v.Get("currency"); c != "" {
		if !models.ValidReportCurrency(c) {
			bad.AddParam("currency", "must be one of: "+strings.Join(models.ReportCurrencies, ", "))
		}
		q.Currency = c
	}

	switch b := stats.Basis(v.Get("basis")); b {
	case "", stats.Paid, stats.Bought:
		q.Basis = b
	default:
		bad.AddParam("basis", "must be one of: paid, bought")
	}

	return q, bad.Err()
}

// ExchangeRates handles GET /api/v1/exchange-rates.
//
//	@Summary		Today's exchange rates
//	@Description	The National Bank of Serbia's official middle rates in effect today (the latest list; weekends and holidays keep the last one), exactly as the server converts with them. Show the source with converted amounts.
//	@Tags			stats
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtorep.RateList}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		503	{object}	apidoc.Problem	"No rates fetched yet (code no_rates)"
//	@Router			/api/v1/exchange-rates [get]
func ExchangeRates(rates Rates) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		list, err := rates.Latest(r.Context())
		if err != nil {
			return handlererrors.Map(err)
		}

		w.Header().Set("Cache-Control", "private, max-age=300")

		return sienna.OK(w, dtorep.FromRateList(list))
	}
}

// ExchangeRatesOn handles GET /api/v1/exchange-rates/days.
//
//	@Summary		Exchange rates of past days
//	@Description	The National Bank of Serbia's official middle rate lists in effect on the days asked for, as the server fixes an expense's dinar value with the list of its own day (in Belgrade; shown in another currency, at today's): the latest list dated on or before the day (weekends and holidays keep the last one), today's for a day still to come, and for a day before every list the server has, the earliest one. days maps each day to its list's date; a day is left out when the server has no list at all.
//	@Tags			stats
//	@Produce		json
//	@Security		BearerAuth
//	@Param			day	query		[]string	true	"Days, YYYY-MM-DD (repeat the parameter, at most 100)"	collectionFormat(multi)
//	@Success		200	{object}	apidoc.Envelope{data=dtorep.RatesOnDays}
//	@Failure		400	{object}	apidoc.Problem	"No day, too many, or one not YYYY-MM-DD"
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/exchange-rates/days [get]
func ExchangeRatesOn(rates DayRates) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		var bad sienna.ValidationError
		raw := r.URL.Query()["day"]
		switch {
		case len(raw) == 0:
			bad.AddParam("day", "is required")
		case len(raw) > MaxRateDays:
			bad.AddParam("day", "at most "+strconv.Itoa(MaxRateDays)+" days")
		}

		days := make([]time.Time, 0, len(raw))
		for _, s := range raw {
			d, err := time.Parse(time.DateOnly, s)
			if err != nil {
				bad.AddParam("day", "must be YYYY-MM-DD")
				break
			}
			days = append(days, d)
		}

		if err := bad.Err(); err != nil {
			return err
		}

		lists := map[time.Time]models.RateList{}
		on := map[string]string{}
		for _, d := range days {
			list, err := rates.On(r.Context(), d)
			if errors.Is(err, ratesvc.ErrNoRates) {
				continue
			}
			if err != nil {
				return handlererrors.Map(err)
			}

			lists[list.Date] = list
			on[d.Format(time.DateOnly)] = list.Date.Format(time.DateOnly)
		}

		w.Header().Set("Cache-Control", "private, max-age=300")

		return sienna.OK(w, dtorep.FromRatesOn(on, lists))
	}
}
