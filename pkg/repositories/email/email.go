// Package email stores outgoing mail (email_outbox), checks the one-time
// links it carries (email_tokens) and the users' unsubscribe tokens.
package email

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// Queued is an email_outbox row.
type Queued struct {
	ID pgtype.UUID
	// UserID is invalid for mail not sent to a user.
	UserID  pgtype.UUID
	Kind    models.EmailKind
	To      string
	Subject string
	// Text and HTML are empty once the mail was sent.
	Text           string
	HTML           string
	UnsubscribeURL string
	// AttachmentKey is a file storage key, AttachmentName its file name;
	// both empty without an attachment.
	AttachmentKey  string
	AttachmentName string
	// TokenID is the one-time link's email_tokens row, if the mail has one.
	TokenID       pgtype.UUID
	Attempts      int
	NextAttemptAt time.Time
	SentAt        time.Time
	FailedAt      time.Time
	LastError     string
	CreatedAt     time.Time
}

// Repository reads and writes email_outbox and email_tokens, and the
// users' unsubscribe tokens.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

const columns = `id, user_id, kind, to_address, subject, text_body, html_body, unsubscribe_url,
	attachment_key, attachment_name, token_id, attempts, next_attempt_at, sent_at, failed_at,
	last_error, created_at`

func scan(row pgx.CollectableRow) (Queued, error) {
	var q Queued
	var text, html, unsub, key, name, lastErr pgtype.Text
	var sent, failed pgtype.Timestamptz
	var attempts int16

	err := row.Scan(&q.ID, &q.UserID, &q.Kind, &q.To, &q.Subject, &text, &html, &unsub, &key, &name,
		&q.TokenID, &attempts, &q.NextAttemptAt, &sent, &failed, &lastErr, &q.CreatedAt)

	q.Text, q.HTML, q.UnsubscribeURL = text.String, html.String, unsub.String
	q.AttachmentKey, q.AttachmentName, q.LastError = key.String, name.String, lastErr.String
	q.Attempts, q.SentAt, q.FailedAt = int(attempts), sent.Time, failed.Time

	return q, err
}

func nullText(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

// Insert queues a mail, due at once, and returns its ID.
func (r *Repository) Insert(ctx context.Context, q Queued) (pgtype.UUID, error) {
	var id pgtype.UUID
	err := r.db.QueryRow(ctx, `
		INSERT INTO email_outbox (user_id, kind, to_address, subject, text_body, html_body, unsubscribe_url,
			attachment_key, attachment_name, token_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id`,
		q.UserID, q.Kind, q.To, q.Subject, q.Text, q.HTML, nullText(q.UnsubscribeURL),
		nullText(q.AttachmentKey), nullText(q.AttachmentName), q.TokenID).Scan(&id)

	return id, err
}

// Get returns a queued mail, or repositories.ErrNotFound.
func (r *Repository) Get(ctx context.Context, id pgtype.UUID) (Queued, error) {
	rows, err := r.db.Query(ctx, `SELECT `+columns+` FROM email_outbox WHERE id = $1`, id)
	if err != nil {
		return Queued{}, err
	}

	q, err := pgx.CollectExactlyOneRow(rows, scan)

	return q, repositories.NotFound(err)
}

// Claim takes up to limit mails due at now (not sent, not given up on)
// and leases them until now + lease: their next_attempt_at moves there,
// so no other worker takes them while this one sends. Rows another
// worker is claiming at the same moment are skipped (SKIP LOCKED). The
// oldest due come first. The caller records each one's outcome (MarkSent,
// MarkRetry, MarkFailed) or gives it back (Release).
func (r *Repository) Claim(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]Queued, error) {
	rows, err := r.db.Query(ctx, `
		WITH due AS (
			SELECT id AS due_id FROM email_outbox
			WHERE sent_at IS NULL AND failed_at IS NULL AND next_attempt_at <= $1
			ORDER BY next_attempt_at, id
			LIMIT $3
			FOR UPDATE SKIP LOCKED
		)
		UPDATE email_outbox SET next_attempt_at = $2
		FROM due WHERE id = due_id
		RETURNING `+columns, now, now.Add(lease), limit)
	if err != nil {
		return nil, err
	}

	claimed, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, err
	}

	// RETURNING has no order; the IDs are UUIDv7, so in creation order.
	slices.SortFunc(claimed, func(a, b Queued) int {
		return slices.Compare(a.ID.Bytes[:], b.ID.Bytes[:])
	})

	return claimed, nil
}

