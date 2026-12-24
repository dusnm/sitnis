// Package budgets keeps a household's budget: how much it means to spend
// in a month from a chosen day, optionally split by category group, and
// how much of it is left, from the same spending Statistika reports.
package budgets

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/services/reports"
	"sitnis/pkg/taxonomy"
)

var (
	// ErrNotFound is returned when the household has no budget.
	ErrNotFound = errors.New("budgets: no budget")
	// ErrInvalidShares is returned for a split that doesn't name the
	// household's own groups, each once, adding up to models.WholeBudget.
	ErrInvalidShares = errors.New("budgets: invalid shares")
)

// HistoryPeriods is how many budget months before the current one the
// suggested split and amount go by.
const HistoryPeriods = 3

// Store keeps budgets; *repositories/budgets.Repository implements it.
type Store interface {
	Get(ctx context.Context, householdID pgtype.UUID) (models.Budget, error)
	Put(ctx context.Context, b models.Budget) (models.Budget, error)
	Delete(ctx context.Context, householdID pgtype.UUID) error
}

// Groups lists a household's category groups;
// *repositories/categories.Repository implements it.
type Groups interface {
	Groups(ctx context.Context, householdID pgtype.UUID) ([]models.CategoryGroup, error)
}

// Reporter sums spending; *services/reports.Service implements it.
type Reporter interface {
	Report(ctx context.Context, sc models.Scope, q reports.Query) (reports.Report, error)
}

// Service reads and changes budgets.
type Service struct {
	store   Store
	groups  Groups
	reports Reporter
	loc     *time.Location
	now     func() time.Time
}

// New creates the service; budget months start at midnight in loc.
func New(store Store, groups Groups, reporter Reporter, loc *time.Location) *Service {
	return &Service{store: store, groups: groups, reports: reporter, loc: loc, now: time.Now}
}

// Overview is a household's budget month: the budget, if it has one, and
// the household's spending against it.
type Overview struct {
	// Budget is nil when the household has none; the rest is then the
	// current calendar month, with a suggested amount and split.
	Budget *models.Budget
	// From is the month's first day, To the day after its last.
	From, To time.Time
	// DaysLeft counts the days left in it, today included.
	DaysLeft int
	// Currency is what the amounts are in: the budget's, or the one asked
	// for without one.
	Currency string
	Spent    int64
	// Remaining is the budget less what was spent; negative when it's
	// over, zero without a budget.
	Remaining int64
	// Groups are the household's category groups, in its order, with
	// their share of the budget (the stored split, or the suggestion)
	// and what was spent in each. Spending in no group (items not sorted
	// yet, payment plans' fees) counts in Ostalo.
	Groups []GroupLine
	// Suggested is the split by the last HistoryPeriods months' spending,
	// or a typical household's without any.
	Suggested []models.BudgetShare
	// Proposed is a budget amount by the last HistoryPeriods months: their
	// average, rounded to a thousand; zero without spending.
	Proposed int64
}

// GroupLine is one category group in a budget.
type GroupLine struct {
	Group models.CategoryGroup
	// Share is in basis points of models.WholeBudget; Allotted is the
	// budget's amount by it.
	Share    int
	Allotted int64
	Spent    int64
	// Locked keeps the share put while the others are moved.
	Locked bool
}

// View returns the household's budget month. Without a budget, it's
// the calendar month in currency (the user's own when empty).
func (s *Service) View(ctx context.Context, sc models.Scope, currency string) (Overview, error) {
	var budget *models.Budget
	b, err := s.store.Get(ctx, sc.HouseholdID)
	switch {
	case err == nil:
		budget = &b
		currency = b.Currency
	case !errors.Is(err, repositories.ErrNotFound):
		return Overview{}, err
	}

	start := 1
	if budget != nil {
		start = budget.StartDay
	}

	now := s.now()
	from, to := models.BudgetPeriod(now, start, s.loc)
	today := time.Date(now.In(s.loc).Year(), now.In(s.loc).Month(), now.In(s.loc).Day(), 0, 0, 0, 0, s.loc)
	out := Overview{Budget: budget, From: from, To: to, DaysLeft: int(to.Sub(today).Hours()/24 + 0.5)}

	groups, err := s.groups.Groups(ctx, sc.HouseholdID)
	if err != nil {
		return Overview{}, err
	}

	cur, err := s.spending(ctx, sc, from, to, currency)
	if err != nil {
		return Overview{}, err
	}

	past, err := s.spending(ctx, sc, from.AddDate(0, -HistoryPeriods, 0), from, cur.Currency)
	if err != nil {
		return Overview{}, err
	}

	out.Currency, out.Spent = cur.Currency, cur.Total
	out.Proposed = (past.Total/HistoryPeriods + 50000) / 100000 * 100000

	spent, history := byGroup(groups, cur), byGroup(groups, past)
	suggested := suggest(groups, history)
	for i, g := range groups {
		out.Suggested = append(out.Suggested, models.BudgetShare{GroupID: g.ID, Share: suggested[i]})
	}

	shares := suggested
	var allotted []int64
	locked := map[pgtype.UUID]bool{}
	if budget != nil {
		for _, s := range budget.Shares {
			locked[s.GroupID] = s.Locked
		}

		shares = normalize(groups, budget.Shares, suggested)
		w := make([]int64, len(shares))
		for i, v := range shares {
			w[i] = int64(v)
		}

		allotted = models.Apportion(budget.Amount, w)
		out.Remaining = budget.Amount - out.Spent
	}

	for i, g := range groups {
		line := GroupLine{Group: g, Share: shares[i], Spent: spent[i], Locked: locked[g.ID]}
		if allotted != nil {
			line.Allotted = allotted[i]
		}

		out.Groups = append(out.Groups, line)
	}

	return out, nil
}

