package expenses

import (
	"context"
	"net/http"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtoexpenses "sitnis/pkg/dto/expenses"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
)

// Service is everything the expense endpoints need;
// *services/expenses.Service implements it.
type Service interface {
	Creator
	Planner
	Get(ctx context.Context, s models.Scope, id pgtype.UUID) (models.Expense, error)
	List(ctx context.Context, s models.Scope, f models.ExpenseFilter) ([]models.Expense, models.Totals, error)
	Update(ctx context.Context, s models.Scope, e models.Expense) (models.Expense, error)
	SetItemCategory(ctx context.Context, s models.Scope, itemID, categoryID pgtype.UUID) error
	SetGroup(ctx context.Context, s models.Scope, id, groupID pgtype.UUID) error
	SetOwner(ctx context.Context, s models.Scope, id, ownerID pgtype.UUID) error
	SetSplit(ctx context.Context, s models.Scope, id pgtype.UUID, mode string, parts []models.SplitPart, items []models.ItemSplit) (models.Expense, error)
	SetBookmark(ctx context.Context, s models.Scope, id pgtype.UUID) (models.Bookmark, error)
	DeleteBookmark(ctx context.Context, s models.Scope, id pgtype.UUID) error
	DeleteSplit(ctx context.Context, s models.Scope, id pgtype.UUID) error
	SetOutside(ctx context.Context, s models.Scope, id pgtype.UUID, amount models.Amount, lines []models.OutsideLine) (models.Expense, error)
	ClearOutside(ctx context.Context, s models.Scope, id pgtype.UUID) (models.Expense, error)
	Delete(ctx context.Context, s models.Scope, id pgtype.UUID) error
	ListItems(ctx context.Context, s models.Scope, f models.ItemFilter, limit, offset int) ([]models.ListedItem, models.Totals, error)
	GetItem(ctx context.Context, s models.Scope, id pgtype.UUID) (models.ListedItem, error)
	PriceHistory(ctx context.Context, s models.Scope, id pgtype.UUID) (models.PriceHistory, error)
	Search(ctx context.Context, s models.Scope, q models.SearchQuery) (models.SearchResults, error)
}

// scope returns the signed-in user and their household, whose expenses
// they can manage.
func scope(r *http.Request) (models.Scope, error) {
	s, ok := identity.Scope(r.Context())
	if !ok {
		return models.Scope{}, sienna.Unauthorized("Sign in as a user to manage expenses.")
	}

	return s, nil
}

// pathID reads the {id} path parameter; a malformed one is notFound.
func pathID(r *http.Request, notFound string) (pgtype.UUID, error) {
	id, err := dto.ParseID(r.PathValue("id"))
	if err != nil || !id.Valid {
		return pgtype.UUID{}, sienna.NotFound(notFound)
	}

	return id, nil
}

// List handles GET /api/v1/expenses.
//
//	@Summary		List expenses
//	@Description	A page of your household's expenses with their items, newest first unless sorted otherwise; owner_id on each is who added it. Filters combine with AND and are named as GET /api/v1/items' filters; min_total and max_total bound the expense's total. The item filters (q, category_id, uncategorized) keep expenses with at least one such item, and matched_total on each is the sum of those items. meta.total is how many match, and meta.sums their totals by currency over every page (with item filters, matched_total too).
//	@Tags			expenses
//	@Produce		json
//	@Security		BearerAuth
//	@Param			from			query		string		false	"Issued at or after (RFC 3339)"		format(date-time)
//	@Param			to				query		string		false	"Issued before (RFC 3339)"			format(date-time)
//	@Param			owner_id		query		string		false	"Only expenses this member added"	format(uuid)
//	@Param			merchant		query		string		false	"Merchant name contains (case-insensitive)"
//	@Param			min_total		query		int			false	"Total at least (para)"
//	@Param			max_total		query		int			false	"Total at most (para)"
//	@Param			q				query		string		false	"Has an item whose name contains this (case-insensitive)"
//	@Param			category_id		query		[]string	false	"Has an item in any of these categories"	collectionFormat(multi)	format(uuid)
//	@Param			uncategorized	query		bool		false	"Has an item without a category (with category_id: or in those)"
//	@Param			bookmarked		query		bool		false	"Only the expenses you bookmarked"
//	@Param			sort			query		string		false	"Order"				Enums(newest, oldest, total_desc, total_asc)	default(newest)
//	@Param			limit			query		int			false	"Page size"			minimum(1)										maximum(500)	default(20)
//	@Param			offset			query		int			false	"Expenses to skip"	minimum(0)										default(0)
//	@Success		200				{object}	apidoc.PaginatedEnvelope{data=[]dtoexpenses.Expense,meta=dtoexpenses.SummedPageMeta}
//	@Failure		400				{object}	apidoc.Problem	"Invalid limit or offset"
//	@Failure		401				{object}	apidoc.Problem	"Not signed in"
//	@Failure		422				{object}	apidoc.Problem	"Invalid filter (code validation_error)"
//	@Router			/api/v1/expenses [get]
func List(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		page, err := sienna.ParsePage(r, dtoexpenses.DefaultListLimit, dtoexpenses.MaxListLimit)
		if err != nil {
			return err
		}

		f, err := dtoexpenses.ParseListQuery(r.URL.Query())
		if err != nil {
			return err
		}

		f.Limit, f.Offset = page.Limit, page.Offset

		list, total, err := svc.List(r.Context(), sc, f)
		if err != nil {
			return handlererrors.Map(err)
		}

		page.Total, page.Extra = total.Count, dtoexpenses.FromTotals(total)

		return sienna.Paginated(w, r, dtoexpenses.FromModels(list), page)
	}
}

