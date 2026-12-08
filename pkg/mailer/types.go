// Package mailer builds and sends email: every message is
// multipart/alternative, a plain-text part for clients without HTML and
// an email-safe HTML part (table layout, inline styles, no external
// fonts, images or scripts, light and dark), rendered from Go templates
// that share one layout in the app's design.
//
// This file is the package's contract, shared by the code that builds and
// sends messages (mailer.go, smtp.go), the templates (templates.go) and
// their users (services/email); change it only with all of them.
package mailer

import (
	"context"
	"errors"
	"time"
)

// ErrPermanent wraps a failure retrying won't fix: the server refused the
// message or recipient for good (an SMTP 5xx reply). Anything else
// (4xx replies, network errors, timeouts) is temporary.
var ErrPermanent = errors.New("mail refused permanently")

// Attachment is a file sent with a message.
type Attachment struct {
	// Name is the file name the recipient sees, e.g. sitnis-2026-11.pdf.
	Name        string
	ContentType string
	Data        []byte
}

// Inline is an image shown inside the HTML part, referenced there as
// cid:<ContentID>.
type Inline struct {
	ContentID   string
	ContentType string
	Data        []byte
}

// Address is a mailbox: an address and an optional display name.
type Address struct {
	Address string
	Name    string
}

// Message is one email, ready to build.
type Message struct {
	From Address
	To   Address
	// Subject is plain text (UTF-8); Build encodes it (RFC 2047).
	Subject string
	// Text and HTML are the two alternatives; both are required.
	Text string
	HTML string
	// UnsubscribeURL, when set, adds List-Unsubscribe and
	// List-Unsubscribe-Post: List-Unsubscribe=One-Click (RFC 8058).
	UnsubscribeURL string
	Attachments    []Attachment
	// Inline are images the HTML shows by cid: (the logo); with any, the
	// HTML part goes in multipart/related next to them.
	Inline []Inline
	// Date is the Date header; zero uses the current time.
	Date time.Time
	// ID, when set, identifies this email for good, e.g. its outbox row's
	// UUIDv7: the Message-ID becomes <ID@sender's domain>, the same on
	// every retry. Empty makes a random one.
	ID string
	// IdempotencyKey, when set, goes in the Resend-Idempotency-Key header
	// (1–256 printable ASCII characters). Resend sends a key it has seen in
	// the last 24 hours only once; other servers ignore the header.
	IdempotencyKey string
}

// Sender delivers a built message (Build's output) from one address to
// another. Errors wrap ErrPermanent when retrying won't help.
type Sender interface {
	Send(ctx context.Context, from, to string, raw []byte) error
}

// Rendered is a template's output: the subject and both bodies.
type Rendered struct {
	Subject string
	Text    string
	HTML    string
	// UnsubscribeURL is the link the footer shows (Common.UnsubscribeURL);
	// the message's List-Unsubscribe header points to it too.
	UnsubscribeURL string
}

// Common is what every email shows besides its own content; services/email
// fills it in before rendering.
type Common struct {
	// SiteURL is the site's address (APP_PUBLIC_URL), without a trailing
	// slash.
	SiteURL string
	// UnsubscribeURL is the one-click link that turns notification emails
	// off; every email's footer shows it.
	UnsubscribeURL string
	// SettingsURL opens the notification settings
	// (SiteURL + "/settings#obavestenja").
	SettingsURL string
}

// Base returns the embedded Common, so services/email can fill it in.
func (c *Common) Base() *Common { return c }

// Data is a template's data: a pointer to one of the *Data structs below,
// which all embed Common.
type Data interface {
	Base() *Common
}

// VerifyData is models.EmailVerify: confirm a new account's address.
type VerifyData struct {
	Common
	// URL opens /verify-email?token=….
	URL string
	// ValidFor says how long the link works, e.g. "48 sati".
	ValidFor string
}

// ResetData is models.EmailReset: a password reset link.
type ResetData struct {
	Common
	// URL opens /reset-password?token=….
	URL      string
	ValidFor string
}

// ChangeConfirmData is models.EmailChangeConfirm, sent to the new address.
type ChangeConfirmData struct {
	Common
	// URL opens /confirm-email?token=….
	URL      string
	NewEmail string
	ValidFor string
}

