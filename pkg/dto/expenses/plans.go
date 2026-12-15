package expenses

import (
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtosubs "sitnis/pkg/dto/subscriptions"
	"sitnis/pkg/models"
	"sitnis/pkg/plan"
)

// Limits on a plan's free-text fields, in characters.
const (
	maxBank         = 100
	maxChequeNumber = 40
)

// Plan is how an expense is paid over time; its spending counts when
// each installment falls due, the fee included.
type Plan struct {
	Method string `json:"method" enums:"card,cheques,deferred,other" example:"card"`
	// Fee is what the plan costs on top of the total, in minor units of
	// the expense's currency; spread over the installments equally.
	Fee int64 `json:"fee" example:"60000"`
	// Bank is a free-text label; absent when none was given.
	Bank         string        `json:"bank,omitempty" example:"Intesa"`
	Installments []Installment `json:"installments"`
	// PaidCount is how many installments are paid: their date has passed
	// (in Belgrade) and they aren't marked uncashed.
	PaidCount int `json:"paid_count" example:"3"`
	// Remaining is what is left to pay, fees included, in minor units.
	Remaining int64 `json:"remaining" example:"4545000"`
	// OverChequeLimit, on a cheque plan in dinars, says a cheque (with its
	// fee) is above 5.000 RSD, more than one is usually written for. It is
	// only a warning.
	OverChequeLimit bool `json:"over_cheque_limit"`
} //	@name	ExpensePlan

// Installment is one part of a plan.
type Installment struct {
	// N numbers the installments from 1, in date order.
	N     int    `json:"n" example:"1"`
	DueOn string `json:"due_on" format:"date" example:"2027-01-15"`
	// Value is what was chosen: 1 for equal parts, minor units for an
	// amount typed for it.
	Value  int64 `json:"value" example:"1"`
	Amount int64 `json:"amount" example:"500000"`
	Fee    int64 `json:"fee" example:"5000"`
	// ChequeNumber is the cheque's number, when given.
	ChequeNumber string `json:"cheque_number,omitempty"`
	// Uncashed marks a cheque not cashed yet: it stays open after its date.
	Uncashed bool `json:"uncashed"`
	Paid     bool `json:"paid"`
} //	@name	ExpenseInstallment

// fromPlan converts a plan for an API response.
func fromPlan(p models.Plan) *Plan {
	out := &Plan{
		Method: p.Method, Fee: int64(p.Fee), Bank: p.Bank, Installments: make([]Installment, 0, len(p.Installments)),
		PaidCount: p.PaidCount(), Remaining: int64(p.Remaining()), OverChequeLimit: p.OverChequeLimit,
	}

	for _, in := range p.Installments {
		out.Installments = append(out.Installments, Installment{
			N: in.N, DueOn: in.DueOn.Format(time.DateOnly), Value: in.Weight, Amount: int64(in.Amount), Fee: int64(in.Fee),
			ChequeNumber: in.ChequeNumber, Uncashed: in.Uncashed, Paid: in.Paid,
		})
	}

	return out
}

// SetPlanRequest is the body of PUT /api/v1/expenses/{id}/plan: either
// the installments themselves, or Count and FirstDueOn for that many
// monthly installments of equal amounts.
type SetPlanRequest struct {
	Method string `json:"method" validate:"required" enums:"card,cheques,deferred,other" example:"card"`
	// Fee is what the plan costs on top of the total, in minor units;
	// optional.
	Fee int64 `json:"fee" example:"60000"`
	// Bank is a free-text label, up to 100 characters; optional.
	Bank string `json:"bank" example:"Intesa"`
	// Installments are 1 to 36 parts, put in date order. Give an amount
	// for each (adding up to the expense's total) or for none (the total
	// is spread equally).
	Installments []SetInstallmentBody `json:"installments"`
	// Count and FirstDueOn, instead of Installments: Count (1 to 36)
	// installments a month apart from FirstDueOn, on the same day of the
	// month (or the month's last day).
	Count      int    `json:"count" example:"12"`
	FirstDueOn string `json:"first_due_on" format:"date" example:"2027-01-15"`
} //	@name	SetExpensePlanRequest