// Get handles GET /api/v1/expenses/{id}.
//
//	@Summary		Get an expense
//	@Description	One expense with its items.
//	@Tags			expenses
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Expense ID"	format(uuid)
//	@Success		200	{object}	apidoc.Envelope{data=dtoexpenses.Expense}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such expense"
//	@Router			/api/v1/expenses/{id} [get]
func Get(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		e, err := svc.Get(r.Context(), sc, id)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.FromModel(e))
	}
}

// Update handles PUT /api/v1/expenses/{id}.
//
//	@Summary		Replace an expense
//	@Description	Replaces an expense entered by hand: time, total, currency, merchant and items. Items sent with their id keep it; items left out are deleted. owner_id, when given, gives it to another household member, who is notified. Receipt expenses can't be edited (409); set their items' categories, or their owner, instead.
//	@Tags			expenses
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Expense ID"	format(uuid)
//	@Param			body	body		dtoexpenses.UpdateRequest	true	"Expense"
//	@Success		200		{object}	apidoc.Envelope{data=dtoexpenses.Expense}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		404		{object}	apidoc.Problem	"No such expense"
//	@Failure		409		{object}	apidoc.Problem	"A receipt expense (code receipt_read_only), or an item ID used elsewhere"
//	@Failure		422		{object}	apidoc.Problem	"Invalid fields or category (code validation_error), or the owner isn't a household member (code owner_not_member)"
//	@Router			/api/v1/expenses/{id} [put]
func Update(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtoexpenses.UpdateRequest](r, 256<<10)
		if err != nil {
			return err
		}

		e, err := in.ToModel(id)
		if err != nil {
			return sienna.BadRequest("The request could not be read.")
		}

		updated, err := svc.Update(r.Context(), sc, e)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.FromModel(updated))
	}
}

