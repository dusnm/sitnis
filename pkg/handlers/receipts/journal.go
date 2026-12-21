package receipts

import (
	"bytes"
	"context"
	"net/http"
	"strconv"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtoreceipts "sitnis/pkg/dto/receipts"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/pdfreport"
)

// Journals reads receipts as printed; *services/receipts.Service
// implements it.
type Journals interface {
	Journal(ctx context.Context, householdID, expenseID pgtype.UUID) (journal, link string, err error)
}

// Journal handles GET /api/v1/expenses/{id}/journal.
//
//	@Summary		Get a receipt as printed
//	@Description	The fiscal receipt behind an expense as the till printed it, from the Tax Administration portal, and the link its QR code holds: to print a copy, e.g. as proof of purchase for a warranty claim. The portal's answer is cached.
//	@Tags			receipts
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Expense ID"	format(uuid)
//	@Success		200	{object}	apidoc.Envelope{data=dtoreceipts.Journal}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such expense, or the portal doesn't have the receipt or its text (codes receipt_not_on_portal, no_journal)"
//	@Failure		422	{object}	apidoc.Problem	"An expense entered by hand (code not_a_receipt)"
//	@Failure		502	{object}	apidoc.Problem	"The portal's copy doesn't match the QR code (code invalid_portal_receipt)"
//	@Failure		503	{object}	apidoc.Problem	"The portal is unavailable (code portal_unavailable)"
//	@Router			/api/v1/expenses/{id}/journal [get]
func Journal(svc Journals) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, ok := identity.Scope(r.Context())
		if !ok {
			return sienna.Unauthorized("Sign in as a user to print receipts.")
		}

		id, err := dto.ParseID(r.PathValue("id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The expense was not found.")
		}

		journal, link, err := svc.Journal(r.Context(), sc.HouseholdID, id)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoreceipts.Journal{Journal: journal, URL: link})
	}
}

// JournalPDF handles GET /api/v1/expenses/{id}/journal.pdf.
//
//	@Summary		Get a receipt's copy as a PDF
//	@Description	The fiscal receipt behind an expense as the till printed it, with its QR code, as an A4 PDF, at its real size (pages enough for a long one): to keep or send a copy, e.g. as proof of purchase for a warranty claim. The same receipt as GET /api/v1/expenses/{id}/journal.
//	@Tags			receipts
//	@Produce		application/pdf
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Expense ID"	format(uuid)
//	@Success		200	{file}		binary
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such expense, or the portal doesn't have the receipt or its text (codes receipt_not_on_portal, no_journal)"
//	@Failure		422	{object}	apidoc.Problem	"An expense entered by hand (code not_a_receipt)"
//	@Failure		502	{object}	apidoc.Problem	"The portal's copy doesn't match the QR code (code invalid_portal_receipt)"
//	@Failure		503	{object}	apidoc.Problem	"The portal is unavailable (code portal_unavailable)"
//	@Router			/api/v1/expenses/{id}/journal.pdf [get]
func JournalPDF(svc Journals) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, ok := identity.Scope(r.Context())
		if !ok {
			return sienna.Unauthorized("Sign in as a user to save receipts.")
		}

		id, err := dto.ParseID(r.PathValue("id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The expense was not found.")
		}

		journal, link, err := svc.Journal(r.Context(), sc.HouseholdID, id)
		if err != nil {
			return handlererrors.Map(err)
		}

		var buf bytes.Buffer
		if err := pdfreport.Receipt(&buf, journal, link, "Fiskalni račun"); err != nil {
			return err
		}

		h := w.Header()
		h.Set("Content-Type", "application/pdf")
		h.Set("Content-Disposition", `attachment; filename="fiskalni-racun.pdf"`)
		h.Set("Content-Length", strconv.Itoa(buf.Len()))
		h.Set("Cache-Control", "private, no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = buf.WriteTo(w)

		return nil
	}
}