// SetInstallmentBody is one installment of a plan being set.
type SetInstallmentBody struct {
	DueOn string `json:"due_on" validate:"required" format:"date" example:"2027-01-15"`
	// Amount is the installment's part of the total in minor units;
	// optional (see SetPlanRequest.Installments).
	Amount *int64 `json:"amount,omitempty" example:"500000"`
	// ChequeNumber is a cheque's number, up to 40 characters; optional.
	ChequeNumber string `json:"cheque_number,omitempty"`
} //	@name	SetExpenseInstallment

// parseDay reads a date as YYYY-MM-DD, within reason (2000 to 2100).
func parseDay(s string) (time.Time, bool) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil || t.Year() < 2000 || t.Year() > 2100 {
		return time.Time{}, false
	}

	return t, true
}

// Validate implements sienna.Validator. Whether typed amounts add up to
// the total is the service's to check.
func (r SetPlanRequest) Validate() error {
	var v sienna.ValidationError
	if !plan.Valid(r.Method) {
		v.Add("/method", "must be card, cheques, deferred or other")
	}

	if r.Fee < 0 {
		v.Add("/fee", "must not be negative")
	}

	if utf8.RuneCountInString(strings.TrimSpace(r.Bank)) > maxBank {
		v.Add("/bank", fmt.Sprintf("must be at most %d characters", maxBank))
	}

	limits := fmt.Sprintf("must be %d to %d", plan.MinInstallments, plan.MaxInstallments)
	switch {
	case len(r.Installments) > 0 && (r.Count != 0 || r.FirstDueOn != ""):
		v.Add("/count", "give installments, or count and first_due_on, not both")
	case len(r.Installments) > 0:
		if len(r.Installments) > plan.MaxInstallments {
			v.Add("/installments", limits+" installments")
		}

		typed := 0
		for i, in := range r.Installments {
			p := fmt.Sprintf("/installments/%d", i)
			if _, ok := parseDay(in.DueOn); !ok {
				v.Add(p+"/due_on", "must be a date (YYYY-MM-DD)")
			}

			if in.Amount != nil {
				typed++
				if *in.Amount <= 0 {
					v.Add(p+"/amount", "must be a positive number of para")
				}
			}

			if utf8.RuneCountInString(strings.TrimSpace(in.ChequeNumber)) > maxChequeNumber {
				v.Add(p+"/cheque_number", fmt.Sprintf("must be at most %d characters", maxChequeNumber))
			}
		}

		if typed != 0 && typed != len(r.Installments) {
			v.Add("/installments", "give an amount for every installment or for none")
		}
	default:
		if r.Count < plan.MinInstallments || r.Count > plan.MaxInstallments {
			v.Add("/count", limits)
		}

		if _, ok := parseDay(r.FirstDueOn); !ok {
			v.Add("/first_due_on", "must be a date (YYYY-MM-DD)")
		}
	}

	return v.Err()
}

// ToModel converts a validated request into a plan whose installments'
// Weight is the amount typed for them, or 0.
func (r SetPlanRequest) ToModel() models.Plan {
	p := models.Plan{Method: r.Method, Fee: models.Amount(r.Fee), Bank: strings.TrimSpace(r.Bank)}
	if len(r.Installments) == 0 {
		first, _ := parseDay(r.FirstDueOn)
		for _, d := range plan.Monthly(first, r.Count) {
			p.Installments = append(p.Installments, models.Installment{DueOn: d})
		}

		return p
	}

	for _, in := range r.Installments {
		d, _ := parseDay(in.DueOn)
		x := models.Installment{DueOn: d, ChequeNumber: strings.TrimSpace(in.ChequeNumber)}
		if in.Amount != nil {
			x.Weight = *in.Amount
		}

		p.Installments = append(p.Installments, x)
	}

	return p
}

// SetUncashedRequest is the body of PATCH
// /api/v1/expenses/{id}/plan/installments/{n}.
type SetUncashedRequest struct {
	// Uncashed marks a cheque as not cashed yet (true), or cashed.
	Uncashed *bool `json:"uncashed" validate:"required"`
} //	@name	SetExpenseInstallmentRequest

