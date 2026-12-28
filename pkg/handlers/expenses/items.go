package expenses

import (
	"net/http"

	"github.com/dusnm/sienna"

	dtoexpenses "sitnis/pkg/dto/expenses"
	"sitnis/pkg/handlers/handlererrors"
)

// ListItems handles GET /api/v1/items.
//
//	@Summary		List expense items
//	@Description	The user's items across all expenses, each with its expense's id, time, currency and merchant. Filters combine with AND; category_id and category_source repeat (any of), and uncategorized=true with category_id means those categories or none. Paged by limit and offset (meta and a Link header); meta.sums is the matching items' totals by currency over every page; an invalid limit or offset is 400, invalid filters 422.
//	@Tags			items
//	@Produce		json
//	@Security		BearerAuth
//	@Param			category_id		query		[]string	false	"In any of these categories"	collectionFormat(multi)	format(uuid)
//	@Param			uncategorized	query		bool		false	"Without a category (with category_id: or in those)"
//	@Param			category_source	query		[]string	false	"How the category was set"	collectionFormat(multi)	Enums(user, learned, price_list, shop)
//	@Param			min_total		query		int			false	"Line total at least (para)"
//	@Param			max_total		query		int			false	"Line total at most (para)"
//	@Param			from			query		string		false	"Expense issued at or after (RFC 3339)"	format(date-time)
//	@Param			to				query		string		false	"Expense issued before (RFC 3339)"		format(date-time)
//	@Param			q				query		string		false	"Item name contains (case-insensitive)"
//	@Param			merchant		query		string		false	"Merchant name contains (case-insensitive)"
//	@Param			bookmarked		query		bool		false	"Only items of the expenses you bookmarked"
//	@Param			outside			query		string		false	"Only lines that count as spending (counted), or that people outside the household had some of (outside)"	Enums(counted, outside)
//	@Param			tax_id			query		string		false	"Merchant PIB"
//	@Param			expense_id		query		string		false	"Items of this expense"					format(uuid)
//	@Param			owner_id		query		string		false	"Items of expenses this member added"	format(uuid)
//	@Param			currency		query		string		false	"ISO 4217 currency"
//	@Param			sort			query		string		false	"Order"			Enums(newest, oldest, total_desc, total_asc)	default(newest)
//	@Param			limit			query		int			false	"Page size"		minimum(1)										maximum(500)	default(20)
//	@Param			offset			query		int			false	"Items to skip"	minimum(0)										default(0)
//	@Success		200				{object}	apidoc.PaginatedEnvelope{data=[]dtoexpenses.ItemDetails,meta=dtoexpenses.SummedPageMeta}
//	@Failure		400				{object}	apidoc.Problem	"Invalid limit or offset"
//	@Failure		401				{object}	apidoc.Problem	"Not signed in"
//	@Failure		422				{object}	apidoc.Problem	"Invalid filter (code validation_error)"
//	@Router			/api/v1/items [get]
func ListItems(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		page, err := sienna.ParsePage(r, dtoexpenses.DefaultItemLimit, dtoexpenses.MaxItemLimit)
		if err != nil {
			return err
		}

		f, err := dtoexpenses.ParseItemQuery(r.URL.Query())
		if err != nil {
			return err
		}

		items, total, err := svc.ListItems(r.Context(), sc, f, page.Limit, page.Offset)
		if err != nil {
			return handlererrors.Map(err)
		}

		page.Total, page.Extra = total.Count, dtoexpenses.FromTotals(total)

		return sienna.Paginated(w, r, dtoexpenses.FromListedItems(items), page)
	}
}

// GetItem handles GET /api/v1/items/{id}.
//
//	@Summary		Get an expense item
//	@Description	One item with its expense's id, time, currency and merchant.
//	@Tags			items
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Item ID"	format(uuid)
//	@Success		200	{object}	apidoc.Envelope{data=dtoexpenses.ItemDetails}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such item"
//	@Router			/api/v1/items/{id} [get]
func GetItem(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The item was not found.")
		if err != nil {
			return err
		}

		it, err := svc.GetItem(r.Context(), sc, id)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.FromListedItem(it))
	}
}

// ItemPrices handles GET /api/v1/items/{id}/prices.
//
//	@Summary		Price history of an item's product
//	@Description	What the household paid for the product over time, newest first, at most 200 purchases: items with the same barcode (in any shop) or printed with the same name (ignoring case, diacritics and spacing). A receipt is one purchase however many lines it has the product on; discounts are left out. unit_price is the line total over its quantity (per piece, or per kg or litre of weighed goods); previous_unit_price is that of the purchase before it in the same currency.
//	@Tags			items
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Item ID"	format(uuid)
//	@Success		200	{object}	apidoc.Envelope{data=dtoexpenses.PriceHistory}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such item"
//	@Router			/api/v1/items/{id}/prices [get]
func ItemPrices(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The item was not found.")
		if err != nil {
			return err
		}

		h, err := svc.PriceHistory(r.Context(), sc, id)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.FromPriceHistory(h))
	}
}
