// Package admin reads what the instance's administrators see on the
// Administracija page, and makes the few changes they may.
//
// It is the admin page's only source of data, and it reads accounts and
// how the server is doing, never what households keep: of expenses,
// subscriptions and the rest it selects only COUNT(*), never an amount,
// merchant, item, category or budget. Keep it that way; the package's
// tests check that a household's data never comes out.
package admin

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/repositories"
)

// Repository reads across all users: it takes no owner, unlike the
// others, and is only reached through admin-only routes and the CLI.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Counts are the instance's numbers for the overview.
type Counts struct {
	Users, VerifiedUsers, Admins int
	Households                   int
	// ActiveSessions are verified sessions that haven't expired.
	ActiveSessions    int
	PushSubscriptions int
	Expenses          int
	DatabaseBytes     int64
	// Stored files: monthly reports, ready data exports, profile photos.
	ReportFiles, ExportFiles, Photos int
	ReportBytes, ExportBytes         int64
	// Mail: waiting to be sent, given up on, sent in the last 30 days.
	MailQueued, MailFailed, MailSent int
	// Data exports pending for over an hour (stuck), and failed ones.
	ExportsStuck, ExportsFailed int
}

// Counts reads the overview's numbers at now.
func (r *Repository) Counts(ctx context.Context, now time.Time) (Counts, error) {
	var c Counts
	err := r.db.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM users),
			(SELECT count(*) FROM users WHERE email_verified_at IS NOT NULL),
			(SELECT count(*) FROM users WHERE is_admin),
			(SELECT count(*) FROM households),
			(SELECT count(*) FROM sessions WHERE verified AND expires_at > $1),
			(SELECT count(*) FROM push_subscriptions),
			(SELECT count(*) FROM expenses),
			pg_database_size(current_database()),
			(SELECT count(*) FROM monthly_reports),
			(SELECT COALESCE(sum(size), 0) FROM monthly_reports),
			(SELECT count(*) FROM data_exports WHERE storage_key IS NOT NULL),
			(SELECT COALESCE(sum(size), 0) FROM data_exports WHERE storage_key IS NOT NULL),
			(SELECT count(*) FROM users WHERE photo_key IS NOT NULL),
			(SELECT count(*) FROM email_outbox WHERE sent_at IS NULL AND failed_at IS NULL),
			(SELECT count(*) FROM email_outbox WHERE failed_at IS NOT NULL),
			(SELECT count(*) FROM email_outbox WHERE sent_at > $1 - interval '30 days'),
			(SELECT count(*) FROM data_exports WHERE status = 'pending' AND requested_at < $1 - interval '1 hour'),
			(SELECT count(*) FROM data_exports WHERE status = 'failed')`, now).
		Scan(&c.Users, &c.VerifiedUsers, &c.Admins, &c.Households, &c.ActiveSessions, &c.PushSubscriptions,
			&c.Expenses, &c.DatabaseBytes, &c.ReportFiles, &c.ReportBytes, &c.ExportFiles, &c.ExportBytes,
			&c.Photos, &c.MailQueued, &c.MailFailed, &c.MailSent, &c.ExportsStuck, &c.ExportsFailed)

	return c, err
}

// Migration is a schema_migrations row.
type Migration struct {
	Version   string
	AppliedAt time.Time
}

// Migrations lists the upgrade scripts the database has had.
func (r *Repository) Migrations(ctx context.Context) ([]Migration, error) {
	rows, err := r.db.Query(ctx, `SELECT version, applied_at FROM schema_migrations`)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Migration, error) {
		var m Migration
		err := row.Scan(&m.Version, &m.AppliedAt)

		return m, err
	})
}

// User is an account as administrators see it.
type User struct {
	ID            pgtype.UUID
	Email         string
	DisplayName   string
	EmailVerified bool
	TOTP          bool
	Admin         bool
	HouseholdID   pgtype.UUID
	// HouseholdMembers counts the members of the user's household,
	// the user included.
	HouseholdMembers int
	// Sessions are the user's live, verified sessions.
	Sessions int
	// SessionExpires is when the user's latest session expires; a
	// session's expiry moves forward on every refresh, so it tells when
	// the user was last active. Zero without sessions.
	SessionExpires time.Time
	Devices        int // push subscriptions
}

// MaxUsers caps the users listed at once.
const MaxUsers = 500

// Users lists accounts, newest first, whose email or display name
// contains q (any when q is empty), at most MaxUsers.
func (r *Repository) Users(ctx context.Context, q string, now time.Time) ([]User, error) {
	rows, err := r.db.Query(ctx, `
		SELECT u.id, u.email, u.display_name, u.email_verified_at IS NOT NULL, a.totp_key IS NOT NULL,
		       u.is_admin, m.household_id,
		       (SELECT count(*) FROM household_members o WHERE o.household_id = m.household_id),
		       (SELECT count(*) FROM sessions s WHERE s.user_id = u.id AND s.verified AND s.expires_at > $2),
		       (SELECT max(s.expires_at) FROM sessions s WHERE s.user_id = u.id AND s.verified),
		       (SELECT count(*) FROM push_subscriptions p WHERE p.user_id = u.id)
		FROM users u
		LEFT JOIN auth a ON a.user_id = u.id
		LEFT JOIN household_members m ON m.user_id = u.id
		WHERE $1 = '' OR strpos(lower(u.email), lower($1)) > 0 OR strpos(lower(u.display_name), lower($1)) > 0
		ORDER BY u.id DESC
		LIMIT $3`, q, now, MaxUsers)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (User, error) {
		var u User
		var totp pgtype.Bool
		var expires pgtype.Timestamptz
		err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.EmailVerified, &totp, &u.Admin, &u.HouseholdID,
			&u.HouseholdMembers, &u.Sessions, &expires, &u.Devices)
		u.TOTP, u.SessionExpires = totp.Bool, expires.Time

		return u, err
	})
}

// Household is a household as administrators see it: who is in it and
// how much it holds, never what.
type Household struct {
	ID        pgtype.UUID
	CreatedAt time.Time
	// Members are the members' display names, earliest first.
	Members       []string
	Expenses      int
	Subscriptions int
}

// Households lists every household, newest first.
func (r *Repository) Households(ctx context.Context) ([]Household, error) {
	rows, err := r.db.Query(ctx, `
		SELECT h.id, h.created_at,
		       ARRAY(SELECT u.display_name FROM household_members m JOIN users u ON u.id = m.user_id
		             WHERE m.household_id = h.id ORDER BY m.joined_at, u.id),
		       (SELECT count(*) FROM expenses e WHERE e.household_id = h.id),
		       (SELECT count(*) FROM subscriptions s WHERE s.household_id = h.id)
		FROM households h
		ORDER BY h.id DESC`)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Household, error) {
		var h Household
		err := row.Scan(&h.ID, &h.CreatedAt, &h.Members, &h.Expenses, &h.Subscriptions)

		return h, err
	})
}

// Invite is a registration invite as administrators see it.
type Invite struct {
	ID pgtype.UUID
	// CreatedBy is the inviter's display name; empty for invites the
	// server made (`sitnis invite`).
	CreatedBy string
	CreatedAt time.Time
	// UsedBy is who registered with it; empty when unused, or when that
	// account was deleted.
	UsedBy    string
	UsedAt    time.Time
	RevokedAt time.Time
}

// MaxInvites caps the invites listed.
const MaxInvites = 500

// Invites lists registration invites, newest first.
func (r *Repository) Invites(ctx context.Context) ([]Invite, error) {
	rows, err := r.db.Query(ctx, `
		SELECT i.id, COALESCE(c.display_name, ''), i.created_at, COALESCE(u.display_name, ''), i.used_at, i.revoked_at
		FROM registration_invites i
		LEFT JOIN users c ON c.id = i.created_by
		LEFT JOIN users u ON u.id = i.used_by
		ORDER BY i.created_at DESC, i.id DESC
		LIMIT $1`, MaxInvites)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Invite, error) {
		var i Invite
		var used, revoked pgtype.Timestamptz
		err := row.Scan(&i.ID, &i.CreatedBy, &i.CreatedAt, &i.UsedBy, &used, &revoked)
		i.UsedAt, i.RevokedAt = used.Time, revoked.Time

		return i, err
	})
}

// Mail is an email_outbox row without its subject, bodies or links.
type Mail struct {
	ID            pgtype.UUID
	Kind          string
	To            string
	Attempts      int
	NextAttemptAt time.Time
	FailedAt      time.Time
	LastError     string
	CreatedAt     time.Time
	// Retryable is whether Retry would queue it again: it was given up
	// on, its bodies are kept, and its one-time link (if any) still works.
	Retryable bool
}

// MailStatus selects mail by state.
type MailStatus string

// Mail states.
const (
	MailQueued MailStatus = "queued"
	MailFailed MailStatus = "failed"
)

// MaxMail caps the mail listed.
const MaxMail = 200

// retryable is the condition on email_outbox (as o) for Retry, at $1.
const retryable = `o.failed_at IS NOT NULL AND o.text_body IS NOT NULL
	AND (o.token_id IS NULL OR EXISTS (
		SELECT 1 FROM email_tokens t WHERE t.id = o.token_id AND t.used_at IS NULL AND t.expires_at > $1))`

// Mail lists queued or failed mail, newest first.
func (r *Repository) Mail(ctx context.Context, status MailStatus, now time.Time) ([]Mail, error) {
	where := `o.sent_at IS NULL AND o.failed_at IS NULL`
	if status == MailFailed {
		where = `o.failed_at IS NOT NULL`
	}

	rows, err := r.db.Query(ctx, `
		SELECT o.id, o.kind, o.to_address, o.attempts, o.next_attempt_at, o.failed_at, COALESCE(o.last_error, ''),
		       o.created_at, `+retryable+`
		FROM email_outbox o
		WHERE `+where+`
		ORDER BY o.id DESC
		LIMIT $2`, now, MaxMail)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Mail, error) {
		var m Mail
		var attempts int16
		var failed pgtype.Timestamptz
		err := row.Scan(&m.ID, &m.Kind, &m.To, &attempts, &m.NextAttemptAt, &failed, &m.LastError, &m.CreatedAt, &m.Retryable)
		m.Attempts, m.FailedAt = int(attempts), failed.Time

		return m, err
	})
}

// RetryMail queues failed mail again, due at now, with no attempts made:
// the one with id, or every retryable one when id is invalid. Mail that
// isn't retryable is left alone. It returns how many it queued.
func (r *Repository) RetryMail(ctx context.Context, id pgtype.UUID, now time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE email_outbox o
		SET failed_at = NULL, attempts = 0, next_attempt_at = $1, last_error = NULL
		WHERE `+retryable+` AND ($2::uuid IS NULL OR o.id = $2)`, now, id)
	if err != nil {
		return 0, err
	}

	return tag.RowsAffected(), nil
}