// Delete handles DELETE /api/v1/expenses/{id}.
//
//	@Summary		Delete an expense
//	@Description	Deletes an expense and its items, receipt expenses included.
//	@Tags			expenses
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Expense ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such expense"
//	@Router			/api/v1/expenses/{id} [delete]
func Delete(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		if err := svc.Delete(r.Context(), sc, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// SetItemCategory handles PUT /api/v1/items/{id}/category.
//
//	@Summary		Categorize an item
//	@Description	Sets or clears (empty category_id) an item's category, on any expense, receipt or manual. On a receipt item it is also a choice automatic categorization learns from: a product put in the same category on two receipt items goes there from then on (source "learned"), the household's matching automatic items included.
//	@Tags			expenses
//	@Accept			json
//	@Security		BearerAuth
//	@Param			id		path	string							true	"Item ID"	format(uuid)
//	@Param			body	body	dtoexpenses.SetCategoryRequest	true	"Category"
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such item"
//	@Failure		422	{object}	apidoc.Problem	"Invalid or unknown category"
//	@Router			/api/v1/items/{id}/category [put]
func SetItemCategory(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The item was not found.")
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtoexpenses.SetCategoryRequest](r, 4<<10)
		if err != nil {
			return err
		}

		categoryID, err := dto.ParseID(in.CategoryID)
		if err != nil {
			return sienna.BadRequest("The request could not be read.")
		}

		if err := svc.SetItemCategory(r.Context(), sc, id, categoryID); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// SetGroup handles PUT /api/v1/expenses/{id}/group.
//
//	@Summary		Put an expense without items in a group
//	@Description	Sets or clears (empty category_group_id) the category group of an expense without items, such as a lost receipt entered by its total, receipt or manual; statistics count it in that group. An expense with items is 409 (code has_items): categorize its items instead.
//	@Tags			expenses
//	@Accept			json
//	@Security		BearerAuth
//	@Param			id		path	string						true	"Expense ID"	format(uuid)
//	@Param			body	body	dtoexpenses.SetGroupRequest	true	"Group"
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such expense"
//	@Failure		409	{object}	apidoc.Problem	"The expense has items (code has_items)"
//	@Failure		422	{object}	apidoc.Problem	"Invalid or unknown group (code group_not_found)"
//	@Router			/api/v1/expenses/{id}/group [put]
func SetGroup(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtoexpenses.SetGroupRequest](r, 4<<10)
		if err != nil {
			return err
		}

		groupID, err := dto.ParseID(in.CategoryGroupID)
		if err != nil {
			return sienna.BadRequest("The request could not be read.")
		}

		if err := svc.SetGroup(r.Context(), sc, id, groupID); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// SetOwner handles PUT /api/v1/expenses/{id}/owner.
//
//	@Summary		Give an expense to another member
//	@Description	Makes one of the household's expenses, receipt or manual, another member's: it counts as theirs in statistics, filters and reports, and leaves the household with them. The new owner is notified unless it's you. added_by stays who entered it.
//	@Tags			expenses
//	@Accept			json
//	@Security		BearerAuth
//	@Param			id		path	string						true	"Expense ID"	format(uuid)
//	@Param			body	body	dtoexpenses.SetOwnerRequest	true	"Owner"
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such expense"
//	@Failure		422	{object}	apidoc.Problem	"Invalid owner_id (code validation_error), or not a household member (code owner_not_member)"
//	@Router			/api/v1/expenses/{id}/owner [put]
func SetOwner(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtoexpenses.SetOwnerRequest](r, 4<<10)
		if err != nil {
			return err
		}

		ownerID, err := dto.ParseID(in.OwnerID)
		if err != nil {
			return sienna.BadRequest("The request could not be read.")
		}

		if err := svc.SetOwner(r.Context(), sc, id, ownerID); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// SetSplit handles PUT /api/v1/expenses/{id}/split.
//
//	@Summary		Split a bill among members
//	@Description	Splits one of the household's bills, receipt or manual, among two to twenty members: equally, by percentages (values in basis points adding up to 10000), by amounts (values in minor units adding up to the total), or by items (mode items, a receipt with items: each line in items goes to one member (user_id), or by pieces (pieces, adding up to the household's quantity of the line, whole ones), and lines not named are shared by the members equally; each member's part is the sum of their lines, and their spending by category is their lines'). It divides the household's part of the bill: what people outside it didn't have (see PUT /api/v1/expenses/{id}/outside). Each member's part counts as their spending in statistics, lists filtered by member and personal reports; the household's totals don't change. The owner's part is what the others' parts leave, so the owner may also leave themselves out. It replaces an earlier split; members newly in it are notified, unless it's you. Refunds can't be split.
//	@Tags			expenses
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Expense ID"	format(uuid)
//	@Param			body	body		dtoexpenses.SetSplitRequest	true	"Split"
//	@Success		200		{object}	apidoc.Envelope{data=dtoexpenses.Expense}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		404		{object}	apidoc.Problem	"No such expense"
//	@Failure		422		{object}	apidoc.Problem	"Invalid body (code validation_error), a member twice, values that don't add up, or lines that can't be divided so (code split_invalid), someone outside the household (code split_not_member), or a refund (code split_not_allowed)"
//	@Router			/api/v1/expenses/{id}/split [put]
func SetSplit(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtoexpenses.SetSplitRequest](r, 256<<10)
		if err != nil {
			return err
		}

		parts, items, err := in.ToModel()
		if err != nil {
			return sienna.BadRequest("The request could not be read.")
		}

		e, err := svc.SetSplit(r.Context(), sc, id, in.Mode, parts, items)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.FromModel(e))
	}
}

