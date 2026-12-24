// Package auth holds the API types for authentication: sign-up, login,
// sessions and TOTP.
package auth

import (
	"net/mail"
	"strings"
	"time"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	"sitnis/pkg/dto/users"
	"sitnis/pkg/models"
	authsvc "sitnis/pkg/services/auth"
	"sitnis/pkg/useragent"
)

// Me is the body of GET /api/v1/me: the authenticated principal.
type Me struct {
	ID string `json:"id"`
	// EmailVerified is false while the address is unconfirmed; with
	// EmailRequired, the app then only allows verifying it.
	EmailVerified bool `json:"email_verified"`
	// EmailRequired is true when the server sends email, so the address
	// must be verified before the app can be used.
	EmailRequired bool `json:"email_required"`
	// IsAdmin is true for the instance's administrators, who may open
	// the Administracija page (/api/v1/admin/...).
	IsAdmin bool `json:"is_admin"`
} //	@name	Me

// RegisterRequest is the body of POST /api/v1/auth/register.
type RegisterRequest struct {
	Email       string `json:"email" validate:"required" example:"ana@example.com"`
	DisplayName string `json:"display_name" validate:"required" example:"Ana Anić"`
	Password    string `json:"password" validate:"required" minLength:"8" maxLength:"1024"`
	// Invite is the code from a registration link (/register?invite=…).
	Invite string `json:"invite" validate:"required" example:"q3V9kZx0d2Wl7m1sTn4bYA"`
} //	@name	RegisterRequest

// Validate implements sienna.Validator.
func (r RegisterRequest) Validate() error {
	var v sienna.ValidationError

	if a, err := mail.ParseAddress(r.Email); err != nil || a.Address != r.Email {
		v.Add("/email", "must be an email address")
	}

	users.CheckDisplayName(&v, "/display_name", r.DisplayName)

	if len(r.Password) < 8 || len(r.Password) > 1024 {
		v.Add("/password", "must be 8 to 1024 bytes")
	}

	if strings.TrimSpace(r.Invite) == "" || len(r.Invite) > 100 {
		v.Add("/invite", "is required")
	}

	return v.Err()
}

// LoginRequest is the body of POST /api/v1/auth/login, the password step.
type LoginRequest struct {
	Email    string `json:"email" validate:"required" example:"ana@example.com"`
	Password string `json:"password" validate:"required"`
} //	@name	LoginRequest

// Validate implements sienna.Validator.
func (r LoginRequest) Validate() error {
	var v sienna.ValidationError

	if r.Email == "" {
		v.Add("/email", "is required")
	}

	if r.Password == "" {
		v.Add("/password", "is required")
	}

	return v.Err()
}

// Session is returned by register, login, the TOTP step and refresh.
// When TOTPRequired is true (login for a user with TOTP), Token is a
// pending token: opaque "<session ID>.<secret>" (not a JWT), valid for
// 5 minutes (token_expires_at), only for
// POST /api/v1/auth/login/totp; send the code there to get a session token. Send Token as
// "Authorization: Bearer <token>" to the API and to PowerSync; refresh it
// before TokenExpiresAt (or after, while the session lasts).
type Session struct {
	Token            string `json:"token"`
	TokenExpiresAt   string `json:"token_expires_at"`
	SessionID        string `json:"session_id"`
	SessionExpiresAt string `json:"session_expires_at"`
	TOTPRequired     bool   `json:"totp_required"`
} //	@name	Session

// FromSession converts an issued session.
func FromSession(s authsvc.Session) Session {
	return Session{
		Token:            s.Token,
		TokenExpiresAt:   s.TokenExpiresAt.UTC().Format(time.RFC3339),
		SessionID:        dto.FormatID(s.SessionID),
		SessionExpiresAt: s.SessionExpiresAt.UTC().Format(time.RFC3339),
		TOTPRequired:     s.TOTPRequired,
	}
}

