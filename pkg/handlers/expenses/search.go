package expenses

import (
	"net/http"

	"github.com/dusnm/sienna"

	dtoexpenses "sitnis/pkg/dto/expenses"
	"sitnis/pkg/handlers/handlererrors"
)

// Search handles GET /api/v1/search.
//
//	@Summary		Search the household's names
//	@Description	What the typed letters find in your household, for a search field that suggests as you type: up to 5 merchants and 5 item names (as printed, the most bought first, each with how many expenses or items and when it was last bought), 5 categories and 5 category groups (by name). Letters match anywhere in a name, without regard to case or Serbian diacritics (c finds č and ć, dj finds đ). To list what a suggestion stands for, filter GET /api/v1/expenses by merchant, GET /api/v1/items by q, or either by category_id or category_group_id.
//	@Description
//	@Description	q can also hold an amount, in currency (the one amounts are shown in; RSD when absent, or when there's no exchange rate for it): >3000, >=3000 (or ≥), <3000, <=3000 (or ≤), =3000 (what rounds to it), ~3000 (within 10%) or 1000-3000, written 3000, 3.000, 3.000,50 or 12.5. Bounds combine (>1000 <3000); = and ~ stand alone. Amounts in other currencies are compared at today's NBS middle rates. With an amount, merchants count only receipts whose total is that amount, items only lines of it, up to 5 such receipts come in expenses (newest first; with words, those whose merchant or an item has them), and price says how the amount was read, with min_total and max_total to filter GET /api/v1/expenses or /items by. Categories and groups need words.
//	@Tags			items
//	@Produce		json
//	@Security		BearerAuth
//	@Param			q			query		string	true	"Words (2 to 100 letters) and/or an amount, e.g. maxi >3000"	maxlength(100)
//	@Param			currency	query		string	false	"Currency the amount is in (ISO 4217)"							example(EUR)
//	@Success		200			{object}	apidoc.Envelope{data=dtoexpenses.SearchResults}
//	@Failure		401			{object}	apidoc.Problem	"Not signed in"
//	@Failure		422			{object}	apidoc.Problem	"q missing, too short or too long, amounts that can't be met or combined, or a bad currency (code validation_error)"
//	@Router			/api/v1/search [get]
func Search(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		q, err := dtoexpenses.ParseSearchQuery(r.URL.Query())
		if err != nil {
			return err
		}

		res, err := svc.Search(r.Context(), sc, q)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.FromSearchResults(res))
	}
}
