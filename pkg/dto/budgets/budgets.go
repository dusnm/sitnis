// Package budgets holds the API types for a household's budget.
package budgets

import (
	"strings"
	"time"

	"github.com/dusnm/sienna"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
	svc "sitnis/pkg/services/budgets"
)

// Budget is a household's budget as set.
type Budget struct {
	// Amount is in minor units of Currency.
	Amount   int64  `json:"amount" example:"8000000"`
	Currency string `json:"currency" example:"RSD"`
	// StartDay is the day of the month the budget's month starts on.
	StartDay int `json:"start_day" minimum:"1" maximum:"28" example:"1"`
	// Advanced is set when the budget is split by category group.
	Advanced  bool      `json:"advanced"`
	UpdatedAt time.Time `json:"updated_at"`
} //	@name	Budget

// Period is a budget's month, both days included.
type Period struct {
	From string `json:"from" format:"date" example:"2026-12-15"`
	To   string `json:"to" format:"date" example:"2027-01-14"`
} //	@name	BudgetPeriod

// Group is a category group's part of the budget.
type Group struct {
	ID   string `json:"id" format:"uuid"`
	Name string `json:"name"`
	// Code is the default group it stands for (13 is Ostalo, which also
	// counts spending in no group); 0 for the household's own.
	Code int `json:"code"`
	// Share is in basis points (10000 is all of it): the stored split,
	// or the suggested one until there is one.
	Share int `json:"share" example:"3500"`
	// Allotted is the budget's amount by the share; 0 without a budget.
	Allotted int64 `json:"allotted"`
	Spent    int64 `json:"spent"`
	// Locked keeps the share put while the others are moved.
	Locked bool `json:"locked"`
} //	@name	BudgetGroup

// Share is a category group's share in basis points.
type Share struct {
	GroupID string `json:"group_id" format:"uuid"`
	Share   int    `json:"share" minimum:"0" maximum:"10000" example:"3500"`
	// Locked keeps the share put while the others are moved.
	Locked bool `json:"locked,omitempty"`
} //	@name	BudgetShare

// Overview is the household's budget month and its spending against it.
type Overview struct {
	// Budget is null when the household has none: the rest is then about
	// the calendar month, with a proposed amount and split.
	Budget *Budget `json:"budget"`
	Period Period  `json:"period"`
	// DaysLeft counts the days left in the period, today included.
	DaysLeft int    `json:"days_left" example:"21"`
	Currency string `json:"currency" example:"RSD"`
	Spent    int64  `json:"spent"`
	// Remaining is the budget less what was spent: negative when it's over.
	Remaining int64   `json:"remaining"`
	Groups    []Group `json:"groups"`
	// Suggested is the split by the last three months' spending (a typical
	// household's without any).
	Suggested []Share `json:"suggested"`
	// Proposed is an amount by the last three months: their average,
	// rounded to a thousand; 0 without spending.
	Proposed int64 `json:"proposed"`
} //	@name	BudgetOverview

// FromOverview converts an overview.
func FromOverview(o svc.Overview) Overview {
	out := Overview{
		Period:   Period{From: o.From.Format(time.DateOnly), To: o.To.AddDate(0, 0, -1).Format(time.DateOnly)},
		DaysLeft: o.DaysLeft, Currency: o.Currency, Spent: o.Spent, Remaining: o.Remaining, Proposed: o.Proposed,
		Groups: []Group{}, Suggested: []Share{},
	}

	if b := o.Budget; b != nil {
		out.Budget = &Budget{Amount: b.Amount, Currency: b.Currency, StartDay: b.StartDay, Advanced: b.Advanced, UpdatedAt: b.UpdatedAt}
	}

	for _, g := range o.Groups {
		out.Groups = append(out.Groups, Group{ID: dto.FormatID(g.Group.ID), Name: g.Group.Name, Code: g.Group.Code, Share: g.Share, Allotted: g.Allotted, Spent: g.Spent, Locked: g.Locked})
	}

	for _, s := range o.Suggested {
		out.Suggested = append(out.Suggested, Share{GroupID: dto.FormatID(s.GroupID), Share: s.Share})
	}

	return out
}

// Request sets the household's budget.
type Request struct {
	// Amount is in minor units of Currency.
	Amount   int64  `json:"amount" example:"8000000"`
	Currency string `json:"currency" example:"RSD"`
	// StartDay is the day of the month the budget's month starts on; 1
	// when left out.
	StartDay int  `json:"start_day,omitempty" minimum:"1" maximum:"28"`
	Advanced bool `json:"advanced"`
	// Shares replace the split: every share of the household's groups,
	// each once, adding up to 10000. Left out, the split stays as it is.
	Shares []Share `json:"shares,omitempty"`
} //	@name	BudgetRequest

// maxAmount bounds a budget: a trillion in major units.
const maxAmount = 100_000_000_000_000

// Validate implements sienna.Validator.
func (r Request) Validate() error {
	var v sienna.ValidationError
	if r.Amount <= 0 || r.Amount > maxAmount {
		v.Add("/amount", "must be a positive amount in minor units")
	}

	if !models.ValidReportCurrency(r.Currency) {
		v.Add("/currency", "must be one of: "+strings.Join(models.ReportCurrencies, ", "))
	}

	if r.StartDay != 0 && !models.ValidBudgetStartDay(r.StartDay) {
		v.Add("/start_day", "must be between 1 and 28")
	}

	for _, s := range r.Shares {
		if id, err := dto.ParseID(s.GroupID); err != nil || !id.Valid {
			v.Add("/shares", "group_id must be a category group's ID")
			break
		}
	}

	return v.Err()
}

// Model converts the request; it must be valid.
func (r Request) Model() models.Budget {
	b := models.Budget{Amount: r.Amount, Currency: r.Currency, StartDay: max(r.StartDay, 1), Advanced: r.Advanced}
	if r.Shares != nil {
		b.Shares = make([]models.BudgetShare, 0, len(r.Shares))
		for _, s := range r.Shares {
			id, _ := dto.ParseID(s.GroupID)
			b.Shares = append(b.Shares, models.BudgetShare{GroupID: id, Share: s.Share, Locked: s.Locked})
		}
	}

	return b
}
