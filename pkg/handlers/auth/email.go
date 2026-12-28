package auth

import (
	"context"
	"net/http"
	"net/netip"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	dto "sitnis/pkg/dto/auth"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	authsvc "sitnis/pkg/services/auth"
)

// EmailService is what the email handlers need from
// *services/auth.Service: address verification and password reset.
type EmailService interface {
	EmailEnabled() bool
	VerifyEmail(ctx context.Context, token string) (string, error)
	ResendVerification(ctx context.Context, userID pgtype.UUID) (bool, error)
	ConfirmEmailChange(ctx context.Context, token string, current *authsvc.Principal) (string, error)
	ForgotPassword(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, token, password, code string, ip netip.Addr) error
}

// EmailAddress is the body of a verified or changed address's response.
type EmailAddress struct {
	Email string `json:"email" example:"ana@example.com"`
} //	@name	EmailAddress

// Options handles GET /api/v1/auth/options.
//
//	@Summary		Sign-in options
//	@Description	What the server offers before signing in: email is true when it sends email (addresses are verified, and forgotten passwords can be reset by email).
//	@Tags			auth
//	@Produce		json
//	@Success		200	{object}	apidoc.Envelope{data=dto.Options}
//	@Failure		429	{object}	apidoc.Problem	"Too many requests from this IP (code rate_limited)"
//	@Router			/api/v1/auth/options [get]
func Options(svc EmailService) sienna.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) error {
		return sienna.OK(w, dto.Options{Email: svc.EmailEnabled()})
	}
}

// VerifyEmail handles POST /api/v1/auth/email/verify.
//
//	@Summary		Verify the email address
//	@Description	Send the token from a verification link (/verify-email?token=…). Works signed in or out. Each link works once, for 48 hours, and only while the account still has the address it was sent to; a newer link replaces older ones. After verifying, refresh the session token (POST /api/v1/auth/refresh) to get one PowerSync accepts.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.TokenRequest					true	"Token from the link"
//	@Success		200		{object}	apidoc.Envelope{data=EmailAddress}	"The address is verified"
//	@Failure		422		{object}	apidoc.Problem						"Unknown, expired, used or stale link (code invalid_link)"
//	@Failure		429		{object}	apidoc.Problem						"Too many requests from this IP (code rate_limited)"
//	@Router			/api/v1/auth/email/verify [post]
func VerifyEmail(svc EmailService) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		in, err := sienna.DecodeJSON[dto.TokenRequest](r, maxBody)
		if err != nil {
			return err
		}

		address, err := svc.VerifyEmail(r.Context(), in.Token)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, EmailAddress{Email: address})
	}
}

// ResendVerification handles POST /api/v1/auth/email/resend.
//
//	@Summary		Send the verification link again
//	@Description	Mails a new verification link to the account's address; older links stop working. 202 when sent, 204 when the address is already verified. At most once a minute and five times an hour.
//	@Tags			auth
//	@Security		BearerAuth
//	@Success		202	"Sent"
//	@Success		204	"Already verified"
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		409	{object}	apidoc.Problem	"The server sends no email (code email_disabled)"
//	@Failure		429	{object}	apidoc.Problem	"Too many links asked for (code rate_limited)"
//	@Router			/api/v1/auth/email/resend [post]
func ResendVerification(svc EmailService) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := currentUser(r)
		if err != nil {
			return err
		}

		sent, err := svc.ResendVerification(r.Context(), u.ID)
		if err != nil {
			return handlererrors.Map(err)
		}

		if !sent {
			return sienna.NoContent(w)
		}

		w.WriteHeader(http.StatusAccepted)

		return nil
	}
}

// ConfirmEmail handles POST /api/v1/auth/email/confirm.
//
//	@Summary		Confirm an address change
//	@Description	Send the token from the link mailed to the new address (/confirm-email?token=…); the account's address changes to it, verified. The user's other sessions end; the caller's stays when signed in as that user. Each link works once, for 24 hours.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dto.TokenRequest					true	"Token from the link"
//	@Success		200		{object}	apidoc.Envelope{data=EmailAddress}	"The new address"
//	@Failure		409		{object}	apidoc.Problem						"Another account took the address meanwhile (code email_taken)"
//	@Failure		422		{object}	apidoc.Problem						"Unknown, expired or used link (code invalid_link)"
//	@Failure		429		{object}	apidoc.Problem						"Too many requests from this IP (code rate_limited)"
//	@Router			/api/v1/auth/email/confirm [post]
func ConfirmEmail(svc EmailService) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		in, err := sienna.DecodeJSON[dto.TokenRequest](r, maxBody)
		if err != nil {
			return err
		}

		var current *authsvc.Principal
		if u, ok := identity.CurrentUser(r.Context()); ok {
			p := u.Principal()
			current = &p
		}

		address, err := svc.ConfirmEmailChange(r.Context(), in.Token, current)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, EmailAddress{Email: address})
	}
}

// ForgotPassword handles POST /api/v1/auth/password/forgot.
//
//	@Summary		Forgotten password
//	@Description	Mails a password reset link (valid for an hour) if an account has the address and it is verified. Always 202, whether or not there is such an account. At most three times an hour per address.
//	@Tags			auth
//	@Accept			json
//	@Param			body	body	dto.ForgotPasswordRequest	true	"The account's address"
//	@Success		202		"Mailed, if there is such an account"
//	@Failure		409		{object}	apidoc.Problem	"The server sends no email (code email_disabled)"
//	@Failure		422		{object}	apidoc.Problem	"Invalid fields (code validation_error)"
//	@Failure		429		{object}	apidoc.Problem	"Too many requests (code rate_limited)"
//	@Router			/api/v1/auth/password/forgot [post]
func ForgotPassword(svc EmailService) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		in, err := sienna.DecodeJSON[dto.ForgotPasswordRequest](r, maxBody)
		if err != nil {
			return err
		}

		if err := svc.ForgotPassword(r.Context(), in.Email); err != nil {
			return handlererrors.Map(err)
		}

		w.WriteHeader(http.StatusAccepted)

		return nil
	}
}

// ResetPassword handles POST /api/v1/auth/password/reset.
//
//	@Summary		Reset the password
//	@Description	Sets a new password with the token from a reset link (/reset-password?token=…). With two-factor on, a current code is needed too (totp_code; without it 422 totp_required, and the link keeps working). Every session ends: sign in again. A notice is mailed.
//	@Tags			auth
//	@Accept			json
//	@Param			body	body	dto.ResetPasswordRequest	true	"Token, new password and, with two-factor, a code"
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Wrong two-factor code (code invalid_credentials)"
//	@Failure		422	{object}	apidoc.Problem	"Unknown, expired or used link (invalid_link), a code is needed (totp_required), or an invalid password (password_length)"
//	@Failure		429	{object}	apidoc.Problem	"Too many requests (code rate_limited)"
//	@Router			/api/v1/auth/password/reset [post]
func ResetPassword(svc EmailService) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		in, err := sienna.DecodeJSON[dto.ResetPasswordRequest](r, maxBody)
		if err != nil {
			return err
		}

		if err := svc.ResetPassword(r.Context(), in.Token, in.Password, in.TOTPCode, sienna.ClientIP(r.Context())); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}