// Validate implements sienna.Validator.
func (r SetUncashedRequest) Validate() error {
	var v sienna.ValidationError
	if r.Uncashed == nil {
		v.Add("/uncashed", "is required")
	}

	return v.Err()
}

// Obligation is an open installment: due today or later, or a cheque not
// cashed yet.
type Obligation struct {
	ExpenseID string `json:"expense_id" format:"uuid"`
	OwnerID   string `json:"owner_id" format:"uuid"`
	Merchant  string `json:"merchant"`
	Currency  string `json:"currency" example:"RSD"`
	Method    string `json:"method" enums:"card,cheques,deferred,other"`
	Bank      string `json:"bank,omitempty"`
	// N of Count is which installment it is.
	N            int    `json:"n" example:"4"`
	Count        int    `json:"count" example:"12"`
	DueOn        string `json:"due_on" format:"date" example:"2027-04-15"`
	ChequeNumber string `json:"cheque_number,omitempty"`
	Uncashed     bool   `json:"uncashed"`
	// Amount and Fee are the installment's in minor units of Currency, or
	// with owner_id that member's part of them.
	Amount int64 `json:"amount" example:"500000"`
	Fee    int64 `json:"fee" example:"5000"`
	// LastDueOn is when the plan's last installment falls due.
	LastDueOn string `json:"last_due_on" format:"date" example:"2027-12-15"`
} //	@name	Obligation

// ObligationSum is what is left to pay in one currency, fees included.
type ObligationSum struct {
	Currency string `json:"currency" example:"RSD"`
	// Remaining is all that is left of the installments, ThisMonth what
	// falls due this month in Belgrade (cheques not cashed yet and the
	// active subscriptions' charges included), in minor units.
	Remaining int64 `json:"remaining" example:"4545000"`
	ThisMonth int64 `json:"this_month" example:"505000"`
	// SubscriptionsMonthly is what the active subscriptions cost a month;
	// they have no end, so they aren't in Remaining.
	SubscriptionsMonthly int64 `json:"subscriptions_monthly" example:"119900"`
} //	@name	ObligationSum

// Obligations is the body of GET /api/v1/obligations.
type Obligations struct {
	// Installments are the open installments, soonest first.
	Installments []Obligation `json:"installments"`
	// Subscriptions are the household's subscriptions (see GET
	// /api/v1/subscriptions): active, soonest charge first, then
	// cancelled.
	Subscriptions []dtosubs.Subscription `json:"subscriptions"`
	// Sums are by currency, the largest first.
	Sums []ObligationSum `json:"sums"`
} //	@name	Obligations

// FromObligations converts open installments, subscriptions and their
// sums for an API response.
func FromObligations(list []models.Obligation, subs []models.Subscription, sums []models.ObligationSum) Obligations {
	out := Obligations{
		Installments: make([]Obligation, 0, len(list)), Subscriptions: dtosubs.FromModels(subs),
		Sums: make([]ObligationSum, 0, len(sums)),
	}
	for _, o := range list {
		out.Installments = append(out.Installments, Obligation{
			ExpenseID: dto.FormatID(o.ExpenseID), OwnerID: dto.FormatID(o.OwnerID), Merchant: o.Merchant, Currency: o.Currency,
			Method: o.Method, Bank: o.Bank, N: o.N, Count: o.Count, DueOn: o.DueOn.Format(time.DateOnly),
			ChequeNumber: o.ChequeNumber, Uncashed: o.Uncashed, Amount: int64(o.Amount), Fee: int64(o.Fee),
			LastDueOn: o.LastDueOn.Format(time.DateOnly),
		})
	}

	for _, s := range sums {
		out.Sums = append(out.Sums, ObligationSum{Currency: s.Currency, Remaining: int64(s.Remaining), ThisMonth: int64(s.ThisMonth),
			SubscriptionsMonthly: int64(s.SubscriptionsMonthly)})
	}

	return out
}

// ParseObligationsQuery reads GET /api/v1/obligations' owner_id: the
// member whose part to list, or invalid for the whole household's.
func ParseObligationsQuery(q url.Values) (pgtype.UUID, error) {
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
