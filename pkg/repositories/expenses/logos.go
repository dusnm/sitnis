package expenses

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// ShopLogos fills in the pictures of the expenses' shops: a
// subscription's charge gets its subscription's icon, once fetched; any
// other expense its shop's logo, when its seller has one stored (see
// repositories/shoplogos).
func (r *Repository) ShopLogos(ctx context.Context, list []models.Expense) error {
	if err := r.subscriptionIcons(ctx, list); err != nil {
		return err
	}

	var taxIDs []string
	seen := map[string]bool{}
	for _, e := range list {
		if e.Logo == nil && e.TaxID != "" && !seen[e.TaxID] {
			seen[e.TaxID] = true
			taxIDs = append(taxIDs, e.TaxID)
		}
	}

	if len(taxIDs) == 0 {
		return nil
	}

	rows, err := r.db.Query(ctx, `
		SELECT s.tax_id, l.org_id, l.version FROM shop_logo_sellers s
		JOIN shop_logos l ON l.org_id = s.org_id AND l.file_key IS NOT NULL
		WHERE s.tax_id = ANY($1)`, taxIDs)
	if err != nil {
		return err
	}

	type logo struct {
		TaxID, OrgID string
		Version      int
	}

	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (logo, error) {
		var l logo
		err := row.Scan(&l.TaxID, &l.OrgID, &l.Version)

		return l, err
	})
	if err != nil {
		return err
	}

	byTaxID := make(map[string]models.ShopLogo, len(all))
	for _, l := range all {
		byTaxID[l.TaxID] = models.ShopLogo{Kind: models.LogoShop, ID: l.OrgID, Version: models.ShopLogoVersion(l.Version)}
	}

	for i := range list {
		if l, ok := byTaxID[list[i].TaxID]; ok && list[i].Logo == nil {
			list[i].Logo = &l
		}
	}

	return nil
}

// subscriptionIcons gives subscriptions' charges their subscription's
// icon.
func (r *Repository) subscriptionIcons(ctx context.Context, list []models.Expense) error {
	var ids []pgtype.UUID
	for _, e := range list {
		if e.SubscriptionID.Valid {
			ids = append(ids, e.SubscriptionID)
		}
	}

	if len(ids) == 0 {
		return nil
	}

	rows, err := r.db.Query(ctx, `
		SELECT id, icon_fetched_at FROM subscriptions
		WHERE id = ANY($1) AND icon_status = 'ready' AND icon_fetched_at IS NOT NULL`, ids)
	if err != nil {
		return err
	}

	type icon struct {
		ID      pgtype.UUID
		Fetched time.Time
	}

	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (icon, error) {
		var i icon
		err := row.Scan(&i.ID, &i.Fetched)

		return i, err
	})
	if err != nil {
		return err
	}

	byID := make(map[pgtype.UUID]models.ShopLogo, len(all))
	for _, i := range all {
		byID[i.ID] = models.ShopLogo{Kind: models.LogoSubscription, ID: i.ID.String(), Version: models.SubscriptionIconVersion(i.Fetched)}
	}

	for i := range list {
		if l, ok := byID[list[i].SubscriptionID]; ok {
			list[i].Logo = &l
		}
	}

	return nil
}
