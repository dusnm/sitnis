// Package notifications stores users' inboxes and their browsers' Web
// Push subscriptions.
package notifications

import (
	"errors"
	"time"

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
			n.actor_id, COALESCE(a.display_name, ''), n.export_id, x.expires_at, COALESCE(n.app_version, ''),
			CASE WHEN n.kind = 'expense_split' AND e.id IS NOT NULL THEN `+repositories.Portion("e", "n.user_id")+` END,
			COALESCE(i.n, 0), (SELECT count(*) FROM expense_installments c WHERE c.expense_id = i.expense_id),
			i.due_on, COALESCE(i.amount, 0), COALESCE(i.fee, 0)
		FROM notifications n
		LEFT JOIN monthly_reports m ON m.id = n.report_id
		LEFT JOIN expenses e ON e.id = n.expense_id
		LEFT JOIN expense_installments i ON i.expense_id = n.expense_id AND i.n = n.installment_n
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
		var due pgtype.Date
		in := &n.Installment
		err := row.Scan(&n.ID, &n.UserID, &n.Kind, &n.CreatedAt, &read, &n.ReportID, &month, &n.ReportScope,
			&n.Expense.ID, &n.Expense.Merchant, &n.Expense.Total, &n.Expense.Currency, &n.ActorID, &n.ActorName, &n.ExportID, &expires,
			&n.AppVersion, &portion, &in.N, &in.Count, &due, &in.Amount, &in.Fee)
		n.ReadAt, n.ReportMonth, n.ExportExpiresAt, in.DueOn = read.Time, month.Time, expires.Time, due.Time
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

// ChequesLockKey is the advisory lock a run of the cheque reminders
// holds ("sitnisch").
const ChequesLockKey int64 = 0x7369746e69736368

// ChequesDue lists the cheques of method's plans (plan.MethodCheques)
// that can be cashed on day (a date) and weren't reminded of yet, except
// those the user marked as not cashed: with their expense, owner, N of
// Count, and amount and fee.
func (r *Repository) ChequesDue(ctx context.Context, method string, day time.Time) ([]models.Obligation, error) {
	rows, err := r.db.Query(ctx, `
		SELECT e.id, e.owner_id, e.merchant, e.currency, p.method, COALESCE(p.bank, ''),
			i.n, (SELECT count(*) FROM expense_installments c WHERE c.expense_id = i.expense_id),
			i.due_on, COALESCE(i.cheque_number, ''), i.amount, i.fee
		FROM expense_installments i
		JOIN expense_plans p ON p.expense_id = i.expense_id
		JOIN expenses e ON e.id = i.expense_id
		WHERE p.method = $1 AND i.due_on = $2 AND i.reminded_at IS NULL AND NOT i.uncashed
		ORDER BY e.id, i.n`, method, pgtype.Date{Time: day, Valid: true})
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Obligation, error) {
		var o models.Obligation
		var due pgtype.Date
		err := row.Scan(&o.ExpenseID, &o.OwnerID, &o.Merchant, &o.Currency, &o.Method, &o.Bank,
			&o.N, &o.Count, &due, &o.ChequeNumber, &o.Amount, &o.Fee)
		o.DueOn = due.Time

		return o, err
	})
}

// AddChequeDue marks cheque c (from ChequesDue) reminded of and, when its
// expense's owner wants those (users.app_cheques), puts a NotifyChequeDue
// about it in their inbox, both at once. It returns the owner and whether
// the notification was added: not when the owner doesn't want it, nor
// when the cheque was reminded of meanwhile (by another run), marked as
// not cashed, or moved to another day.
func (r *Repository) AddChequeDue(ctx context.Context, c models.Obligation) (pgtype.UUID, bool, error) {
	var owner pgtype.UUID
	var added bool
	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE expense_installments i SET reminded_at = now()
			FROM expense_plans p
			WHERE i.expense_id = $1 AND i.n = $2 AND p.expense_id = i.expense_id AND p.method = $3
				AND i.due_on = $4 AND i.reminded_at IS NULL AND NOT i.uncashed`,
			c.ExpenseID, c.N, c.Method, pgtype.Date{Time: c.DueOn, Valid: true})
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}

		err = tx.QueryRow(ctx, `
			INSERT INTO notifications (user_id, kind, expense_id, installment_n)
			SELECT e.owner_id, $3, e.id, $2 FROM expenses e JOIN users u ON u.id = e.owner_id
			WHERE e.id = $1 AND u.app_cheques
			RETURNING user_id`, c.ExpenseID, c.N, models.NotifyChequeDue).Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}

		added = err == nil

		return err
	})

	return owner, added, err
}

// AddDataExport puts a NotifyDataExport about the export in the user's
// inbox.
func (r *Repository) AddDataExport(ctx context.Context, userID, exportID pgtype.UUID) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO notifications (user_id, kind, export_id) VALUES ($1, $2, $3)`,
		userID, models.NotifyDataExport, exportID)

	return err
}

// AnnounceRelease records version as the last release announced, and
// puts a NotifyAppUpdated about it in every user's inbox, when newer says
// it is newer than the one announced before. The first start of a server
// only records it: there is nobody to tell yet. It returns the users
// told, none when it was announced before (also by another server
// starting at the same time: the row is locked).
func (r *Repository) AnnounceRelease(ctx context.Context, version string, newer func(announced string) bool) ([]pgtype.UUID, error) {
	var users []pgtype.UUID
	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO app_state (announced_version) VALUES ($1) ON CONFLICT (id) DO NOTHING`, version)
		if err != nil || tag.RowsAffected() == 1 {
			return err
		}

		var announced string
		if err := tx.QueryRow(ctx, `SELECT announced_version FROM app_state FOR UPDATE`).Scan(&announced); err != nil {
			return err
		}

		if !newer(announced) {
			return nil
		}

		if _, err := tx.Exec(ctx, `UPDATE app_state SET announced_version = $1`, version); err != nil {
			return err
		}

		// FOR KEY SHARE waits for an account being deleted meanwhile and
		// then leaves it out, rather than failing on the foreign key.
		rows, err := tx.Query(ctx, `
			INSERT INTO notifications (user_id, kind, app_version)
			SELECT id, $1, $2 FROM users FOR KEY SHARE
			RETURNING user_id`, models.NotifyAppUpdated, version)
		if err != nil {
			return err
		}

		users, err = pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])

		return err
	})

	return users, err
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
