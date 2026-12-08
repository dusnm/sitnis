// Package expenses implements the expense endpoints.
package expenses

import (
	"context"
	"net/http"

	"github.com/dusnm/sienna"

	dto "sitnis/pkg/dto/expenses"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
)

// Creator creates expenses; *services/expenses.Service implements it.
type Creator interface {
	Create(ctx context.Context, s models.Scope, e models.Expense) (models.Expense, error)
}

// Create handles POST /api/v1/expenses.
//
//	@Summary		Record an expense
//	@Description	An expense entered by hand; receipts are imported from their QR link instead. Item totals must add up to total (discount lines are negative). id is optional: clients generate UUIDv7s so retries are safe, and creating an existing id again returns the stored expense. owner_id records it for another household member, who is notified; added_by is who entered it.
//	@Tags			expenses
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.CreateRequest	true	"Expense"
//	@Success		201		{object}	apidoc.Envelope{data=dto.Expense}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		409		{object}	apidoc.Problem	"The id belongs to another expense"
//	@Failure		422		{object}	apidoc.Problem	"Invalid fields or category (code validation_error), or the owner isn't a household member (code owner_not_member)"
//	@Router			/api/v1/expenses [post]
func Create(svc Creator) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, ok := identity.Scope(r.Context())
		if !ok {
			return sienna.Unauthorized("Sign in as a user to record expenses.")
		}

		in, err := sienna.DecodeJSON[dto.CreateRequest](r, 256<<10)
		if err != nil {
			return err
		}

		e, err := in.ToModel()
		if err != nil {
			return sienna.BadRequest("The request could not be read.")
		}

		created, err := svc.Create(r.Context(), sc, e)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.Created(w, "/api/v1/expenses/"+created.ID.String(), dto.FromModel(created))
	}
}
