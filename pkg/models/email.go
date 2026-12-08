package models

// EmailKind is what an email is about; it picks the template and whether
// the user's preferences may stop it.
type EmailKind string

// The emails Sitniš sends.
const (
	// EmailVerify carries the link that confirms a new account's address.
	EmailVerify EmailKind = "verify"
	// EmailReset carries a password reset link.
	EmailReset EmailKind = "reset"
	// EmailChangeConfirm goes to a new address and confirms the change.
	EmailChangeConfirm EmailKind = "change_confirm"
	// EmailChangeNotice tells the old address a change was asked for.
	EmailChangeNotice EmailKind = "change_notice"
	// EmailPasswordChanged says the password was reset by email.
	EmailPasswordChanged EmailKind = "password_changed"
	// EmailReport is the monthly report, its PDF attached.
	EmailReport EmailKind = "report"
	// EmailSecurity is a security alert: a sign-in on a new device, a
	// changed password, two-factor turned on or off.
	EmailSecurity EmailKind = "security"
	// EmailHousehold is a household change: someone joined, or the user
	// was removed.
	EmailHousehold EmailKind = "household"
	// EmailAccountDeleted confirms the account was deleted; sent right
	// away, never queued (the queue's rows go with the account).
	EmailAccountDeleted EmailKind = "account_deleted"
	// EmailDataExport says a requested copy of the user's data is ready.
	EmailDataExport EmailKind = "data_export"
)

// EmailKinds lists every kind.
var EmailKinds = []EmailKind{
	EmailVerify, EmailReset, EmailChangeConfirm, EmailChangeNotice, EmailPasswordChanged,
	EmailReport, EmailSecurity, EmailHousehold, EmailAccountDeleted, EmailDataExport,
}

// Critical reports whether the account needs this mail: it is sent even
// to users who turned notification emails off (unsubscribed), and even to
// an unverified address when it is about verifying one.
func (k EmailKind) Critical() bool {
	switch k {
	case EmailVerify, EmailReset, EmailChangeConfirm, EmailChangeNotice, EmailPasswordChanged,
		EmailAccountDeleted, EmailDataExport:
		return true
	}

	return false
}

// EmailPrefs are the notification emails a user wants (all on by
// default). Critical mail ignores them.
type EmailPrefs struct {
	// Reports: the monthly report, PDF attached.
	Reports bool
	// Security: sign-in on a new device, password and two-factor changes.
	Security bool
	// Household: someone joined the household, or the user was removed.
	Household bool
}

// AllEmailPrefs has every notification email on: what resubscribing
// turns on. New users start with all of them off (the zero value).
func AllEmailPrefs() EmailPrefs {
	return EmailPrefs{Reports: true, Security: true, Household: true}
}

// Wants reports whether a mail of kind k may be sent to a user with
// these preferences: always for critical kinds, otherwise when its
// preference is on.
func (p EmailPrefs) Wants(k EmailKind) bool {
	switch k {
	case EmailReport:
		return p.Reports
	case EmailSecurity:
		return p.Security
	case EmailHousehold:
		return p.Household
	}

	return k.Critical()
}

// EmailTokenPurpose is what a mailed one-time link does.
type EmailTokenPurpose string

// The one-time link purposes (email_tokens.purpose).
const (
	TokenVerify EmailTokenPurpose = "verify"
	TokenReset  EmailTokenPurpose = "reset"
	TokenChange EmailTokenPurpose = "change"
)
