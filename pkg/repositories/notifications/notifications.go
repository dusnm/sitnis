// Package notifications stores users' inboxes and their browsers' Web
// Push subscriptions.
package notifications

import (
	"errors"

	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// Repository reads and writes notifications and push_subscriptions.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// List returns the user's newest notifications, at most limit.
func (r *Repository) List(ctx context.Context, userID pgtype.UUID, limit int) ([]models.Notification, error) {
	rows, err := r.db.Query(ctx, `
		SELECT n.id, n.user_id, n.kind, n.created_at, n.read_at, n.report_id, m.month, COALESCE(m.scope, ''),
			n.expense_id, COALESCE(e.merchant, ''), COALESCE(e.total, 0), COALESCE(e.currency, ''),
			n.actor_id, COALESCE(a.display_name, ''), n.export_id, x.expires_at,
			CASE WHEN n.kind = 'expense_split' AND e.id IS NOT NULL THEN `+repositories.Portion("e", "n.user_id")+` END
		FROM notifications n
		LEFT JOIN monthly_reports m ON m.id = n.report_id
		LEFT JOIN expenses e ON e.id = n.expense_id
		LEFT JOIN users a ON a.id = n.actor_id
		LEFT JOIN data_exports x ON x.id = n.export_id
		WHERE n.user_id = $1
		ORDER BY n.created_at DESC, n.id DESC
		LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Notification, error) {
		var n models.Notification
		var read pgtype.Timestamptz
		var month pgtype.Date
		var expires pgtype.Timestamptz
		var portion pgtype.Int8
		err := row.Scan(&n.ID, &n.UserID, &n.Kind, &n.CreatedAt, &read, &n.ReportID, &month, &n.ReportScope,
			&n.Expense.ID, &n.Expense.Merchant, &n.Expense.Total, &n.Expense.Currency, &n.ActorID, &n.ActorName, &n.ExportID, &expires,
			&portion)
		n.ReadAt, n.ReportMonth, n.ExportExpiresAt = read.Time, month.Time, expires.Time
		if portion.Valid {
			a := models.Amount(portion.Int64)
			n.Expense.Portion = &a
		}

		return n, err
	})
}

// AddExpenseAssigned puts a NotifyExpenseAssigned about the expense in
// the user's inbox, from actorID, when the user wants those
// (users.app_expenses). It returns the actor's display name and whether
// it was added.
func (r *Repository) AddExpenseAssigned(ctx context.Context, userID, expenseID, actorID pgtype.UUID) (string, bool, error) {
	return r.addExpense(ctx, models.NotifyExpenseAssigned, userID, expenseID, actorID)
}

// AddExpenseSplit puts a NotifyExpenseSplit about the expense in the
// user's inbox, as AddExpenseAssigned does; the same setting covers both.
func (r *Repository) AddExpenseSplit(ctx context.Context, userID, expenseID, actorID pgtype.UUID) (string, bool, error) {
	return r.addExpense(ctx, models.NotifyExpenseSplit, userID, expenseID, actorID)
}

func (r *Repository) addExpense(ctx context.Context, kind models.NotificationKind, userID, expenseID, actorID pgtype.UUID) (string, bool, error) {
	var name string
	err := r.db.QueryRow(ctx, `
		INSERT INTO notifications (user_id, kind, expense_id, actor_id)
		SELECT $1, $2, $3, $4 FROM users WHERE id = $1 AND app_expenses
		RETURNING COALESCE((SELECT display_name FROM users WHERE id = $4), '')`,
		userID, kind, expenseID, actorID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}

	return name, err == nil, err
}

// AddDataExport puts a NotifyDataExport about the export in the user's
// inbox.
func (r *Repository) AddDataExport(ctx context.Context, userID, exportID pgtype.UUID) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO notifications (user_id, kind, export_id) VALUES ($1, $2, $3)`,
		userID, models.NotifyDataExport, exportID)

	return err
}

// Unread counts the user's unread notifications.
func (r *Repository) Unread(ctx context.Context, userID pgtype.UUID) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`, userID).Scan(&n)

	return n, err
}

// MarkRead marks one of the user's notifications read, or returns
// repositories.ErrNotFound. Marking a read one again changes nothing.
func (r *Repository) MarkRead(ctx context.Context, userID, id pgtype.UUID) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE notifications SET read_at = COALESCE(read_at, now()) WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return nil
}

// MarkAllRead marks all of the user's notifications read.
func (r *Repository) MarkAllRead(ctx context.Context, userID pgtype.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE notifications SET read_at = now() WHERE user_id = $1 AND read_at IS NULL`, userID)
	return err
}

// Delete removes one of the user's notifications, or returns
// repositories.ErrNotFound. The report it announced stays.
func (r *Repository) Delete(ctx context.Context, userID, id pgtype.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM notifications WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return nil
}

// PutSubscription stores a browser's subscription for its session. A
// browser that subscribed before (same endpoint) is moved to this user
// and session, with its new keys.
func (r *Repository) PutSubscription(ctx context.Context, s models.PushSubscription) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO push_subscriptions (user_id, session_id, endpoint, p256dh, auth)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (endpoint) DO UPDATE
		SET user_id = EXCLUDED.user_id, session_id = EXCLUDED.session_id,
			p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth, created_at = now()`,
		s.UserID, s.SessionID, s.Endpoint, s.P256DH, s.Auth)

	return err
}

// DeleteSessionSubscriptions removes the subscriptions made in the
// user's session.
func (r *Repository) DeleteSessionSubscriptions(ctx context.Context, userID, sessionID pgtype.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM push_subscriptions WHERE user_id = $1 AND session_id = $2`, userID, sessionID)
	return err
}

// SessionSubscribed reports whether the session has a subscription.
func (r *Repository) SessionSubscribed(ctx context.Context, userID, sessionID pgtype.UUID) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM push_subscriptions WHERE user_id = $1 AND session_id = $2)`, userID, sessionID).Scan(&ok)

	return ok, err
}

// Subscriptions returns the user's subscriptions.
func (r *Repository) Subscriptions(ctx context.Context, userID pgtype.UUID) ([]models.PushSubscription, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, user_id, session_id, endpoint, p256dh, auth, created_at
		FROM push_subscriptions WHERE user_id = $1 ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, pgx.RowToStructByPos[models.PushSubscription])
}

// DeleteSubscription removes a subscription the push service no longer
// accepts.
func (r *Repository) DeleteSubscription(ctx context.Context, id pgtype.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM push_subscriptions WHERE id = $1`, id)
	return err
}