// PushService is how many push subscriptions go through a push service.
type PushService struct {
	Host  string
	Count int
}

// PushServices counts push subscriptions by their push service's host,
// most first; the endpoints themselves stay put.
func (r *Repository) PushServices(ctx context.Context) ([]PushService, error) {
	rows, err := r.db.Query(ctx, `
		SELECT COALESCE(substring(endpoint FROM '^https://([^/:]+)'), ''), count(*)
		FROM push_subscriptions GROUP BY 1 ORDER BY 2 DESC, 1`)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PushService, error) {
		var p PushService
		err := row.Scan(&p.Host, &p.Count)

		return p, err
	})
}

// SignOut deletes all of a user's sessions (their push subscriptions go
// with them) and returns how many there were; repositories.ErrNotFound
// when there is no such user.
func (r *Repository) SignOut(ctx context.Context, userID pgtype.UUID) (int64, error) {
	var n int64
	err := r.db.QueryRow(ctx, `
		WITH gone AS (DELETE FROM sessions WHERE user_id = $1 RETURNING 1)
		SELECT (SELECT count(*) FROM gone) FROM users WHERE id = $1`, userID).Scan(&n)

	return n, repositories.NotFound(err)
}

// JobFacts are what the database says about the background jobs.
type JobFacts struct {
	// RatesDate is the latest exchange rate list's date, RatesFetchedAt
	// when it was fetched; zero without one.
	RatesDate, RatesFetchedAt time.Time
	// The latest price list refresh run; zero StartedAt without one.
	PriceRefresh PriceRefresh
	PriceSources []PriceSource
	// ReportsMonth is the latest month with monthly reports, and
	// ReportsMade how many were made for it.
	ReportsMonth time.Time
	ReportsMade  int
	// Data exports pending and failed, and the latest failure's error.
	ExportsPending, ExportsFailed int
	ExportError                   string
	// Receipts whose details haven't been fetched from the portal yet.
	ReceiptsPending int
	// Subscriptions whose icon hasn't been fetched yet.
	IconsPending int
}

