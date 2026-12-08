// Package email queues and sends the app's email through an outbox table
// (email_outbox): Enqueue renders a mail and stores it; a background
// worker sends due mail, retrying temporary failures with backoff.
//
// This file is the contract that producers (services/auth, monthly
// reports, households, users) build against; change it only with them.
package email

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
)

// ErrDisabled means the server does not send email (APP_SMTP_* unset).
// Producers treat it as "nothing to do".
var ErrDisabled = errors.New("email is not configured")

// Attachment is a file from storage to attach when the mail is sent.
type Attachment struct {
	// StorageKey is its key in file storage (e.g. a monthly report's).
	StorageKey string
	// Name is the file name the recipient sees.
	Name        string
	ContentType string
}

// Mail is one email to queue for a user.
type Mail struct {
	Kind models.EmailKind
	// Data is the kind's *mailer.…Data; Enqueue fills in its Common
	// (name, site, unsubscribe and settings links).
	Data mailer.Data
	// To overrides the recipient address (the new address of an address
	// change); empty sends to the user's.
	To string
	// TokenID is the email_tokens row of the one-time link the mail
	// carries, if any: it isn't sent once that link expired or was used.
	TokenID pgtype.UUID
	// Attachment is optional.
	Attachment *Attachment
}

// Enqueuer queues mail; *Service implements it.
//
// Enqueue skips (returning nil) mail the user doesn't want: a
// non-critical kind (models.EmailKind.Critical) whose preference is off
// (models.EmailPrefs.Wants), or sent to an unverified address. It returns
// ErrDisabled when email is off.
type Enqueuer interface {
	Enabled() bool
	Enqueue(ctx context.Context, u models.User, m Mail) error
	// Link makes an absolute link to a page of the site: Link("/inbox")
	// is APP_PUBLIC_URL + "/inbox". path may carry a query.
	Link(path string) string
}
