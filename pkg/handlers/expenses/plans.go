package expenses

import (
	"context"
	"net/http"
	"strconv"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	dtoexpenses "sitnis/pkg/dto/expenses"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/models"
)

// Planner is what the payment plan endpoints need;
// *services/expenses.Service implements it.
type Planner interface {
	SetPlan(ctx context.Context, s models.Scope, id pgtype.UUID, p models.Plan) (models.Expense, error)
	DeletePlan(ctx context.Context, s models.Scope, id pgtype.UUID) error
	SetUncashed(ctx context.Context, s models.Scope, id pgtype.UUID, n int, uncashed bool) (models.Expense, error)
	Obligations(ctx context.Context, s models.Scope, owner pgtype.UUID) ([]models.Obligation, []models.ObligationSum, error)
}

// Subscriptions adds subscriptions to the obligations;
// *services/subscriptions.Service implements it.
type Subscriptions interface {
	Obligations(ctx context.Context, sc models.Scope, owner pgtype.UUID, sums []models.ObligationSum) (
		[]models.Subscription, []models.ObligationSum, error)
}

// SetPlan handles PUT /api/v1/expenses/{id}/plan.
//
//	@Summary		Pay an expense in installments
//	@Description	Makes one of the household's expenses, receipt or manual, paid over time: card installments, post-dated cheques, a deferred payment or another arrangement, in 1 to 36 installments. Give the installments (each with its date, and an amount for each adding up to the total or for none, to spread it equally), or count and first_due_on for that many monthly installments of equal amounts on the same day of the month (or the month's last day). The fee is spread over them equally and counts as spending. It replaces an earlier plan; installments keep their "not cashed yet" mark by number. An installment is paid once its date has passed (in Belgrade). Refunds can't have a plan. A cheque above 5.000 RSD is allowed; the plan's over_cheque_limit says so.
//	@Tags			expenses
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Expense ID"	format(uuid)
//	@Param			body	body		dtoexpenses.SetPlanRequest	true	"Plan"
//	@Success		200		{object}	apidoc.Envelope{data=dtoexpenses.Expense}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		404		{object}	apidoc.Problem	"No such expense"
//	@Failure		422		{object}	apidoc.Problem	"Invalid body (code validation_error), amounts that don't add up to the total (code plan_invalid), or a refund (code plan_not_allowed)"
//	@Router			/api/v1/expenses/{id}/plan [put]
func SetPlan(svc Planner) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtoexpenses.SetPlanRequest](r, 16<<10)
		if err != nil {
			return err
		}

		e, err := svc.SetPlan(r.Context(), sc, id, in.ToModel())
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.FromModel(e))
	}
}

// DeletePlan handles DELETE /api/v1/expenses/{id}/plan.
//
//	@Summary		Stop paying an expense in installments
//	@Description	Removes an expense's payment plan: it counts as paid at once, when it was issued, again. Succeeds when it had none.
//	@Tags			expenses
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Expense ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such expense"
//	@Router			/api/v1/expenses/{id}/plan [delete]
func DeletePlan(svc Planner) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		if err := svc.DeletePlan(r.Context(), sc, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// SetInstallment handles PATCH /api/v1/expenses/{id}/plan/installments/{n}.
//
//	@Summary		Mark a cheque as not cashed yet
//	@Description	Marks installment n of an expense's plan as not cashed yet (uncashed true), or clears the mark. A cheque not cashed stays open after its date: it isn't paid, and GET /api/v1/obligations lists it.
//	@Tags			expenses
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string							true	"Expense ID"			format(uuid)
//	@Param			n		path		int								true	"Installment number"	minimum(1)
//	@Param			body	body		dtoexpenses.SetUncashedRequest	true	"Mark"
//	@Success		200		{object}	apidoc.Envelope{data=dtoexpenses.Expense}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		404		{object}	apidoc.Problem	"No such expense or installment"
//	@Failure		422		{object}	apidoc.Problem	"Invalid body (code validation_error)"
//	@Router			/api/v1/expenses/{id}/plan/installments/{n} [patch]
func SetInstallment(svc Planner) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The installment was not found.")
		if err != nil {
			return err
		}

		n, err := strconv.Atoi(r.PathValue("n"))
		if err != nil || n < 1 {
			return sienna.NotFound("The installment was not found.")
		}

		in, err := sienna.DecodeJSON[dtoexpenses.SetUncashedRequest](r, 4<<10)
		if err != nil {
			return err
		}

		e, err := svc.SetUncashed(r.Context(), sc, id, n, *in.Uncashed)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.FromModel(e))
	}
}

// Obligations handles GET /api/v1/obligations.
//
//	@Summary		List what's left to pay
//	@Description	The household's open installments of payment plans, soonest first: due today or later, and cheques marked as not cashed yet. Each names its expense, which installment of how many it is, its date, amount and fee, and when its plan ends. subscriptions are the household's subscriptions, active and cancelled (see GET /api/v1/subscriptions). sums are what's left to pay by currency: remaining of the installments, fees included; this_month what falls due this month (Belgrade), the active subscriptions' charges included; subscriptions_monthly what the subscriptions cost a month. With owner_id, only plans of expenses that member has a part of, with their part of each installment, and that member's subscriptions.
//	@Tags			expenses
//	@Produce		json
//	@Security		BearerAuth
//	@Param			owner_id	query		string	false	"Only this member's part"	format(uuid)
//	@Success		200			{object}	apidoc.Envelope{data=dtoexpenses.Obligations}
//	@Failure		401			{object}	apidoc.Problem	"Not signed in"
//	@Failure		422			{object}	apidoc.Problem	"Invalid owner_id (code validation_error)"
//	@Router			/api/v1/obligations [get]
func Obligations(svc Planner, subs Subscriptions) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		owner, err := dtoexpenses.ParseObligationsQuery(r.URL.Query())
		if err != nil {
			return err
		}

		list, sums, err := svc.Obligations(r.Context(), sc, owner)
		if err != nil {
			return handlererrors.Map(err)
		}

		subscribed, sums, err := subs.Obligations(r.Context(), sc, owner, sums)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.FromObligations(list, subscribed, sums))
	}
}
