package expenses

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/audit"

	dtoexpenses "sitnis/pkg/dto/expenses"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/models"
	"sitnis/pkg/services/itemexport"
	"sitnis/pkg/spreadsheet"
)

// Exporter exports the household's items; *services/itemexport.Service
// implements it.
type Exporter interface {
	Export(ctx context.Context, sc models.Scope, f models.ItemFilter, format spreadsheet.Format, currency string) (itemexport.File, error)
}

// ExportItems handles GET /api/v1/items/export.
//
//	@Summary		Export expense items
//	@Description	Every item matching the filters of GET /api/v1/items (no paging; at most 100000) as a spreadsheet: one row per item line with its date and time (Belgrade), shop, PIB, location, name, barcode, quantity, unit price, amount and currency, the amount converted to the currency at today's NBS middle rate, category, group, who added it (in a shared household), how it was categorized and the receipt number; and a second sheet, "O izvozu", describing the filters and the rates used.
//	@Tags			items
//	@Produce		application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
//	@Produce		application/vnd.oasis.opendocument.spreadsheet
//	@Security		BearerAuth
//	@Param			format			query		string		true	"File format"											Enums(xlsx, ods)
//	@Param			convert_to		query		string		false	"Currency for the converted amounts (default: yours)"	Enums(RSD, EUR, USD, CHF, GBP)
//	@Param			category_id		query		[]string	false	"In any of these categories"							collectionFormat(multi)	format(uuid)
//	@Param			uncategorized	query		bool		false	"Without a category (with category_id: or in those)"
//	@Param			category_source	query		[]string	false	"How the category was set"	collectionFormat(multi)	Enums(user, learned, price_list, shop)
//	@Param			min_total		query		int			false	"Line total at least (para)"
//	@Param			max_total		query		int			false	"Line total at most (para)"
//	@Param			from			query		string		false	"Expense issued at or after (RFC 3339)"	format(date-time)
//	@Param			to				query		string		false	"Expense issued before (RFC 3339)"		format(date-time)
//	@Param			q				query		string		false	"Item name contains (case-insensitive)"
//	@Param			merchant		query		string		false	"Merchant name contains (case-insensitive)"
//	@Param			bookmarked		query		bool		false	"Only items of the expenses you bookmarked"
//	@Param			tax_id			query		string		false	"Merchant PIB"
//	@Param			owner_id		query		string		false	"Items of expenses this member added"	format(uuid)
//	@Param			currency		query		string		false	"ISO 4217 currency of the items"
//	@Param			sort			query		string		false	"Order"	Enums(newest, oldest, total_desc, total_asc)	default(newest)
//	@Success		200				{file}		file
//	@Failure		401				{object}	apidoc.Problem	"Not signed in"
//	@Failure		422				{object}	apidoc.Problem	"Invalid format or filter (code validation_error), or too many items (code too_many_items)"
//	@Router			/api/v1/items/export [get]
func ExportItems(svc Exporter) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		q := r.URL.Query()

		var bad sienna.ValidationError
		format, err := spreadsheet.ParseFormat(q.Get("format"))
		if err != nil {
			bad.AddParam("format", "must be xlsx or ods")
		}

		currency := q.Get("convert_to")
		if currency != "" && !models.ValidReportCurrency(currency) {
			bad.AddParam("convert_to", "must be one of the report currencies")
		}

		if err := bad.Err(); err != nil {
			return err
		}

		f, err := dtoexpenses.ParseItemQuery(q)
		if err != nil {
			return err
		}

		file, err := svc.Export(r.Context(), sc, f, format, currency)
		if err != nil {
			return handlererrors.Map(err)
		}

		audit.Add(r.Context(), slog.String("format", string(format)), slog.Int("items", file.Rows))

		h := w.Header()
		h.Set("Content-Type", file.ContentType)
		h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, file.Name))
		h.Set("Content-Length", strconv.Itoa(len(file.Data)))
		h.Set("Cache-Control", "private, no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, err = w.Write(file.Data)

		return err
	}
}