// PriceRefresh is a price_list_refreshes row.
type PriceRefresh struct {
	StartedAt, FinishedAt                  time.Time
	Checked, Imported, Failed, Categorized int
}

// PriceSource is a price_list_downloads row, without its URL's validators.
type PriceSource struct {
	Source     string
	CheckedAt  time.Time
	ImportedAt time.Time
	LastError  string
}

// JobFacts reads what the database says about the background jobs.
func (r *Repository) JobFacts(ctx context.Context) (JobFacts, error) {
	var f JobFacts
	var ratesAt pgtype.Timestamptz
	var ratesDay, reportsMonth pgtype.Date

	err := r.db.QueryRow(ctx, `
		SELECT
			(SELECT list_date FROM exchange_rate_lists ORDER BY list_date DESC LIMIT 1),
			(SELECT fetched_at FROM exchange_rate_lists ORDER BY list_date DESC LIMIT 1),
			(SELECT max(month) FROM monthly_reports),
			(SELECT count(*) FROM monthly_reports WHERE month = (SELECT max(month) FROM monthly_reports)),
			(SELECT count(*) FROM data_exports WHERE status = 'pending'),
			(SELECT count(*) FROM data_exports WHERE status = 'failed'),
			COALESCE((SELECT error FROM data_exports WHERE status = 'failed' ORDER BY requested_at DESC LIMIT 1), ''),
			(SELECT count(*) FROM expenses WHERE url IS NOT NULL AND journal IS NULL),
			(SELECT count(*) FROM subscriptions WHERE icon_status = 'pending')`).
		Scan(&ratesDay, &ratesAt, &reportsMonth, &f.ReportsMade, &f.ExportsPending, &f.ExportsFailed,
			&f.ExportError, &f.ReceiptsPending, &f.IconsPending)
	if err != nil {
		return JobFacts{}, err
	}

	f.RatesDate, f.RatesFetchedAt, f.ReportsMonth = ratesDay.Time, ratesAt.Time, reportsMonth.Time

	var started, finished pgtype.Timestamptz
	err = r.db.QueryRow(ctx, `
		SELECT started_at, finished_at, checked, imported, failed, categorized
		FROM price_list_refreshes ORDER BY started_at DESC LIMIT 1`).
		Scan(&started, &finished, &f.PriceRefresh.Checked, &f.PriceRefresh.Imported, &f.PriceRefresh.Failed,
			&f.PriceRefresh.Categorized)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return JobFacts{}, err
	}

	f.PriceRefresh.StartedAt, f.PriceRefresh.FinishedAt = started.Time, finished.Time

	rows, err := r.db.Query(ctx, `
		SELECT source, checked_at, imported_at, COALESCE(last_error, '')
		FROM price_list_downloads ORDER BY source`)
	if err != nil {
		return JobFacts{}, err
	}

	f.PriceSources, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (PriceSource, error) {
		var s PriceSource
		var imported pgtype.Timestamptz
		err := row.Scan(&s.Source, &s.CheckedAt, &imported, &s.LastError)
		s.ImportedAt = imported.Time

		return s, err
	})

	return f, err
}

