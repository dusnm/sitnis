// Package products stores the products of the retail chains' published
// price lists, for categorizing receipt items by barcode or name.
package products

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"sitnis/pkg/repositories"
)

// Product is one product of a price list: its barcode (GTIN-14, or ""),
// normalized name (productname.Normalize(name).Key) and government
// category.
type Product struct {
	GTIN    string
	NameKey string
	Code    int
}

// minNameShare is how much of the vote a name's most common category
// needs: names are fuzzier than barcodes ("sok" is in several), so an
// ambiguous name gets no category rather than a guess.
const (
	minNameShareNum = 2
	minNameShareDen = 3
)

// Repository reads and writes the price_list_products table.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// ReplaceSource replaces the products of one price list (source) in one
// transaction, so importing the same file again is safe. Duplicates in
// products are stored once.
func (r *Repository) ReplaceSource(ctx context.Context, source string, products []Product) error {
	type key struct {
		gtin, name string
		code       int
	}

	seen := make(map[key]bool, len(products))
	rows := make([][]any, 0, len(products))
	for _, p := range products {
		k := key{p.GTIN, p.NameKey, p.Code}
		if seen[k] || p.NameKey == "" {
			continue
		}

		seen[k] = true

		var gtin any
		if p.GTIN != "" {
			gtin = p.GTIN
		}

		rows = append(rows, []any{source, gtin, p.NameKey, int16(p.Code)})
	}

	return repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM price_list_products WHERE source = $1`, source); err != nil {
			return err
		}

		_, err := tx.CopyFrom(ctx, pgx.Identifier{"price_list_products"},
			[]string{"source", "gtin", "name_key", "code"}, pgx.CopyFromRows(rows))

		return err
	})
}

// Codes looks up government categories by barcode and by normalized
// name, voting across every price list: each product row a list has is
// one vote. A barcode gets its most common category; a name gets it only
// with at least two thirds of the votes. Ties, and anything not found,
// are left out of the maps.
func (r *Repository) Codes(ctx context.Context, gtins, nameKeys []string) (byGTIN, byName map[string]int, err error) {
	byGTIN, err = r.vote(ctx, `
		SELECT gtin, code, count(*) FROM price_list_products
		WHERE gtin = ANY($1) GROUP BY gtin, code`, gtins, 0, 1)
	if err != nil {
		return nil, nil, err
	}

	byName, err = r.vote(ctx, `
		SELECT name_key, code, count(*) FROM price_list_products
		WHERE name_key = ANY($1) GROUP BY name_key, code`, nameKeys, minNameShareNum, minNameShareDen)
	if err != nil {
		return nil, nil, err
	}

	return byGTIN, byName, nil
}

// Similar-name matching: a name with no exact match takes the category
// of the price list names most like it (trigram similarity), when they
// agree.
const (
	// minSimilarity is the least trigram similarity a candidate needs;
	// wrong guesses on real receipts scored below 0.5, near variants of
	// the same product above.
	minSimilarity = 0.5
	// similarCandidates is how many of the most similar names vote.
	similarCandidates = 10
)

// The similar-name rule, for other matchers to use alike: the least
// similarity, how many candidates vote, and the share of the weight the
// winner needs (MinShareNum/MinShareDen).
const (
	MinSimilarity     = minSimilarity
	SimilarCandidates = similarCandidates
	MinShareNum       = minNameShareNum
	MinShareDen       = minNameShareDen
)

// SimilarCodes looks up government categories for names with no exact
// match, by the most similar names in the price lists: each candidate
// at or above minSimilarity votes for its category with its similarity,
// and a name gets the category only with at least two thirds of the
// weight. Names with no such agreement are left out.
func (r *Repository) SimilarCodes(ctx context.Context, nameKeys []string) (map[string]int, error) {
	out := map[string]int{}
	if len(nameKeys) == 0 {
		return out, nil
	}

	type tally struct {
		weight map[int]float64
		total  float64
	}

	tallies := map[string]*tally{}

	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		// % uses this threshold, and the trigram index with it.
		if _, err := tx.Exec(ctx, fmt.Sprintf(`SET LOCAL pg_trgm.similarity_threshold = %v`, minSimilarity)); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT q.key, c.code, c.sim
			FROM unnest($1::text[]) AS q (key)
			CROSS JOIN LATERAL (
				SELECT code, similarity(name_key, q.key) AS sim
				FROM price_list_products
				WHERE name_key % q.key
				ORDER BY sim DESC
				LIMIT $2
			) c`, nameKeys, similarCandidates)
		if err != nil {
			return err
		}

		var key string
		var code int16
		var sim float32
		_, err = pgx.ForEachRow(rows, []any{&key, &code, &sim}, func() error {
			t := tallies[key]
			if t == nil {
				t = &tally{weight: map[int]float64{}}
				tallies[key] = t
			}

			t.weight[int(code)] += float64(sim)
			t.total += float64(sim)

			return nil
		})

		return err
	})
	if err != nil {
		return nil, err
	}

	for key, t := range tallies {
		best, code, tie := 0.0, 0, false
		for c, w := range t.weight {
			switch {
			case w > best:
				best, code, tie = w, c, false
			case w == best:
				tie = true
			}
		}

		if !tie && best*minNameShareDen >= t.total*minNameShareNum {
			out[key] = code
		}
	}

	return out, nil
}

// vote runs a (key, code, votes) query and keeps, per key, the code with
// the most votes when it is the only one with that many and has at least
// num/den of all the key's votes.
func (r *Repository) vote(ctx context.Context, sql string, keys []string, num, den int64) (map[string]int, error) {
	out := map[string]int{}
	if len(keys) == 0 {
		return out, nil
	}

	rows, err := r.db.Query(ctx, sql, keys)
	if err != nil {
		return nil, err
	}

	type tally struct {
		best, total int64
		code        int
		tie         bool
	}

	tallies := map[string]*tally{}

	var key string
	var code int16
	var votes int64
	_, err = pgx.ForEachRow(rows, []any{&key, &code, &votes}, func() error {
		t := tallies[key]
		if t == nil {
			t = &tally{}
			tallies[key] = t
		}

		t.total += votes
		switch {
		case votes > t.best:
			t.best, t.code, t.tie = votes, int(code), false
		case votes == t.best:
			t.tie = true
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	for k, t := range tallies {
		if !t.tie && t.best*den >= t.total*num {
			out[k] = t.code
		}
	}

	return out, nil
}