// ChangeNoticeData is models.EmailChangeNotice, sent to the old address
// when a change to NewEmail was asked for.
type ChangeNoticeData struct {
	Common
	NewEmail string
	When     time.Time
}

// PasswordChangedData is models.EmailPasswordChanged: the password was
// reset by email.
type PasswordChangedData struct {
	Common
	When time.Time
	IP   string
}

// AccountDeletedData is models.EmailAccountDeleted: the account was
// deleted. It is sent once the account is gone, so it has no unsubscribe
// link (Common.UnsubscribeURL stays empty).
type AccountDeletedData struct {
	Common
	// Email is the deleted account's address.
	Email string
	When  time.Time
	// GivenTo names the member the user's expenses went to; empty when
	// they were deleted.
	GivenTo string
}

// DataExportData is models.EmailDataExport: a copy of the user's data is
// ready to download (signed in; the file isn't attached).
type DataExportData struct {
	Common
	// Expires is when it is deleted, formatted, e.g. "15. decembra 2026."
	Expires string
	// FilesURL opens the Datoteke page at the export (SiteURL +
	// "/files#podaci").
	FilesURL string
}

// ReportData is models.EmailReport: the monthly report is ready.
type ReportData struct {
	Common
	// Month is the report's month (its first day); MonthName names it in
	// Serbian with the year, e.g. "novembar 2026."
	Month     time.Time
	MonthName string
	// Total is the month's spending, formatted with its currency, e.g.
	// "45.320,50 RSD".
	Total string
	// Household names whose expenses it covers; empty for the user's own.
	Household string
	// InboxURL opens the inbox (SiteURL + "/inbox").
	InboxURL string
	// Attached is true when the PDF is attached.
	Attached bool
}

// SecurityEvent is what a security alert is about.
type SecurityEvent string

// The security alerts.
const (
	SecurityNewSignIn       SecurityEvent = "new_sign_in"
	SecurityPasswordChanged SecurityEvent = "password_changed"
	SecurityTOTPEnabled     SecurityEvent = "totp_enabled"
	SecurityTOTPDisabled    SecurityEvent = "totp_disabled"
)

// SecurityData is models.EmailSecurity.
type SecurityData struct {
	Common
	Event SecurityEvent
	When  time.Time
	// Device describes the client, e.g. "Firefox 140 na Linux"; IP is its
	// address. Both may be empty.
	Device string
	IP     string
	// SessionsURL opens the signed-in devices (SiteURL +
	// "/settings#sesije").
	SessionsURL string
}

// HouseholdEvent is what a household email is about.
type HouseholdEvent string

// The household emails.
const (
	// HouseholdMemberJoined goes to the members when Member joined.
	HouseholdMemberJoined HouseholdEvent = "member_joined"
	// HouseholdRemoved goes to the member who was removed.
	HouseholdRemoved HouseholdEvent = "removed"
)

// HouseholdData is models.EmailHousehold.
type HouseholdData struct {
	Common
	Event HouseholdEvent
	// Household is the household's name; Member the one who joined.
	Household string
	Member    string
	// HouseholdURL opens the household page (SiteURL + "/household").
	HouseholdURL string
}

// PageState is which unsubscribe page to show.
type PageState string

// The unsubscribe pages (GET and POST /email/unsubscribe/{token}).
const (
	// PageConfirm asks "Odjavi me" (GET: changes nothing).
	PageConfirm PageState = "confirm"
	// PageUnsubscribed confirms the unsubscribe and offers to undo it.
	PageUnsubscribed PageState = "unsubscribed"
	// PageResubscribed confirms notification emails are on again.
	PageResubscribed PageState = "resubscribed"
	// PageNotFound is for an unknown link.
	PageNotFound PageState = "not_found"
)

// PageData is an unsubscribe page's data.
type PageData struct {
	State PageState
	// Email is the address the link belongs to (empty for PageNotFound).
	Email string
	// UnsubscribeURL and ResubscribeURL are the forms' actions.
	UnsubscribeURL string
	ResubscribeURL string
	SiteURL        string
	SettingsURL    string
}