// spending reports the household's spending from from to to (exclusive)
// in currency, counted when paid, as Statistika counts it.
func (s *Service) spending(ctx context.Context, sc models.Scope, from, to time.Time, currency string) (reports.Report, error) {
	return s.reports.Report(ctx, sc, reports.Query{
		Spec:     reports.Spec{Kind: reports.Custom, From: from.Format(time.DateOnly), To: to.AddDate(0, 0, -1).Format(time.DateOnly)},
		Currency: currency,
	})
}

// byGroup sums a report's group lines by the household's groups, in their
// order; spending in no group goes to Ostalo.
func byGroup(groups []models.CategoryGroup, r reports.Report) []int64 {
	at := map[pgtype.UUID]int{}
	other := -1
	for i, g := range groups {
		at[g.ID] = i
		if g.Code == taxonomy.Other {
			other = i
		}
	}

	out := make([]int64, len(groups))
	for _, l := range r.Groups {
		i, ok := at[l.ID]
		if !l.ID.Valid || !ok {
			i = other
		}

		if i >= 0 {
			out[i] += l.Total
		}
	}

	return out
}

// suggest splits a budget by past spending per group, or, without any, by
// a typical household's (taxonomy.BudgetShares); a household's own groups
// get none of that.
func suggest(groups []models.CategoryGroup, history []int64) []int {
	w := history
	var sum int64
	for _, v := range w {
		sum += v
	}

	if sum <= 0 {
		w = make([]int64, len(groups))
		for i, g := range groups {
			if g.Code > 0 && g.Code <= taxonomy.MaxGroup {
				w[i] = int64(taxonomy.BudgetShares[g.Code])
			}
		}
	}

	return shares(w)
}

// normalize returns the stored split for the household's groups now: a
// deleted group's share goes to the rest in proportion, a new group has
// none. A split with nothing left is the suggestion.
func normalize(groups []models.CategoryGroup, stored []models.BudgetShare, suggested []int) []int {
	by := map[pgtype.UUID]int{}
	for _, s := range stored {
		by[s.GroupID] = s.Share
	}

	w := make([]int64, len(groups))
	var sum int64
	for i, g := range groups {
		w[i] = int64(by[g.ID])
		sum += w[i]
	}

	if sum == 0 {
		return suggested
	}

	return shares(w)
}

func shares(w []int64) []int {
	parts := models.Apportion(models.WholeBudget, w)
	out := make([]int, len(parts))
	for i, p := range parts {
		out[i] = int(p)
	}

	return out
}

// Put creates or replaces the household's budget. Its shares, when given,
// must name each of the household's groups at most once and add up to
// models.WholeBudget; nil keeps the stored split.
func (s *Service) Put(ctx context.Context, sc models.Scope, b models.Budget) (models.Budget, error) {
	b.HouseholdID = sc.HouseholdID
	if b.Shares != nil {
		groups, err := s.groups.Groups(ctx, sc.HouseholdID)
		if err != nil {
			return models.Budget{}, err
		}

		if !validShares(groups, b.Shares) {
			return models.Budget{}, ErrInvalidShares
		}
	}

	out, err := s.store.Put(ctx, b)
	if errors.Is(err, repositories.ErrNotFound) {
		// A group deleted meanwhile.
		return models.Budget{}, ErrInvalidShares
	}

	return out, err
}

func validShares(groups []models.CategoryGroup, shares []models.BudgetShare) bool {
	known := map[pgtype.UUID]bool{}
	for _, g := range groups {
		known[g.ID] = true
	}

	seen := map[pgtype.UUID]bool{}
	sum := 0
	for _, s := range shares {
		if !known[s.GroupID] || seen[s.GroupID] || s.Share < 0 || s.Share > models.WholeBudget {
			return false
		}

		seen[s.GroupID] = true
		sum += s.Share
	}

	return sum == models.WholeBudget
}

// Delete removes the household's budget; ErrNotFound without one.
func (s *Service) Delete(ctx context.Context, sc models.Scope) error {
	err := s.store.Delete(ctx, sc.HouseholdID)
	if errors.Is(err, repositories.ErrNotFound) {
		return ErrNotFound
	}

	return err
}
