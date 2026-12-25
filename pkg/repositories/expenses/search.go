package expenses

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// fold is the SQL that compares column without regard to Serbian
// diacritics: Đ and đ as Dj and dj, the others as their plain letters.
// What is left is ASCII, whose case ILIKE ignores in any collation.
func fold(column string) string {
	return `replace(replace(translate(` + column + `, 'ČĆŽŠčćžš', 'CCZScczs'), 'Đ', 'Dj'), 'đ', 'dj')`
}

// foldPattern is the ILIKE pattern of what was typed, folded as fold
// does, so "cokolada" finds ČOKOLADA and "djak" Đak.
func foldPattern(q string) string {
	q = strings.NewReplacer("Č", "C", "Ć", "C", "Ž", "Z", "Š", "S", "č", "c", "ć", "c", "ž", "z", "š", "s", "Đ", "Dj", "đ", "dj").Replace(q)
	return likePattern(q)
}

// amountIn is the condition that column (an amount in minor units of
// e.currency) is in one of f's ranges: TRUE without an amount, FALSE when
// no range could be worked out.
func amountIn(c *conditions, column string, f models.SearchFilter) {
	if !f.Priced {
		return
	}

	var or []string
	for _, r := range f.Amounts {
		one := &conditions{args: c.args}
		one.add("e.currency = ?", r.Currency)
		if r.Min != nil {
			one.add(column+" >= ?", *r.Min)
		}
		if r.Max != nil {
			one.add(column+" <= ?", *r.Max)
		}
		c.args = one.args
		or = append(or, "("+strings.Join(one.parts, " AND ")+")")
	}

	for _, r := range f.Converted {
		one := &conditions{args: c.args}
		convertedIn(one, column, r)
		c.args = one.args
		or = append(or, "("+strings.Join(one.parts, " AND ")+")")
	}

	if len(or) == 0 {
		c.add("FALSE")
		return
	}

	c.add("(" + strings.Join(or, " OR ") + ")")
}

// listOn is the SQL for the id of the NBS list in effect on the Belgrade
// day of timestamp t: the latest dated on or before it, else the
// earliest (as services/rates.Service.On).
func listOn(t string) string {
	day := `(` + t + ` AT TIME ZONE 'Europe/Belgrade')::date`
	return `COALESCE(
		(SELECT l.id FROM exchange_rate_lists l WHERE l.list_date <= ` + day + ` ORDER BY l.list_date DESC LIMIT 1),
		(SELECT l.id FROM exchange_rate_lists l ORDER BY l.list_date LIMIT 1))`
}

