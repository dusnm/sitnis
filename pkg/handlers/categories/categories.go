// Package categories implements the category endpoints.
package categories

import (
	"context"
	"net/http"

	"github.com/dusnm/sienna"

	dto "sitnis/pkg/dto/categories"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
)

// Lister lists categories; *services/expenses.Service implements it.
type Lister interface {
	Categories(ctx context.Context, s models.Scope) ([]models.Category, error)
}

// List handles GET /api/v1/categories.
//
//	@Summary		List categories
//	@Description	Your household's categories, shared by its members: the coded ones (code 1-38) in code order, then the household's own by name.
//	@Tags			categories
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=[]dto.Category}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/categories [get]
func List(svc Lister) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, ok := identity.Scope(r.Context())
		if !ok {
			return sienna.Unauthorized("Sign in as a user to see categories.")
		}

		list, err := svc.Categories(r.Context(), sc)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dto.FromModels(list))
	}
}