// TOTPLoginRequest is the body of POST /api/v1/auth/login/totp, the
// second login step; the pending token from login goes in the
// Authorization header.
type TOTPLoginRequest struct {
	Code string `json:"code" validate:"required" example:"123456"`
} //	@name	TOTPLoginRequest

// Validate implements sienna.Validator.
func (r TOTPLoginRequest) Validate() error {
	var v sienna.ValidationError
	if r.Code == "" {
		v.Add("/code", "is required")
	}

	return v.Err()
}

// SessionInfo is a session in GET /api/v1/auth/sessions. UserAgent is
// the header as sent at login; Client is what it says, for display.
type SessionInfo struct {
	ID        string         `json:"id"`
	UserAgent string         `json:"user_agent"`
	Client    useragent.Info `json:"client"`
	// Label is a one-line description, e.g. "Firefox 133 on Linux".
	Label     string `json:"label" example:"Sitniš 1.2.0 on Pixel 8, Android 16"`
	IP        string `json:"ip,omitempty"`
	ExpiresAt string `json:"expires_at"`
	// Current marks the session making the request.
	Current bool `json:"current"`
} //	@name	SessionInfo

// FromSessions converts sessions, marking the current one.
func FromSessions(list []models.Session, current pgtype.UUID) []SessionInfo {
	out := make([]SessionInfo, 0, len(list))
	for _, s := range list {
		client := useragent.Describe(s.UserAgent)
		info := SessionInfo{
			ID:        dto.FormatID(s.ID),
			UserAgent: s.UserAgent,
			Client:    client,
			Label:     client.Label(),
			ExpiresAt: s.ExpiresAt.UTC().Format(time.RFC3339),
			Current:   s.ID == current,
		}
		if s.IP.IsValid() {
			info.IP = s.IP.String()
		}

		out = append(out, info)
	}

	return out
}

// PasswordRequest is the body of POST /api/v1/auth/password.
type PasswordRequest struct {
	Current string `json:"current_password" validate:"required"`
	New     string `json:"new_password" validate:"required" minLength:"8" maxLength:"1024"`
	// TOTPCode is required when two-factor is on.
	TOTPCode string `json:"totp_code,omitempty" example:"123456"`
} //	@name	PasswordRequest

// Validate implements sienna.Validator.
func (r PasswordRequest) Validate() error {
	var v sienna.ValidationError

	if r.Current == "" {
		v.Add("/current_password", "is required")
	}

	if len(r.New) < 8 || len(r.New) > 1024 {
		v.Add("/new_password", "must be 8 to 1024 bytes")
	}

	return v.Err()
}

// TOTPSetupRequest is the body of POST /api/v1/auth/totp/setup.
// Algorithm is "SHA1" (the default) or "SHA256".
type TOTPSetupRequest struct {
	Algorithm string `json:"algorithm,omitempty" enums:"SHA1,SHA256" default:"SHA1"`
} //	@name	TOTPSetupRequest

// TOTPSetup is a new TOTP secret to show (or encode as a QR code) until
// the user confirms a first code. Clients must show Warning when present.
type TOTPSetup struct {
	Algorithm string `json:"algorithm" enums:"SHA1,SHA256"`
	Secret    string `json:"secret"`
	URI       string `json:"otpauth_uri"`
	Warning   string `json:"warning,omitempty"`
} //	@name	TOTPSetup

// FromTOTPSetup converts a setup.
func FromTOTPSetup(s authsvc.TOTPSetup) TOTPSetup {
	return TOTPSetup{Algorithm: string(s.Algorithm), Secret: s.Secret, URI: s.URI, Warning: s.Warning}
}

// TOTPConfirmRequest turns TOTP on: the secret and algorithm from setup
// and a code the authenticator app shows.
type TOTPConfirmRequest struct {
	Secret    string `json:"secret" validate:"required"`
	Algorithm string `json:"algorithm,omitempty" enums:"SHA1,SHA256" default:"SHA1"`
	Code      string `json:"code" validate:"required" example:"123456"`
} //	@name	TOTPConfirmRequest

