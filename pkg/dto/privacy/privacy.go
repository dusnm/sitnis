// Package privacy holds the API types for the privacy notice (GET
// /api/v1/privacy).
package privacy

// Privacy is what the privacy notice needs from the server: who runs the
// instance and how long it keeps what.
type Privacy struct {
	// Operator is omitted when the instance doesn't name one
	// (APP_OPERATOR_* unset).
	Operator  *Operator `json:"operator,omitempty"`
	Retention Retention `json:"retention"`
} //	@name	Privacy

// Operator is who runs the instance: the controller of its users'
// personal data. Each field is omitted when unset.
type Operator struct {
	Name string `json:"name,omitempty" example:"Ana Anić"`
	// Contact is an email address or a postal address.
	Contact string `json:"contact,omitempty" example:"privatnost@example.com"`
	Country string `json:"country,omitempty" example:"Srbija"`
} //	@name	PrivacyOperator

// Retention is how long the server keeps data that outlives its use.
// Everything else (the account, expenses, reports) is kept until the user
// deletes it or their account.
type Retention struct {
	// SessionDays is how long a session (with its IP address and browser)
	// lasts without use; expired sessions are deleted within an hour.
	SessionDays int `json:"session_days" example:"30"`
	// SentMailDays is how long a sent (or undeliverable) email is kept.
	SentMailDays int `json:"sent_mail_days" example:"30"`
	// ExportDays is how long a copy of the user's data can be downloaded
	// before it is deleted.
	ExportDays int `json:"export_days" example:"7"`
	// LogRotation describes how the access logs (IP address and user per
	// request) are rotated by default; the operator may configure it
	// differently.
	LogRotation string `json:"log_rotation" example:"Docker json-file: 5 files of up to 10 MB, the oldest overwritten"`
} //	@name	PrivacyRetention
