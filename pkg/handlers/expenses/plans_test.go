package expenses_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/dusnm/sienna/auth"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	svc "sitnis/pkg/services/expenses"
)

func (f *fakeService) SetPlan(_ context.Context, _ models.Scope, _ pgtype.UUID, p models.Plan) (models.Expense, error) {
	f.gotPlan = p
	if f.err != nil {
		return models.Expense{}, f.err
	}

	e := f.stored
	e.Plan = &p

	return e, nil
}

func (f *fakeService) DeletePlan(context.Context, models.Scope, pgtype.UUID) error {
	return f.err
}

func (f *fakeService) SetUncashed(_ context.Context, _ models.Scope, _ pgtype.UUID, n int, uncashed bool) (models.Expense, error) {
	if f.err != nil {
		return models.Expense{}, f.err
	}

	e := f.stored
	e.Plan = &models.Plan{Method: "cheques", Installments: []models.Installment{{N: n, Uncashed: uncashed}}}

	return e, nil
}

func (f *fakeService) Obligations(_ context.Context, _ models.Scope, owner pgtype.UUID) ([]models.Obligation, []models.ObligationSum, error) {
	f.gotOwnerFilter = owner
	if f.err != nil {
		return nil, nil, f.err
	}

	day := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)

	return []models.Obligation{{ExpenseID: f.stored.ID, OwnerID: f.stored.OwnerID, Merchant: "Gigatron", Currency: "RSD",
			Method: "card", N: 1, Count: 12, DueOn: day, Amount: 500000, Fee: 5000, LastDueOn: day.AddDate(0, 11, 0)}},
		[]models.ObligationSum{{Currency: "RSD", Remaining: 6060000, ThisMonth: 505000}}, nil
}

// fakeSubscriptions adds a monthly subscription of 1.199 RSD, charged
// once more this month, to the obligations.
type fakeSubscriptions struct{}

func (fakeSubscriptions) Obligations(_ context.Context, _ models.Scope, owner pgtype.UUID, sums []models.ObligationSum) (
	[]models.Subscription, []models.ObligationSum, error,
) {
	for i := range sums {
		sums[i].ThisMonth += 119900
		sums[i].SubscriptionsMonthly += 119900
	}

	day := time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC)

	return []models.Subscription{{ID: models.NewID(), OwnerID: owner, Name: "Netflix", Amount: 119900, Currency: "RSD",
		Period: "monthly", AnchorOn: day, NextDueOn: day}}, sums, nil
}

func TestPlanStatuses(t *testing.T) {
	e := storedExpense()
	id := e.ID.String()
	plan := "/api/v1/expenses/" + id + "/plan"
	card := `{"method": "card", "fee": 60000, "count": 12, "first_due_on": "2027-01-15"}`
	cheques := `{"method": "cheques", "installments": [{"due_on": "2027-01-15", "amount": 30000, "cheque_number": "123"},
		{"due_on": "2027-02-15", "amount": 15000}]}`

	for _, c := range []struct {
		name, method, target, body string
		svcErr                     error
		anonymous                  bool
		status                     int
	}{
		{"card", http.MethodPut, plan, card, nil, false, http.StatusOK},
		{"cheques", http.MethodPut, plan, cheques, nil, false, http.StatusOK},
		{"bad method", http.MethodPut, plan, `{"method": "cash", "count": 2, "first_due_on": "2027-01-15"}`, nil, false, http.StatusUnprocessableEntity},
		{"no installments", http.MethodPut, plan, `{"method": "card"}`, nil, false, http.StatusUnprocessableEntity},
		{"too many", http.MethodPut, plan, `{"method": "card", "count": 37, "first_due_on": "2027-01-15"}`, nil, false, http.StatusUnprocessableEntity},
		{"bad date", http.MethodPut, plan, `{"method": "card", "count": 2, "first_due_on": "15.1.2027."}`, nil, false, http.StatusUnprocessableEntity},
		{"both ways", http.MethodPut, plan, `{"method": "deferred", "count": 1, "installments": [{"due_on": "2027-01-15"}]}`, nil, false, http.StatusUnprocessableEntity},
		{"some amounts", http.MethodPut, plan, `{"method": "cheques", "installments": [{"due_on": "2027-01-15", "amount": 100}, {"due_on": "2027-02-15"}]}`, nil, false, http.StatusUnprocessableEntity},
		{"negative fee", http.MethodPut, plan, `{"method": "card", "fee": -1, "count": 2, "first_due_on": "2027-01-15"}`, nil, false, http.StatusUnprocessableEntity},
		{"amounts off", http.MethodPut, plan, cheques, svc.ErrPlanInvalid, false, http.StatusUnprocessableEntity},
		{"refund", http.MethodPut, plan, card, svc.ErrPlanNotAllowed, false, http.StatusUnprocessableEntity},
		{"unknown expense", http.MethodPut, plan, card, svc.ErrNotFound, false, http.StatusNotFound},
		{"anonymous", http.MethodPut, plan, card, nil, true, http.StatusUnauthorized},
		{"delete", http.MethodDelete, plan, "", nil, false, http.StatusNoContent},
		{"delete unknown", http.MethodDelete, plan, "", svc.ErrNotFound, false, http.StatusNotFound},
		{"uncashed", http.MethodPatch, plan + "/installments/2", `{"uncashed": true}`, nil, false, http.StatusOK},
		{"uncashed missing", http.MethodPatch, plan + "/installments/2", `{}`, nil, false, http.StatusUnprocessableEntity},
		{"uncashed bad n", http.MethodPatch, plan + "/installments/zero", `{"uncashed": true}`, nil, false, http.StatusNotFound},
		{"uncashed unknown", http.MethodPatch, plan + "/installments/9", `{"uncashed": true}`, svc.ErrNotFound, false, http.StatusNotFound},
		{"obligations", http.MethodGet, "/api/v1/obligations", "", nil, false, http.StatusOK},
		{"obligations by member", http.MethodGet, "/api/v1/obligations?owner_id=" + id, "", nil, false, http.StatusOK},
		{"obligations bad member", http.MethodGet, "/api/v1/obligations?owner_id=ana", "", nil, false, http.StatusUnprocessableEntity},
		{"obligations anonymous", http.MethodGet, "/api/v1/obligations", "", nil, true, http.StatusUnauthorized},
	} {
		t.Run(c.name, func(t *testing.T) {
			var p auth.Principal = user
			if c.anonymous {
				p = nil
			}

			rec := do(manageRouter(&fakeService{stored: e, err: c.svcErr}, p), c.method, c.target, c.body)
			if rec.Code != c.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, c.status, rec.Body.String())
			}
		})
	}
}

