// Package subscriptions holds the request and response bodies of the
// subscription endpoints (/api/v1/subscriptions).
package subscriptions

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
	"sitnis/pkg/services/subscriptions"
	"sitnis/pkg/subscription"
)

// Limits on a subscription's fields.
const (
	maxName    = 100
	maxWebsite = 2048
)

// Subscription is a recurring payment: every period it becomes an
// expense of its owner, until it is cancelled.
type Subscription struct {
	ID      string `json:"id" format:"uuid"`
	OwnerID string `json:"owner_id" format:"uuid"`
	// AddedBy is who added it; absent once they deleted their account.
	AddedBy string `json:"added_by,omitempty" format:"uuid"`
	// Name is the service, and the merchant of its charges' expenses.
	Name string `json:"name" example:"Netflix"`
	// Amount is one charge, in minor units of Currency.
	Amount   int64  `json:"amount" example:"119900"`
	Currency string `json:"currency" example:"RSD"`
	// Period is how often it is charged; months is N for "months" (every
	// N months, 2 to 24), absent otherwise.
	Period string `json:"period" enums:"weekly,monthly,months,yearly" example:"monthly"`
	Months int    `json:"months,omitempty" example:"3"`
	// NextDueOn is the next charge (a date in Belgrade); for a cancelled
	// subscription, the one it would have had.
	NextDueOn string `json:"next_due_on" format:"date" example:"2027-01-15"`
	// MonthlyAmount is what it costs a month, in minor units: a twelfth
	// of a yearly one, 52/12 of a weekly one.
	MonthlyAmount int64 `json:"monthly_amount" example:"119900"`
	// CancelledAt is when it was cancelled; absent while it is charged.
	CancelledAt string `json:"cancelled_at,omitempty" format:"date-time"`
	// Website is the service's address; absent when none was given.
	Website string `json:"website,omitempty" example:"https://www.netflix.com"`
	// IconStatus says how fetching its icon from Website went: pending
	// while it is fetched, ready when GET /api/v1/subscriptions/{id}/icon
	// has it, failed when it couldn't be (clients show a globe). Absent
	// without a website.
	IconStatus string `json:"icon_status,omitempty" enums:"pending,ready,failed"`
	// IconVersion, when the icon is ready, changes when it does: ask for
	// the icon with ?v=<icon_version> to let the browser keep it.
	IconVersion string `json:"icon_version,omitempty"`
	CreatedAt   string `json:"created_at" format:"date-time"`
} //	@name	Subscription

// IconVersion is the version of a subscription's icon, for caches: when
// it was fetched.
func IconVersion(s models.Subscription) string {
	if s.IconStatus != models.IconReady {
		return ""
	}

	return strconv.FormatInt(s.IconFetchedAt.UnixMilli(), 36)
}

// FromModel converts a subscription for an API response.
func FromModel(s models.Subscription) Subscription {
	out := Subscription{
		ID: dto.FormatID(s.ID), OwnerID: dto.FormatID(s.OwnerID), AddedBy: dto.FormatID(s.AddedBy), Name: s.Name,
		Amount: int64(s.Amount), Currency: s.Currency, Period: s.Period, Months: s.Months,
		NextDueOn:     s.NextDueOn.Format(time.DateOnly),
		MonthlyAmount: subscription.MonthlyEquivalent(subscription.Period{Kind: s.Period, N: s.Months}, int64(s.Amount)),
		Website:       s.Website, IconStatus: s.IconStatus, IconVersion: IconVersion(s),
		CreatedAt: s.CreatedAt.UTC().Format(time.RFC3339),
	}

	if s.CancelledAt != nil {
		out.CancelledAt = s.CancelledAt.UTC().Format(time.RFC3339)
	}

	return out
}

// FromModels converts subscriptions for an API response.
func FromModels(list []models.Subscription) []Subscription {
	out := make([]Subscription, 0, len(list))
	for _, s := range list {
		out = append(out, FromModel(s))
	}

	return out
}

// NormalizeWebsite reads a website as typed ("netflix.com",
// "https://www.netflix.com/rs/"): an http(s) URL with a host, https://
// added when no scheme is given. ok is false for anything else.
func NormalizeWebsite(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", true
	}

	if !strings.Contains(s, "://") {
		s = "https://" + s
	}

	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		strings.ContainsAny(u.Hostname(), " \t") || len(s) > maxWebsite {
		return "", false
	}

	u.Scheme, u.Host, u.Fragment = strings.ToLower(u.Scheme), strings.ToLower(u.Host), ""

	return u.String(), true
}

