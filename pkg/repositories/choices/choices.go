// Package choices stores members' category choices on receipt items and
// reads what automatic categorization learns from them: a product (by
// barcode, normalized name, or a similar name) the household put in the
// same category at least MinChoices times, the latest choice being one
// of them, goes there from then on.
//
// A choice row holds only the item and its normalized name; the
// household, category and barcode are the item's own, read when needed,
// so choices follow their items between households and stop counting
// when a category is deleted or the item cleared.
package choices

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/repositories"
	"sitnis/pkg/repositories/products"
)

// MinChoices is how many choices of the same category a product needs
// to be learned.
const MinChoices = 2

// Repository reads and writes category_choices.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Record notes a member's choice on the item, with its normalized name;
// choosing again on the same item only makes it the latest.
func (r *Repository) Record(ctx context.Context, itemID pgtype.UUID, nameKey string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO category_choices (item_id, name_key) VALUES ($1, $2)
		ON CONFLICT (item_id) DO UPDATE SET name_key = EXCLUDED.name_key, chosen_at = now()`, itemID, nameKey)

	return err
}

// Forget withdraws the item's choice (its category was cleared).
func (r *Repository) Forget(ctx context.Context, itemID pgtype.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM category_choices WHERE item_id = $1`, itemID)
	return err
}

// counting are the household's choices that count: on items a member
// categorized, with the category still set.
const counting = `
	counting AS (
		SELECT c.item_id, c.name_key, COALESCE(i.gtin, '') AS gtin, i.category_id, c.chosen_at
		FROM category_choices c JOIN expense_items i ON i.id = c.item_id
		WHERE i.household_id = $1 AND i.category_source = 'user' AND i.category_id IS NOT NULL
	)`

// Learned returns the household's learned categories for the barcodes
// and normalized names: per key, the latest choice's category when at
// least MinChoices choices name it.
func (r *Repository) Learned(ctx context.Context, householdID pgtype.UUID, gtins, nameKeys []string) (byGTIN, byName map[string]pgtype.UUID, err error) {
	byGTIN, byName = map[string]pgtype.UUID{}, map[string]pgtype.UUID{}
	if len(gtins) == 0 && len(nameKeys) == 0 {
		return byGTIN, byName, nil
	}

	rows, err := r.db.Query(ctx, `WITH `+counting+`,
		keyed AS (
			SELECT 'g' AS kind, gtin AS key, item_id, category_id, chosen_at FROM counting
			WHERE gtin <> '' AND gtin = ANY($2::text[])
			UNION ALL
			SELECT 'n', name_key, item_id, category_id, chosen_at FROM counting
			WHERE name_key = ANY($3::text[])
		),
		ranked AS (
			SELECT kind, key, category_id,
				first_value(category_id) OVER (PARTITION BY kind, key ORDER BY chosen_at DESC, item_id DESC) AS latest
			FROM keyed
		)
		SELECT kind, key, latest FROM ranked
		WHERE category_id = latest
		GROUP BY kind, key, latest
		HAVING count(*) >= $4`, householdID, gtins, nameKeys, MinChoices)
	if err != nil {
		return nil, nil, err
	}

	var kind, key string
	var category pgtype.UUID
	_, err = pgx.ForEachRow(rows, []any{&kind, &key, &category}, func() error {
		if kind == "g" {
			byGTIN[key] = category
		} else {
			byName[key] = category
		}

		return nil
	})

	return byGTIN, byName, err
}

// LearnedSimilar returns learned categories for names with no exact
// match, by the household's choices on the most similar names, as
// products.SimilarCodes does with the price lists: each candidate votes
// for its category with its similarity, and a name gets the category
// with at least two thirds of the weight, when at least MinChoices of
// the candidates name it.
func (r *Repository) LearnedSimilar(ctx context.Context, householdID pgtype.UUID, nameKeys []string) (map[string]pgtype.UUID, error) {
	out := map[string]pgtype.UUID{}
	if len(nameKeys) == 0 {
		return out, nil
	}

	type vote struct {
		weight float64
		count  int
	}

	type tally struct {
		votes map[pgtype.UUID]*vote
		total float64
	}

	tallies := map[string]*tally{}

	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL pg_trgm.similarity_threshold = %v`, products.MinSimilarity)); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `WITH `+counting+`
			SELECT q.key, c.category_id, c.sim
			FROM unnest($2::text[]) AS q (key)
			CROSS JOIN LATERAL (
				SELECT category_id, similarity(name_key, q.key) AS sim
				FROM counting
				WHERE name_key % q.key
				ORDER BY sim DESC, chosen_at DESC
				LIMIT $3
			) c`, householdID, nameKeys, products.SimilarCandidates)
		if err != nil {
			return err
		}

		var key string
		var category pgtype.UUID
		var sim float32
		_, err = pgx.ForEachRow(rows, []any{&key, &category, &sim}, func() error {
			t := tallies[key]
			if t == nil {
				t = &tally{votes: map[pgtype.UUID]*vote{}}
				tallies[key] = t
			}

			v := t.votes[category]
			if v == nil {
				v = &vote{}
				t.votes[category] = v
			}

			v.weight += float64(sim)
			v.count++
			t.total += float64(sim)

			return nil
		})

		return err
	})
	if err != nil {
		return nil, err
	}

	for key, t := range tallies {
		var best *vote
		var category pgtype.UUID
		tie := false
		for c, v := range t.votes {
			switch {
			case best == nil || v.weight > best.weight:
				best, category, tie = v, c, false
			case v.weight == best.weight:
				tie = true
			}
		}

		if best != nil && !tie && best.count >= MinChoices && best.weight*products.MinShareDen >= t.total*products.MinShareNum {
			out[key] = category
		}
	}

	return out, nil
}

// backfillPage is how many items Backfill reads at a time.
const backfillPage = 1000

// Backfill records the choices members made before choices were kept:
// receipt items a member categorized that have no choice yet. normalize
// gives an item name's key. It returns how many it recorded.
func (r *Repository) Backfill(ctx context.Context, normalize func(name string) string) (int, error) {
	done := 0
	var after pgtype.UUID
	for {
		rows, err := r.db.Query(ctx, `
			SELECT i.id, i.name FROM expense_items i JOIN expenses e ON e.id = i.expense_id
			WHERE i.category_source = 'user' AND i.category_id IS NOT NULL AND e.invoice_number IS NOT NULL
			  AND NOT EXISTS (SELECT 1 FROM category_choices c WHERE c.item_id = i.id)
			  AND ($1::uuid IS NULL OR i.id > $1)
			ORDER BY i.id
			LIMIT $2`, after, backfillPage)
		if err != nil {
			return done, err
		}

		var ids []pgtype.UUID
		var keys []string
		var id pgtype.UUID
		var name string
		read := 0
		if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error {
			if key := normalize(name); key != "" {
				ids, keys = append(ids, id), append(keys, key)
			}
			after = id
			read++

			return nil
		}); err != nil {
			return done, err
		}

		if len(ids) > 0 {
			tag, err := r.db.Exec(ctx, `
				INSERT INTO category_choices (item_id, name_key)
				SELECT * FROM unnest($1::uuid[], $2::text[])
				ON CONFLICT (item_id) DO NOTHING`, ids, keys)
			if err != nil {
				return done, err
			}

			done += int(tag.RowsAffected())
		}

		if read < backfillPage {
			return done, nil
		}
	}
}
