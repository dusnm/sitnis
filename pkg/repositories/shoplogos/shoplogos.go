// Package shoplogos stores the logos of the shops on the price lists and
// which receipt sellers show them.
package shoplogos

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"sitnis/pkg/repositories"
)

// Statuses of a logo.
const (
	Pending = "pending"
	Ready   = "ready"
	Failed  = "failed"
)

// Org is an organization as the catalog lists it.
type Org struct {
	ID       string
	Name     string
	LogoURL  string
	ThumbURL string
}

// Logo is a shop's logo and what is known about its shop.
type Logo struct {
	Org
	TaxID     string
	MB        string
	Website   string
	FileKey   string
	Version   int
	Status    string
	CheckedAt *time.Time
}

// Result is how fetching an organization's logo went: FileKey is the
// stored PNG, "" when none could be had.
type Result struct {
	OrgID   string
	TaxID   string
	MB      string
	Website string
	FileKey string
}

// Repository reads and writes shop_logos and shop_logo_sellers.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Seen records the organizations the price list catalog lists: a new one
// waits for its logo, and so does one whose logo changed.
func (r *Repository) Seen(ctx context.Context, orgs []Org) error {
	for _, o := range orgs {
		if _, err := r.db.Exec(ctx, `
			INSERT INTO shop_logos (org_id, name, logo_url, thumb_url) VALUES ($1, $2, $3, $4)
			ON CONFLICT (org_id) DO UPDATE SET
				name = EXCLUDED.name, logo_url = EXCLUDED.logo_url, thumb_url = EXCLUDED.thumb_url,
				status = CASE
					WHEN shop_logos.logo_url IS DISTINCT FROM EXCLUDED.logo_url
						OR shop_logos.thumb_url IS DISTINCT FROM EXCLUDED.thumb_url THEN 'pending'
					ELSE shop_logos.status END`,
			o.ID, o.Name, nullable(o.LogoURL), nullable(o.ThumbURL)); err != nil {
			return err
		}
	}

	return nil
}

const columns = `org_id, name, coalesce(logo_url, ''), coalesce(thumb_url, ''), coalesce(tax_id, ''), coalesce(mb, ''),
	coalesce(website, ''), coalesce(file_key, ''), version, status, checked_at`

func scan(row pgx.Row) (Logo, error) {
	var l Logo
	err := row.Scan(&l.ID, &l.Name, &l.LogoURL, &l.ThumbURL, &l.TaxID, &l.MB, &l.Website, &l.FileKey, &l.Version, &l.Status, &l.CheckedAt)

	return l, err
}

// Next returns a logo to fetch: a pending one, or one that failed before
// retryBefore; false when there is none.
func (r *Repository) Next(ctx context.Context, retryBefore time.Time) (Logo, bool, error) {
	l, err := scan(r.db.QueryRow(ctx, `
		SELECT `+columns+` FROM shop_logos
		WHERE status = 'pending' OR (status = 'failed' AND checked_at < $1)
		ORDER BY checked_at NULLS FIRST, org_id LIMIT 1`, retryBefore))
	if errors.Is(err, pgx.ErrNoRows) {
		return l, false, nil
	}

	return l, err == nil, err
}

// Save records how fetching a logo went. A new file makes the logo ready
// at the next version and returns the file it replaced, for the caller
// to delete; without one, a logo that was ready keeps its file, and
// otherwise it failed.
func (r *Repository) Save(ctx context.Context, res Result) (replaced string, err error) {
	err = r.db.QueryRow(ctx, `
		WITH old AS (SELECT org_id, file_key FROM shop_logos WHERE org_id = $1 FOR UPDATE)
		UPDATE shop_logos l SET
			tax_id = $2::text, mb = $3::text, website = $4::text, checked_at = now(),
			file_key = coalesce($5::text, l.file_key),
			version = l.version + CASE WHEN $5::text IS NULL THEN 0 ELSE 1 END,
			status = CASE WHEN coalesce($5::text, l.file_key) IS NULL THEN 'failed' ELSE 'ready' END
		FROM old WHERE l.org_id = old.org_id
		RETURNING CASE WHEN $5::text IS NULL THEN '' ELSE coalesce(old.file_key, '') END`,
		res.OrgID, nullable(res.TaxID), nullable(res.MB), nullable(res.Website), nullable(res.FileKey)).Scan(&replaced)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", repositories.ErrNotFound
	}

	return replaced, err
}

// LinkSellers points receipt sellers at the logos they show: the
// organizations that gave their PIB, and the sellers matched to the
// registered company of one that gave its MB. A link stays when the
// match is cleared. It returns how many links it added or changed.
func (r *Repository) LinkSellers(ctx context.Context) (int, error) {
	tag, err := r.db.Exec(ctx, `
		INSERT INTO shop_logo_sellers (tax_id, org_id)
		SELECT DISTINCT ON (tax_id) tax_id, org_id FROM (
			SELECT tax_id, org_id, 0 AS rank FROM shop_logos WHERE tax_id IS NOT NULL
			UNION ALL
			SELECT a.tax_id, l.org_id, 1 FROM shop_activities a JOIN shop_logos l ON l.mb = a.mb
		) s ORDER BY tax_id, rank, org_id
		ON CONFLICT (tax_id) DO UPDATE SET org_id = EXCLUDED.org_id
			WHERE shop_logo_sellers.org_id <> EXCLUDED.org_id`)
	if err != nil {
		return 0, err
	}

	return int(tag.RowsAffected()), nil
}

// Get returns an organization's logo.
func (r *Repository) Get(ctx context.Context, orgID string) (Logo, error) {
	l, err := scan(r.db.QueryRow(ctx, `SELECT `+columns+` FROM shop_logos WHERE org_id = $1`, orgID))
	if errors.Is(err, pgx.ErrNoRows) {
		return l, repositories.ErrNotFound
	}

	return l, err
}

// Counts counts the logos by status, for the admins.
func (r *Repository) Counts(ctx context.Context) (map[string]int, error) {
	rows, err := r.db.Query(ctx, `SELECT status, count(*) FROM shop_logos GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			return nil, err
		}

		out[s] = n
	}

	return out, rows.Err()
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}