// parseDay reads a date as YYYY-MM-DD, within reason.
func parseDay(s string) (time.Time, bool) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil || t.Year() < 2000 || t.Year() > 2100 {
		return time.Time{}, false
	}

	return t, true
}

func checkName(v *sienna.ValidationError, name string) {
	if n := utf8.RuneCountInString(strings.TrimSpace(name)); n == 0 || n > maxName {
		v.Add("/name", fmt.Sprintf("must be 1 to %d characters", maxName))
	}
}

func checkCurrency(v *sienna.ValidationError, currency string) {
	if !models.ValidReportCurrency(strings.ToUpper(currency)) {
		v.Add("/currency", "must be one of "+strings.Join(models.ReportCurrencies, ", "))
	}
}

func checkPeriod(v *sienna.ValidationError, period string, months int) {
	if !(subscription.Period{Kind: period, N: months}).Valid() {
		v.Add("/period", fmt.Sprintf("must be weekly, monthly or yearly, or months with months %d to %d",
			subscription.MinMonths, subscription.MaxMonths))
	}
}

// CreateRequest is the body of POST /api/v1/subscriptions.
type CreateRequest struct {
	Name string `json:"name" validate:"required" example:"Netflix"`
	// Amount is one charge, in minor units: para for dinars.
	Amount int64 `json:"amount" validate:"required" example:"119900"`
	// Currency is one of the display currencies; RSD when absent.
	Currency string `json:"currency" enums:"RSD,EUR,USD,CHF,GBP" example:"RSD" default:"RSD"`
	Period   string `json:"period" validate:"required" enums:"weekly,monthly,months,yearly" example:"monthly"`
	// Months is N for period "months": every N months, 2 to 24.
	Months int `json:"months,omitempty" example:"3"`
	// NextDueOn is the first charge, today or later (in Belgrade);
	// charges already paid aren't made.
	NextDueOn string `json:"next_due_on" validate:"required" format:"date" example:"2027-01-15"`
	// Website is the service's address ("netflix.com" is read as
	// https://netflix.com); its icon is fetched in the background.
	Website string `json:"website,omitempty" example:"netflix.com"`
	// OwnerID is the member whose expenses its charges become; the
	// signed-in user when absent.
	OwnerID string `json:"owner_id,omitempty" format:"uuid"`
} //	@name	CreateSubscriptionRequest

// Validate implements sienna.Validator.
func (r CreateRequest) Validate() error {
	var v sienna.ValidationError
	checkName(&v, r.Name)
	if r.Amount <= 0 {
		v.Add("/amount", "must be a positive number of minor units")
	}

	if r.Currency != "" {
		checkCurrency(&v, r.Currency)
	}

	checkPeriod(&v, r.Period, r.Months)
	if _, ok := parseDay(r.NextDueOn); !ok {
		v.Add("/next_due_on", "must be a date, YYYY-MM-DD")
	}

	if _, ok := NormalizeWebsite(r.Website); !ok {
		v.Add("/website", "must be a web address, like netflix.com")
	}

	if id, err := dto.ParseID(r.OwnerID); err != nil || (r.OwnerID != "" && !id.Valid) {
		v.Add("/owner_id", "must be a UUID")
	}

	return v.Err()
}

// ToModel converts a validated request.
func (r CreateRequest) ToModel() models.Subscription {
	currency := strings.ToUpper(r.Currency)
	if currency == "" {
		currency = models.DefaultCurrency
	}

	next, _ := parseDay(r.NextDueOn)
	website, _ := NormalizeWebsite(r.Website)
	owner, _ := dto.ParseID(r.OwnerID)

	return models.Subscription{
		Name: strings.TrimSpace(r.Name), Amount: models.Amount(r.Amount), Currency: currency, Period: r.Period, Months: r.Months,
		NextDueOn: next, Website: website, OwnerID: owner,
	}
}

