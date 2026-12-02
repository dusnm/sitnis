package auth

import (
	"net/http"

	"github.com/dusnm/sienna"

	dto "sitnis/pkg/dto/auth"
	"sitnis/pkg/handlers/handlererrors"
)

// StartTOTP handles POST /api/v1/auth/totp/setup: returns a new secret for
// the authenticator app. Nothing is stored until it is confirmed.
//
//	@Summary		Start TOTP setup
//	@Description	Returns a new secret and otpauth:// URI for an authenticator app; nothing is stored until it is confirmed. algorithm is SHA1 (default) or SHA256. For SHA256 the response has a warning the client must show: some apps only support SHA-1, and their codes would never match.
//	@Tags			totp
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.TOTPSetupRequest	false	"Algorithm (optional)"
//	@Success		200		{object}	apidoc.Envelope{data=dto.TOTPSetup}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		409		{object}	apidoc.Problem	"TOTP is already on"
//	@Failure		422		{object}	apidoc.Problem	"Unknown algorithm"
//	@Router			/api/v1/auth/totp/setup [post]
func StartTOTP(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := currentUser(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dto.TOTPSetupRequest](r, maxBody)
		if err != nil {
			return err
		}

		setup, err := svc.StartTOTP(r.Context(), u.ID, in.Algorithm)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dto.FromTOTPSetup(setup))
	}
}

// ConfirmTOTP handles POST /api/v1/auth/totp/confirm: turns TOTP on with
// a code from the app. Other sessions are signed out.
//
//	@Summary		Confirm TOTP setup
//	@Description	Turns TOTP on once a code from the app matches the secret and algorithm from setup. Other sessions are signed out. A non-matching code changes nothing (code invalid_totp_code).
//	@Tags			totp
//	@Accept			json
//	@Security		BearerAuth
//	@Param			body	body	dto.TOTPConfirmRequest	true	"Secret, algorithm and code"
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		409	{object}	apidoc.Problem	"TOTP is already on"
//	@Failure		422	{object}	apidoc.Problem	"Wrong code (invalid_totp_code) or malformed secret/algorithm"
//	@Failure		429	{object}	apidoc.Problem	"Too many requests from this IP (code rate_limited)"
//	@Router			/api/v1/auth/totp/confirm [post]
func ConfirmTOTP(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := currentUser(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dto.TOTPConfirmRequest](r, maxBody)
		if err != nil {
			return err
		}

		if err := svc.ConfirmTOTP(r.Context(), u.Principal(), in.Secret, in.Algorithm, in.Code); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// DisableTOTP handles POST /api/v1/auth/totp/disable, which needs the
// password and a current code. Other sessions are signed out.
//
//	@Summary		Turn TOTP off
//	@Description	Needs the password and a current code. Other sessions are signed out.
//	@Tags			totp
//	@Accept			json
//	@Security		BearerAuth
//	@Param			body	body	dto.TOTPDisableRequest	true	"Password and code"
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in, or wrong password (invalid_credentials)"
//	@Failure		409	{object}	apidoc.Problem	"TOTP is off"
//	@Failure		422	{object}	apidoc.Problem	"Wrong code (invalid_totp_code)"
//	@Failure		429	{object}	apidoc.Problem	"Too many requests from this IP (code rate_limited)"
//	@Router			/api/v1/auth/totp/disable [post]
func DisableTOTP(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := currentUser(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dto.TOTPDisableRequest](r, maxBody)
		if err != nil {
			return err
		}

		if err := svc.DisableTOTP(r.Context(), u.Principal(), in.Password, in.Code); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}
