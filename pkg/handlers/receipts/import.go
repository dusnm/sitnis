// Package receipts implements the receipt import endpoint.
package receipts

import (
	"context"
	"net/http"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtoexpenses "sitnis/pkg/dto/expenses"
	dtoreceipts "sitnis/pkg/dto/receipts"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
)

// Importer imports receipts; *services/receipts.Service implements it.
type Importer interface {
	Import(ctx context.Context, s models.Scope, link string, ownerID pgtype.UUID) (models.Expense, error)
}

// Import handles POST /api/v1/receipts.
//
//	@Summary		Import a fiscal receipt
//	@Description	Records the expense for the link in a receipt's QR code, decoded offline: invoice number, time and total (negative for a refund). The merchant and items are fetched from the Tax Administration portal in the background; until then merchant is empty and items is empty. Training, pro forma and copy receipts are refused. With owner_id the expense is another household member's, who is notified.
//	@Tags			receipts
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dtoreceipts.ImportRequest	true	"The QR code's link"
//	@Success		201		{object}	apidoc.Envelope{data=dtoexpenses.Expense}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		409		{object}	apidoc.Problem	"The receipt was already imported"
//	@Failure		422		{object}	apidoc.Problem	"Not a valid receipt link, not a purchase, or the owner isn't a household member (code owner_not_member)"
//	@Router			/api/v1/receipts [post]
func Import(svc Importer) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, ok := identity.Scope(r.Context())
		if !ok {
			return sienna.Unauthorized("Sign in as a user to import receipts.")
		}

		in, err := sienna.DecodeJSON[dtoreceipts.ImportRequest](r, 8<<10)
		if err != nil {
			return err
		}

		ownerID, err := dto.ParseID(in.OwnerID)
		if err != nil {
			return sienna.BadRequest("The request could not be read.")
		}

		e, err := svc.Import(r.Context(), sc, in.URL, ownerID)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.Created(w, "/api/v1/expenses/"+e.ID.String(), dtoexpenses.FromModel(e))
	}
}
