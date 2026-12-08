package auth

import "errors"

// Errors of the email flows: verification, password reset and address
// change.
var (
	// ErrDisposableEmail means the address is at a disposable-mail
	// service (mailinator.com and the like), refused at registration and
	// address change.
	ErrDisposableEmail = errors.New("disposable email address")
	// ErrEmailUnverified means the user must verify their address first
	// (only while the server sends email).
	ErrEmailUnverified = errors.New("email address not verified")
	// ErrInvalidEmailToken means a mailed link's token is unknown,
	// expired, used, or no longer matches the account's address.
	ErrInvalidEmailToken = errors.New("invalid or expired link")
	// ErrEmailDisabled means the server does not send email
	// (APP_SMTP_* unset).
	ErrEmailDisabled = errors.New("email is not configured")
	// ErrEmailRateLimited means too many mails of a kind were asked for.
	ErrEmailRateLimited = errors.New("too many emails requested")
	// ErrSameEmail means the new address is the account's current one.
	ErrSameEmail = errors.New("the address is already the account's")
)