// Release gives claimed mails that weren't tried back, due at now (e.g.
// when the worker stops in the middle of a batch).
func (r *Repository) Release(ctx context.Context, ids []pgtype.UUID, now time.Time) error {
	if len(ids) == 0 {
		return nil
	}

	_, err := r.db.Exec(ctx, `
		UPDATE email_outbox SET next_attempt_at = $2
		WHERE id = ANY($1) AND sent_at IS NULL AND failed_at IS NULL`, ids, now)

	return err
}

// MarkSent records that a mail was sent, and clears its bodies (they may
// hold one-time links).
func (r *Repository) MarkSent(ctx context.Context, id pgtype.UUID, at time.Time) error {
	return r.exec(ctx, `
		UPDATE email_outbox SET sent_at = $2, text_body = NULL, html_body = NULL, last_error = NULL
		WHERE id = $1`, id, at)
}

// MarkRetry records a failed attempt: attempts is the number made so far,
// next when to try again.
func (r *Repository) MarkRetry(ctx context.Context, id pgtype.UUID, attempts int, next time.Time, lastErr string) error {
	return r.exec(ctx, `
		UPDATE email_outbox SET attempts = $2, next_attempt_at = $3, last_error = $4
		WHERE id = $1`, id, attempts, next, lastErr)
}

// MarkFailed gives up on a mail and records why. attempts is the number
// made so far. Its bodies are kept, so an administrator can queue it
// again (after an outage, say) until Purge deletes it, unless its
// one-time link no longer works at at: then it can never be sent, and
// they are cleared.
func (r *Repository) MarkFailed(ctx context.Context, id pgtype.UUID, attempts int, at time.Time, lastErr string) error {
	return r.exec(ctx, `
		UPDATE email_outbox o
		SET attempts = $2, failed_at = $3, last_error = $4,
		    text_body = CASE WHEN `+deadLink+` THEN NULL ELSE text_body END,
		    html_body = CASE WHEN `+deadLink+` THEN NULL ELSE html_body END
		WHERE id = $1`, id, attempts, at, lastErr)
}

// deadLink is true for an email_outbox row (o) whose one-time link no
// longer works at $3.
const deadLink = `(o.token_id IS NOT NULL AND NOT EXISTS (
	SELECT 1 FROM email_tokens t WHERE t.id = o.token_id AND t.used_at IS NULL AND t.expires_at > $3))`

func (r *Repository) exec(ctx context.Context, sql string, args ...any) error {
	tag, err := r.db.Exec(ctx, sql, args...)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return nil
}

// TokenUsable reports whether the one-time link's email_tokens row still
// works at now: it exists, wasn't used and hasn't expired.
func (r *Repository) TokenUsable(ctx context.Context, tokenID pgtype.UUID, now time.Time) (bool, error) {
	var ok bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM email_tokens WHERE id = $1 AND used_at IS NULL AND expires_at > $2)`,
		tokenID, now).Scan(&ok)

	return ok, err
}

// Purge deletes mail sent or given up on more than 30 days before now,
// and one-time links used or expired more than 7 days before now. It
// returns how many of each it deleted.
func (r *Repository) Purge(ctx context.Context, now time.Time) (mails, tokens int64, err error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM email_outbox WHERE sent_at < $1 OR failed_at < $1`, now.AddDate(0, 0, -30))
	if err != nil {
		return 0, 0, err
	}

	mails = tag.RowsAffected()

	week := now.AddDate(0, 0, -7)
	tag, err = r.db.Exec(ctx, `
		DELETE FROM email_tokens WHERE used_at < $1 OR expires_at < $1`, week)
	if err != nil {
		return mails, 0, err
	}

	return mails, tag.RowsAffected(), nil
}

// EnsureUnsubscribeToken returns the user's unsubscribe token, storing
// candidate first if the user has none yet; concurrent calls agree on
// one. It returns repositories.ErrNotFound for an unknown user.
func (r *Repository) EnsureUnsubscribeToken(ctx context.Context, userID pgtype.UUID, candidate string) (string, error) {
	var token pgtype.Text
	err := r.db.QueryRow(ctx, `SELECT email_unsubscribe_token FROM users WHERE id = $1`, userID).Scan(&token)
	if err != nil {
		return "", repositories.NotFound(err)
	}

	if token.Valid {
		return token.String, nil
	}

	// Only written when missing, so sending mail doesn't touch the row
	// (and replicate it) every time.
	err = r.db.QueryRow(ctx, `
		UPDATE users SET email_unsubscribe_token = COALESCE(email_unsubscribe_token, $2)
		WHERE id = $1
		RETURNING email_unsubscribe_token`, userID, candidate).Scan(&token)
	if err != nil {
		return "", repositories.NotFound(err)
	}

	return token.String, nil
}