// SetBookmark handles PUT /api/v1/expenses/{id}/bookmark.
//
//	@Summary		Bookmark an expense
//	@Description	Bookmarks one of the household's expenses for you, to find it again (GET /api/v1/expenses?bookmarked=true). One already bookmarked stays as it is. Each member's bookmarks are their own.
//	@Tags			expenses
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Expense ID"	format(uuid)
//	@Success		200	{object}	apidoc.Envelope{data=dtoexpenses.Bookmark}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such expense"
//	@Router			/api/v1/expenses/{id}/bookmark [put]
func SetBookmark(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		b, err := svc.SetBookmark(r.Context(), sc, id)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.Bookmark{CreatedAt: b.CreatedAt})
	}
}

// DeleteBookmark handles DELETE /api/v1/expenses/{id}/bookmark.
//
//	@Summary		Remove a bookmark
//	@Description	Removes your bookmark from an expense. Succeeds when it wasn't bookmarked.
//	@Tags			expenses
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Expense ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such expense"
//	@Router			/api/v1/expenses/{id}/bookmark [delete]
func DeleteBookmark(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		if err := svc.DeleteBookmark(r.Context(), sc, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// DeleteSplit handles DELETE /api/v1/expenses/{id}/split.
//
//	@Summary		Stop splitting a bill
//	@Description	Ends a bill's split: all of it counts as its owner's again. Succeeds when it wasn't split.
//	@Tags			expenses
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Expense ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such expense"
//	@Router			/api/v1/expenses/{id}/split [delete]
func DeleteSplit(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		if err := svc.DeleteSplit(r.Context(), sc, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// SetOutside handles PUT /api/v1/expenses/{id}/outside.
//
//	@Summary		Mark what others paid of a bill
//	@Description	Records the part of one of the household's bills that people outside it had and paid back (a bar tab with friends), which then isn't the household's spending: not in totals, statistics, the budget or reports. Of a bill with items give how much of each line was theirs (lines not named were all the household's, quantity_milli 0 makes a line all the household's again); of one without, the amount. The items keep their categories. The bill's split among members divides what is left. Only for a bill paid at once, and less than all of it.
//	@Tags			expenses
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string							true	"Expense ID"	format(uuid)
//	@Param			body	body		dtoexpenses.SetOutsideRequest	true	"What others had"
//	@Success		200		{object}	apidoc.Envelope{data=dtoexpenses.Expense}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		404		{object}	apidoc.Problem	"No such expense"
//	@Failure		409		{object}	apidoc.Problem	"A refund or a bill paid in installments (code outside_not_allowed)"
//	@Failure		422		{object}	apidoc.Problem	"Invalid body (code validation_error), or items that aren't the bill's, are named twice or exceed their quantity, an amount for a bill with items, or a share not less than the bill (code outside_invalid)"
//	@Router			/api/v1/expenses/{id}/outside [put]
func SetOutside(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtoexpenses.SetOutsideRequest](r, 64<<10)
		if err != nil {
			return err
		}

		lines, err := in.ToModel()
		if err != nil {
			return sienna.BadRequest("The request could not be read.")
		}

		e, err := svc.SetOutside(r.Context(), sc, id, models.Amount(in.Amount), lines)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.FromModel(e))
	}
}

// DeleteOutside handles DELETE /api/v1/expenses/{id}/outside.
//
//	@Summary		All of a bill is the household's
//	@Description	Clears what people outside the household had of a bill: all of it counts as the household's spending again. Succeeds when there was nothing.
//	@Tags			expenses
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Expense ID"	format(uuid)
//	@Success		200	{object}	apidoc.Envelope{data=dtoexpenses.Expense}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such expense"
//	@Router			/api/v1/expenses/{id}/outside [delete]
func DeleteOutside(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r, "The expense was not found.")
		if err != nil {
			return err
		}

		e, err := svc.ClearOutside(r.Context(), sc, id)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoexpenses.FromModel(e))
	}
}