// A generated schedule reaches the service as dated installments, and
// typed amounts as their weights.
func TestSetPlanBody(t *testing.T) {
	s := &fakeService{stored: storedExpense()}
	target := "/api/v1/expenses/" + s.stored.ID.String() + "/plan"

	rec := do(manageRouter(s, user), http.MethodPut, target, `{"method": "card", "fee": 600, "bank": " Intesa ", "count": 3, "first_due_on": "2027-01-31"}`)
	if rec.Code != http.StatusOK || s.gotPlan.Method != "card" || s.gotPlan.Fee != 600 || s.gotPlan.Bank != "Intesa" ||
		len(s.gotPlan.Installments) != 3 || s.gotPlan.Installments[1].DueOn.Format(time.DateOnly) != "2027-02-28" {
		t.Fatalf("%d: %+v", rec.Code, s.gotPlan)
	}

	var body struct {
		Data struct {
			Plan struct {
				Method       string `json:"method"`
				Installments []struct {
					DueOn string `json:"due_on"`
				} `json:"installments"`
			} `json:"plan"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Data.Plan.Installments[2].DueOn != "2027-03-31" {
		t.Fatalf("body %s: %v", rec.Body.String(), err)
	}

	rec = do(manageRouter(s, user), http.MethodPut, target,
		`{"method": "cheques", "installments": [{"due_on": "2027-02-15", "amount": 15000}, {"due_on": "2027-01-15", "amount": 30000, "cheque_number": "AB12"}]}`)
	if rec.Code != http.StatusOK || len(s.gotPlan.Installments) != 2 || s.gotPlan.Installments[0].Weight != 15000 ||
		s.gotPlan.Installments[1].ChequeNumber != "AB12" {
		t.Fatalf("%d: %+v", rec.Code, s.gotPlan)
	}

	rec = do(manageRouter(s, user), http.MethodGet, "/api/v1/obligations?owner_id="+s.stored.ID.String(), "")
	var list struct {
		Data struct {
			Installments []struct {
				N         int    `json:"n"`
				Count     int    `json:"count"`
				LastDueOn string `json:"last_due_on"`
			} `json:"installments"`
			Subscriptions []struct {
				Name          string `json:"name"`
				NextDueOn     string `json:"next_due_on"`
				MonthlyAmount int64  `json:"monthly_amount"`
			} `json:"subscriptions"`
			Sums []struct {
				Remaining            int64 `json:"remaining"`
				ThisMonth            int64 `json:"this_month"`
				SubscriptionsMonthly int64 `json:"subscriptions_monthly"`
			} `json:"sums"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || s.gotOwnerFilter != s.stored.ID ||
		len(list.Data.Installments) != 1 || list.Data.Installments[0].Count != 12 || list.Data.Installments[0].LastDueOn != "2027-12-15" ||
		len(list.Data.Subscriptions) != 1 || list.Data.Subscriptions[0].NextDueOn != "2027-01-20" || list.Data.Subscriptions[0].MonthlyAmount != 119900 ||
		list.Data.Sums[0].ThisMonth != 505000+119900 || list.Data.Sums[0].Remaining != 6060000 || list.Data.Sums[0].SubscriptionsMonthly != 119900 {
		t.Fatalf("obligations %s: %v", rec.Body.String(), err)
	}
}
