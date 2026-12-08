// Package monthlyreports stores the monthly reports made for users, and
// the inbox notification that announces each one.
package monthlyreports

import (
	"errors"

	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// LockKey is the advisory lock a run of the monthly reports holds
// ("sitnis monthly").
const LockKey int64 = 0x7369746e69736d72

// Repository reads and writes monthly_reports (and, when one is made,
// notifications).
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Candidate is a user who has no report for a month yet.
type Candidate struct {
	UserID      pgtype.UUID
	HouseholdID pgtype.UUID
	DisplayName string
	Scope       models.ReportScope
}

func date(t time.Time) pgtype.Date {
	return pgtype.Date{Time: time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC), Valid: true}
}

// Candidates lists the users without a report for the month (its first
// day), with their current household; only user when it is valid.
func (r *Repository) Candidates(ctx context.Context, month time.Time, user pgtype.UUID) ([]Candidate, error) {
	rows, err := r.db.Query(ctx, `
		SELECT u.id, m.household_id, u.display_name, u.report_scope
		FROM users u JOIN household_members m ON m.user_id = u.id
		WHERE ($2::uuid IS NULL OR u.id = $2)
		  AND NOT EXISTS (SELECT 1 FROM monthly_reports r WHERE r.user_id = u.id AND r.month = $1)
		ORDER BY u.id`, date(month), user)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[Candidate])
}

// Create stores a report and, when the user wants them in the inbox
// (users.app_reports), the notification announcing it, together. The
// notification's ID is invalid when none was made.
func (r *Repository) Create(ctx context.Context, rep models.MonthlyReport) (models.MonthlyReport, models.Notification, error) {
	var n models.Notification
	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			INSERT INTO monthly_reports (user_id, household_id, month, scope, storage_key, size)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, created_at`,
			rep.UserID, rep.HouseholdID, date(rep.Month), rep.Scope, rep.StorageKey, rep.Size).Scan(&rep.ID, &rep.CreatedAt)
		if err != nil {
			return err
		}

		n = models.Notification{UserID: rep.UserID, Kind: models.NotifyMonthlyReport, ReportID: rep.ID, ReportMonth: rep.Month, ReportScope: rep.Scope}

		err = tx.QueryRow(ctx, `
			INSERT INTO notifications (user_id, kind, report_id)
			SELECT $1, $2, $3 FROM users WHERE id = $1 AND app_reports
			RETURNING id, created_at`, n.UserID, n.Kind, n.ReportID).Scan(&n.ID, &n.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			n = models.Notification{}
			return nil
		}

		return err
	})

	return rep, n, err
}

// Remove deletes the reports for a month (one user's when user is valid)
// with their notifications, and returns their storage keys so the files
// can be deleted too.
func (r *Repository) Remove(ctx context.Context, month time.Time, user pgtype.UUID) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		DELETE FROM monthly_reports WHERE month = $1 AND ($2::uuid IS NULL OR user_id = $2)
		RETURNING storage_key`, date(month), user)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowTo[string])
}

const columns = `id, user_id, household_id, month, scope, storage_key, size, created_at`

func scan(row pgx.Row) (models.MonthlyReport, error) {
	var m models.MonthlyReport
	var month pgtype.Date
	err := row.Scan(&m.ID, &m.UserID, &m.HouseholdID, &month, &m.Scope, &m.StorageKey, &m.Size, &m.CreatedAt)
	m.Month = month.Time

	return m, err
}

// List returns a page of the user's reports, newest month first (limit
// 0: all), and how many they have in all.
func (r *Repository) List(ctx context.Context, userID pgtype.UUID, limit, offset int) ([]models.MonthlyReport, int, error) {
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM monthly_reports WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}

	if total == 0 || offset >= total {
		return []models.MonthlyReport{}, total, nil
	}

	var lim pgtype.Int8
	if limit > 0 {
		lim = pgtype.Int8{Int64: int64(limit), Valid: true}
	}

	rows, err := r.db.Query(ctx, `
		SELECT `+columns+` FROM monthly_reports WHERE user_id = $1
		ORDER BY month DESC LIMIT $2 OFFSET $3`, userID, lim, max(offset, 0))
	if err != nil {
		return nil, 0, err
	}

	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.MonthlyReport, error) { return scan(row) })

	return list, total, err
}

// Get returns one of the user's reports, or repositories.ErrNotFound.
func (r *Repository) Get(ctx context.Context, userID, id pgtype.UUID) (models.MonthlyReport, error) {
	m, err := scan(r.db.QueryRow(ctx, `SELECT `+columns+` FROM monthly_reports WHERE id = $1 AND user_id = $2`, id, userID))
	return m, repositories.NotFound(err)
}
