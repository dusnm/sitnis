package expenses

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// sameName is the SQL that makes a printed item name comparable across
// receipts: without regard to case, Serbian diacritics or repeated
// spaces, but otherwise as printed. Sizes stay in, so 200 g and 500 g
// of coffee aren't taken for the same product.
func sameName(column string) string {
	return `btrim(regexp_replace(lower(` + fold(column) + `), '\s+', ' ', 'g'))`
}

// Purchases returns the household's purchases of the product that item
// id is, newest first: items with its barcode, from any shop, and items
// printed with the same name (see sameName). A receipt is one purchase,
// however many lines it has the product on (their quantities and totals
// add up); discounts and free lines are left out. Each carries the unit price of the purchase before it in the
// same currency (lag). The item must be the household's; the caller
// checks.
func (r *Repository) Purchases(ctx context.Context, householdID, id pgtype.UUID) ([]models.Purchase, error) {
	rows, err := r.db.Query(ctx, `
		WITH target AS (
			SELECT gtin, `+sameName("name")+` AS name
			FROM expense_items WHERE id = $1 AND household_id = $2
		), bought AS (
			SELECT (array_agg(i.id ORDER BY i.id))[1] AS id, e.id AS expense_id, e.owner_id, e.issued_at, e.currency,
				e.merchant, COALESCE(e.tax_id, '') AS tax_id, COALESCE(e.location, '') AS location,
				sum(i.quantity) AS quantity, sum(i.total)::bigint AS total,
				round(sum(i.total) / sum(i.quantity))::bigint AS unit
			FROM target t
			JOIN expense_items i ON i.household_id = $2
				AND ((t.gtin IS NOT NULL AND i.gtin = t.gtin) OR `+sameName("i.name")+` = t.name)
			JOIN expenses e ON e.id = i.expense_id AND e.household_id = i.household_id
			WHERE i.total > 0
			GROUP BY e.id
		)
		SELECT id, expense_id, owner_id, issued_at, currency, merchant, tax_id, location, quantity, total, unit,
			lag(unit) OVER (PARTITION BY currency ORDER BY issued_at, id)
		FROM bought
		ORDER BY issued_at DESC, id DESC
		LIMIT $3`, id, householdID, models.MaxPurchases)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Purchase, error) {
		var p models.Purchase
		var prev pgtype.Int8
		err := row.Scan(&p.ItemID, &p.ExpenseID, &p.OwnerID, &p.IssuedAt, &p.Currency,
			&p.Merchant.Name, &p.Merchant.TaxID, &p.Merchant.Location, &p.Quantity, &p.Total, &p.UnitPrice, &prev)
		if prev.Valid {
			a := models.Amount(prev.Int64)
			p.Previous = &a
		}

		return p, err
	})
}
