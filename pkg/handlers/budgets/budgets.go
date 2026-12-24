// Package budgets implements the household budget endpoints.
package budgets

import (
	"context"
	"net/http"
	"strings"

	"github.com/dusnm/sienna"

	dto "sitnis/pkg/dto/budgets"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	svc "sitnis/pkg/services/budgets"
)

// Service reads and changes budgets; *services/budgets.Service implements it.
type Service interface {
	View(ctx context.Context, sc models.Scope, currency string) (svc.Overview, error)
	Put(ctx context.Context, sc models.Scope, b models.Budget) (models.Budget, error)
	Delete(ctx context.Context, sc models.Scope) error
}

func scope(r *http.Request) (models.Scope, error) {
	sc, ok := identity.Scope(r.Context())
	if !ok {
		return models.Scope{}, sienna.Unauthorized("Sign in as a user to manage the budget.")
	}

	return sc, nil
}

// Get handles GET /api/v1/budget.
//
//	@Summary		Get the household's budget
//	@Description	The household's budget and its month so far: what the household spent (as Statistika counts it, when paid), what's left, and the split by category group. Without a budget, the calendar month in the currency asked for, with a proposed amount and split from the last three months.
//	@Tags			budget
//	@Produce		json
//	@Security		BearerAuth
//	@Param			currency	query		string	false	"Currency without a budget; yours by default"	Enums(RSD, EUR, USD, CHF, GBP)
//	@Success		200			{object}	apidoc.Envelope{data=dto.Overview}
//	@Failure		401			{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/budget [get]
func Get(s Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		cur := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("currency")))
		if cur != "" && !models.ValidReportCurrency(cur) {
			return sienna.Unprocessable("The currency must be one of: " + strings.Join(models.ReportCurrencies, ", ") + ".")
		}

		o, err := s.View(r.Context(), sc, cur)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dto.FromOverview(o))
	}
}

// Put handles PUT /api/v1/budget.
//
//	@Summary		Set the household's budget
//	@Description	Creates or replaces the household's budget; any member may. Shares, when given, replace the split by category group.
//	@Tags			budget
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.Request	true	"Budget"
//	@Success		200		{object}	apidoc.Envelope{data=dto.Overview}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		422		{object}	apidoc.Problem	"A value out of range (code validation_error), or a split that isn't of the household's groups or doesn't add up to 10000 (code invalid_budget_shares)"
//	@Router			/api/v1/budget [put]
func Put(s Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dto.Request](r, 16<<10)
		if err != nil {
			return err
		}

		if _, err := s.Put(r.Context(), sc, in.Model()); err != nil {
			return handlererrors.Map(err)
		}

		o, err := s.View(r.Context(), sc, "")
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dto.FromOverview(o))
	}
}

// Delete handles DELETE /api/v1/budget.
//
//	@Summary		Remove the household's budget
//	@Description	Removes the household's budget and its split.
//	@Tags			budget
//	@Security		BearerAuth
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"The household has no budget"
//	@Router			/api/v1/budget [delete]
func Delete(s Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		if err := s.Delete(r.Context(), sc); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}
