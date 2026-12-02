package models

import (
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Session is a signed-in device. Its current token's hash is checked on
// every request; deleting the session logs the device out.
type Session struct {
	ID     pgtype.UUID
	UserID pgtype.UUID
	// TokenHash is the SHA-256 of the session's current token.
	TokenHash []byte
	// UserAgent is the User-Agent header sent at login.
	UserAgent string
	// IP is the client address at login or last refresh; invalid if
	// unknown.
	IP        netip.Addr
	ExpiresAt time.Time
	// Verified is false while the session waits for the TOTP step; only
	// verified sessions authorize requests.
	Verified bool
	// DeviceID identifies the device the session was started on (the
	// sitnis_device cookie, or X-Device-ID from apps); invalid if the
	// client sent none. Interface settings are kept per device.
	DeviceID pgtype.UUID
}