// Admin is an administrator, for `sitnis admin list`.
type Admin struct {
	Email       string
	DisplayName string
	TOTP        bool
}

// Admins lists the administrators by email.
func (r *Repository) Admins(ctx context.Context) ([]Admin, error) {
	rows, err := r.db.Query(ctx, `
		SELECT u.email, u.display_name, COALESCE(a.totp_key IS NOT NULL, false)
		FROM users u LEFT JOIN auth a ON a.user_id = u.id
		WHERE u.is_admin ORDER BY lower(u.email)`)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Admin, error) {
		var a Admin
		err := row.Scan(&a.Email, &a.DisplayName, &a.TOTP)

		return a, err
	})
}

// SetAdmin makes the user with email (case-insensitive) an administrator,
// or not, and returns them; repositories.ErrNotFound when there is no
// such user.
func (r *Repository) SetAdmin(ctx context.Context, email string, admin bool) (Admin, error) {
	var a Admin
	err := r.db.QueryRow(ctx, `
		UPDATE users u SET is_admin = $2
		WHERE lower(u.email) = lower($1)
		RETURNING u.email, u.display_name,
		          EXISTS (SELECT 1 FROM auth a WHERE a.user_id = u.id AND a.totp_key IS NOT NULL)`, email, admin).
		Scan(&a.Email, &a.DisplayName, &a.TOTP)

	return a, repositories.NotFound(err)
}

// Person is how the admin page names a user in the audit log.
type Person struct {
	ID          pgtype.UUID
	Email       string
	DisplayName string
}

// People looks up the users with the given IDs, for naming them in the
// audit log; deleted users are missing.
func (r *Repository) People(ctx context.Context, ids []pgtype.UUID) ([]Person, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := r.db.Query(ctx, `SELECT id, email, display_name FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Person, error) {
		var p Person
		err := row.Scan(&p.ID, &p.Email, &p.DisplayName)

		return p, err
	})
}