// Validate implements sienna.Validator.
func (r TOTPConfirmRequest) Validate() error {
	var v sienna.ValidationError

	if r.Secret == "" {
		v.Add("/secret", "is required")
	}

	if r.Code == "" {
		v.Add("/code", "is required")
	}

	return v.Err()
}

// TOTPDisableRequest turns TOTP off.
type TOTPDisableRequest struct {
	Password string `json:"password" validate:"required"`
	Code     string `json:"code" validate:"required" example:"123456"`
} //	@name	TOTPDisableRequest

// Validate implements sienna.Validator.
func (r TOTPDisableRequest) Validate() error {
	var v sienna.ValidationError

	if r.Password == "" {
		v.Add("/password", "is required")
	}

	if r.Code == "" {
		v.Add("/code", "is required")
	}

	return v.Err()
}

// Options is the body of GET /api/v1/auth/options: what this server
// offers before signing in.
type Options struct {
	// Email is true when the server sends email: addresses are verified,
	// and forgotten passwords can be reset by email.
	Email bool `json:"email"`
} //	@name	AuthOptions

// TokenRequest carries a one-time token from a mailed link: the body of
// POST /api/v1/auth/email/verify and /api/v1/auth/email/confirm.
type TokenRequest struct {
	Token string `json:"token" validate:"required"`
} //	@name	TokenRequest

// Validate implements sienna.Validator.
func (r TokenRequest) Validate() error {
	var v sienna.ValidationError
	if r.Token == "" || len(r.Token) > 200 {
		v.Add("/token", "is required")
	}

	return v.Err()
}

// ForgotPasswordRequest is the body of POST /api/v1/auth/password/forgot.
type ForgotPasswordRequest struct {
	Email string `json:"email" validate:"required" example:"ana@example.com"`
} //	@name	ForgotPasswordRequest

// Validate implements sienna.Validator.
func (r ForgotPasswordRequest) Validate() error {
	var v sienna.ValidationError
	users.CheckEmail(&v, "/email", r.Email)

	return v.Err()
}

// ResetPasswordRequest is the body of POST /api/v1/auth/password/reset.
type ResetPasswordRequest struct {
	// Token is from the reset link (/reset-password?token=…).
	Token    string `json:"token" validate:"required"`
	Password string `json:"password" validate:"required" minLength:"8" maxLength:"1024"`
	// TOTPCode is required when two-factor is on (code totp_required).
	TOTPCode string `json:"totp_code,omitempty" example:"123456"`
} //	@name	ResetPasswordRequest

// Validate implements sienna.Validator.
func (r ResetPasswordRequest) Validate() error {
	var v sienna.ValidationError
	if r.Token == "" || len(r.Token) > 200 {
		v.Add("/token", "is required")
	}

	if len(r.Password) < 8 || len(r.Password) > 1024 {
		v.Add("/password", "must be 8 to 1024 bytes")
	}

	return v.Err()
}

// DeleteAccountRequest deletes the signed-in user's account
// (POST /api/v1/me/delete).
type DeleteAccountRequest struct {
	Password string `json:"password" validate:"required"`
	// Code is a current TOTP code; required when two-factor is on.
	Code string `json:"code,omitempty" example:"123456"`
	// GiveTo is the household member who takes over the user's expenses;
	// without it they are deleted with the account.
	GiveTo string `json:"give_to,omitempty" format:"uuid"`
	// Confirm is the phrase "obriši moj nalog", typed by the user (spaces
	// around it and case don't matter). Anything else is refused with
	// confirmation_required.
	Confirm string `json:"confirm" validate:"required" example:"obriši moj nalog"`
} //	@name	DeleteAccountRequest

// Validate implements sienna.Validator. The phrase itself is checked by
// the service, so a wrong one gets its own error code.
func (r DeleteAccountRequest) Validate() error {
	var v sienna.ValidationError

	if r.Password == "" {
		v.Add("/password", "is required")
	}

	return v.Err()
}