// code reports whether s is a currency code: three capital letters.
func code(s string) bool {
	return len(s) == 3 && strings.Trim(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == ""
}

// convertedIn adds the conditions that column, in minor units of
// r.Currency, is in r: its dinar value, at the list of e's day, between
// r's bounds. With middle dinars per unit of the currency on that list
// and m its minor units, an amount t is worth t × middle / (unit × 10^m)
// dinars, so it compares to a bound num/den as t × middle × den to
// num × 10^m × unit, exactly; without a rate, NULL leaves e out.
func convertedIn(c *conditions, column string, r models.ConvertedRange) {
	// Codes are three capital letters, so they're safe inline; the bounds
	// go as parameters.
	if !code(r.Currency) {
		c.add("FALSE")
		return
	}

	scale := "1" + strings.Repeat("0", models.MinorUnits(r.Currency))

	c.add("e.currency = ?", r.Currency)
	cmp := func(op string, b *big.Rat) {
		if r.Currency == models.DefaultCurrency {
			c.add(column+` * ?::numeric `+op+` ?::numeric * `+scale, b.Denom().String(), b.Num().String())
			return
		}

		// p is middle / unit; multiplied out, as numeric division rounds.
		c.add(`(SELECT `+column+` * x.middle * ?::numeric `+op+` ?::numeric * `+scale+` * x.unit
			FROM exchange_rates x WHERE x.list_id = `+listOn("e.issued_at")+` AND x.currency = '`+r.Currency+`')`,
			b.Denom().String(), b.Num().String())
	}

	if r.Lo != nil {
		op := ">="
		if r.LoOpen {
			op = ">"
		}
		cmp(op, r.Lo)
	}

	if r.Hi != nil {
		op := "<="
		if r.HiOpen {
			op = "<"
		}
		cmp(op, r.Hi)
	}
}

// Search finds up to limit of each kind of the household's names that
// contain f.Text: merchants and item names by how often they were bought
// (then the latest first), categories and groups by name. With an
// amount, merchants count their receipts of that amount and items their
// lines of it, and the receipts themselves come too (with f.Text, those
// whose merchant or an item has it); categories and groups need words.
func (r *Repository) Search(ctx context.Context, householdID pgtype.UUID, f models.SearchFilter, limit int) (models.SearchResults, error) {
	pattern := foldPattern(f.Text)
	res := models.SearchResults{Categories: []models.SearchCategory{}, Groups: []models.SearchGroup{}, Expenses: []models.SearchExpense{}}
	var err error

	scanName := func(row pgx.CollectableRow) (models.SearchName, error) {
		var n models.SearchName
		err := row.Scan(&n.Name, &n.Count, &n.LastAt)
		return n, err
	}

	// Merchants.
	c := &conditions{}
	c.add("e.household_id = ?", householdID)
	if f.Text != "" {
		c.add(fold("e.merchant")+` ILIKE ? ESCAPE '\'`, pattern)
	}
	amountIn(c, "e.total", f)
	// With its picture: the latest subscription's icon for a
	// subscription's charges, else its shop's logo when its seller has
	// one stored.
	scanMerchant := func(row pgx.CollectableRow) (models.SearchName, error) {
		var n models.SearchName
		var subID pgtype.UUID
		var subFetched *time.Time
		var logoID *string
		var logoVersion *int
		err := row.Scan(&n.Name, &n.Count, &n.LastAt, &subID, &subFetched, &logoID, &logoVersion)
		switch {
		case subID.Valid && subFetched != nil:
			n.Logo = &models.ShopLogo{Kind: models.LogoSubscription, ID: subID.String(), Version: models.SubscriptionIconVersion(*subFetched)}
		case logoID != nil && logoVersion != nil:
			n.Logo = &models.ShopLogo{Kind: models.LogoShop, ID: *logoID, Version: models.ShopLogoVersion(*logoVersion)}
		}

		return n, err
	}

	res.Merchants, err = collect(ctx, r, scanMerchant, `
		SELECT e.merchant, count(*), max(e.issued_at),
			(array_agg(sub.id ORDER BY e.issued_at DESC) FILTER (WHERE sub.id IS NOT NULL))[1],
			(array_agg(sub.icon_fetched_at ORDER BY e.issued_at DESC) FILTER (WHERE sub.id IS NOT NULL))[1],
			(array_agg(l.org_id ORDER BY l.org_id) FILTER (WHERE l.org_id IS NOT NULL))[1],
			(array_agg(l.version ORDER BY l.org_id) FILTER (WHERE l.org_id IS NOT NULL))[1]
		FROM expenses e
		LEFT JOIN subscriptions sub ON sub.id = e.subscription_id AND sub.icon_status = 'ready' AND sub.icon_fetched_at IS NOT NULL
		LEFT JOIN shop_logo_sellers ls ON ls.tax_id = e.tax_id
		LEFT JOIN shop_logos l ON l.org_id = ls.org_id AND l.file_key IS NOT NULL `+c.where()+`
		GROUP BY e.merchant
		ORDER BY count(*) DESC, max(e.issued_at) DESC, e.merchant
		LIMIT `+fmt.Sprint(limit), c.args...)
	if err != nil {
		return models.SearchResults{}, err
	}

	// Item names.
	c = &conditions{}
	c.add("i.household_id = ?", householdID)
	if f.Text != "" {
		c.add(fold("i.name")+` ILIKE ? ESCAPE '\'`, pattern)
	}
	amountIn(c, "i.total", f)
	res.Items, err = collect(ctx, r, scanName, `
		SELECT i.name, count(*), max(e.issued_at)
		FROM expense_items i
		JOIN expenses e ON e.id = i.expense_id `+c.where()+`
		GROUP BY i.name
		ORDER BY count(*) DESC, max(e.issued_at) DESC, i.name
		LIMIT `+fmt.Sprint(limit), c.args...)
	if err != nil {
		return models.SearchResults{}, err
	}

	if f.Priced {
		c = &conditions{}
		c.add("e.household_id = ?", householdID)
		if f.Text != "" {
			c.add(`(`+fold("e.merchant")+` ILIKE ? ESCAPE '\' OR EXISTS (
				SELECT 1 FROM expense_items i WHERE i.expense_id = e.id AND `+fold("i.name")+` ILIKE ? ESCAPE '\'))`, pattern, pattern)
		}
		amountIn(c, "e.total", f)
		res.Expenses, err = collect(ctx, r, func(row pgx.CollectableRow) (models.SearchExpense, error) {
			var e models.SearchExpense
			err := row.Scan(&e.ID, &e.Merchant, &e.IssuedAt, &e.Total, &e.Currency)
			return e, err
		}, `
			SELECT e.id, e.merchant, e.issued_at, e.total, e.currency
			FROM expenses e `+c.where()+`
			ORDER BY e.issued_at DESC, e.id DESC
			LIMIT `+fmt.Sprint(limit), c.args...)
		if err != nil {
			return models.SearchResults{}, err
		}
	}

	if f.Text == "" {
		return res, nil
	}

	res.Categories, err = collect(ctx, r, func(row pgx.CollectableRow) (models.SearchCategory, error) {
		var c models.SearchCategory
		err := row.Scan(&c.ID, &c.Name, &c.GroupID, &c.GroupName)
		return c, err
	}, `
		SELECT c.id, c.name, g.id, g.name
		FROM categories c
		JOIN category_groups g ON g.id = c.group_id
		WHERE c.household_id = $1 AND `+fold("c.name")+` ILIKE $2 ESCAPE '\'
		ORDER BY c.name
		LIMIT $3`, householdID, pattern, limit)
	if err != nil {
		return models.SearchResults{}, err
	}

	res.Groups, err = collect(ctx, r, func(row pgx.CollectableRow) (models.SearchGroup, error) {
		var g models.SearchGroup
		err := row.Scan(&g.ID, &g.Name)
		return g, err
	}, `
		SELECT g.id, g.name
		FROM category_groups g
		WHERE g.household_id = $1 AND `+fold("g.name")+` ILIKE $2 ESCAPE '\'
		ORDER BY g.name
		LIMIT $3`, householdID, pattern, limit)
	if err != nil {
		return models.SearchResults{}, err
	}

	return res, nil
}

// Currencies are the currencies of the household's expenses.
func (r *Repository) Currencies(ctx context.Context, householdID pgtype.UUID) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT DISTINCT currency FROM expenses WHERE household_id = $1 ORDER BY currency`, householdID)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// collect runs sql and scans every row with scan.
func collect[T any](ctx context.Context, r *Repository, scan pgx.RowToFunc[T], sql string, args ...any) ([]T, error) {
	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, scan)
}