// UpdateRequest is the body of PATCH /api/v1/subscriptions/{id}: the
// fields to change. The charges made so far stay as they are.
type UpdateRequest struct {
	Name *string `json:"name,omitempty" example:"Netflix"`
	// Amount is what the next charges will be.
	Amount   *int64  `json:"amount,omitempty" example:"129900"`
	Currency *string `json:"currency,omitempty" enums:"RSD,EUR,USD,CHF,GBP"`
	// Period, with months for "months", changes how often it is charged,
	// counting from the next charge.
	Period *string `json:"period,omitempty" enums:"weekly,monthly,months,yearly"`
	Months *int    `json:"months,omitempty"`
	// NextDueOn moves the next charge, today or later; the schedule then
	// counts from it.
	NextDueOn *string `json:"next_due_on,omitempty" format:"date"`
	// Website "" removes it; a new one fetches its icon again.
	Website *string `json:"website,omitempty"`
	OwnerID *string `json:"owner_id,omitempty" format:"uuid"`
} //	@name	UpdateSubscriptionRequest

// Validate implements sienna.Validator.
func (r UpdateRequest) Validate() error {
	var v sienna.ValidationError
	if r.Name != nil {
		checkName(&v, *r.Name)
	}

	if r.Amount != nil && *r.Amount <= 0 {
		v.Add("/amount", "must be a positive number of minor units")
	}

	if r.Currency != nil {
		checkCurrency(&v, *r.Currency)
	}

	if r.Months != nil && r.Period == nil {
		v.Add("/months", "goes with period")
	}

	if r.Period != nil {
		months := 0
		if r.Months != nil {
			months = *r.Months
		}

		checkPeriod(&v, *r.Period, months)
	}

	if r.NextDueOn != nil {
		if _, ok := parseDay(*r.NextDueOn); !ok {
			v.Add("/next_due_on", "must be a date, YYYY-MM-DD")
		}
	}

	if r.Website != nil {
		if _, ok := NormalizeWebsite(*r.Website); !ok {
			v.Add("/website", "must be a web address, like netflix.com")
		}
	}

	if r.OwnerID != nil {
		if id, err := dto.ParseID(*r.OwnerID); err != nil || !id.Valid {
			v.Add("/owner_id", "must be a UUID")
		}
	}

	return v.Err()
}

// ToChange converts a validated request.
func (r UpdateRequest) ToChange() subscriptions.Change {
	var c subscriptions.Change
	if r.Name != nil {
		name := strings.TrimSpace(*r.Name)
		c.Name = &name
	}

	if r.Amount != nil {
		a := models.Amount(*r.Amount)
		c.Amount = &a
	}

	if r.Currency != nil {
		cur := strings.ToUpper(*r.Currency)
		c.Currency = &cur
	}

	c.Period, c.Months = r.Period, r.Months
	if r.NextDueOn != nil {
		next, _ := parseDay(*r.NextDueOn)
		c.NextDueOn = &next
	}

	if r.Website != nil {
		w, _ := NormalizeWebsite(*r.Website)
		c.Website = &w
	}

	if r.OwnerID != nil {
		id, _ := dto.ParseID(*r.OwnerID)
		c.OwnerID = &id
	}

	return c
}

// ResumeRequest is the body of POST /api/v1/subscriptions/{id}/resume.
type ResumeRequest struct {
	// NextDueOn is the next charge, today or later; the schedule counts
	// from it.
	NextDueOn string `json:"next_due_on" validate:"required" format:"date" example:"2027-01-15"`
} //	@name	ResumeSubscriptionRequest

// Validate implements sienna.Validator.
func (r ResumeRequest) Validate() error {
	var v sienna.ValidationError
	if _, ok := parseDay(r.NextDueOn); !ok {
		v.Add("/next_due_on", "must be a date, YYYY-MM-DD")
	}

	return v.Err()
}

// Day returns the validated date.
func (r ResumeRequest) Day() time.Time {
	d, _ := parseDay(r.NextDueOn)
	return d
}

// ParseListQuery reads GET /api/v1/subscriptions' owner_id: the member
// whose subscriptions to list, or invalid for the household's.
func ParseListQuery(q url.Values) (pgtype.UUID, error) {
	var v sienna.ValidationError
	var id pgtype.UUID
	if s := q.Get("owner_id"); s != "" {
		var err error
		if id, err = dto.ParseID(s); err != nil || !id.Valid {
			v.AddParam("owner_id", "must be a UUID")
		}
	}

	return id, v.Err()
}
