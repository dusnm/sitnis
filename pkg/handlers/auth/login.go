package auth

import (
	"log/slog"
	"net/http"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/audit"

	dto "sitnis/pkg/dto/auth"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
)

// Login handles POST /api/v1/auth/login, the password step. Without TOTP
// it answers 200 with a session token. With TOTP it answers 202 with
// totp_required and a pending token for LoginTOTP.
//
//	@Summary		Log in
//	@Description	The password step. Without TOTP: 200 with a session token. With TOTP: 202 with totp_required=true and a pending token (5 minutes) that only POST /api/v1/auth/login/totp accepts. It is opaque ("<session ID>.<secret>"), not a JWT, so PowerSync cannot accept it; the session stays unverified and authorizes nothing until the TOTP step. The session records the User-Agent header as sent. 5 failed attempts per email lock logins for 15 minutes (429). Sets the sitnis_device cookie (HttpOnly, 400 days): the device ID that interface settings are kept per; apps send X-Device-ID instead.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body		body		dto.LoginRequest					true	"Credentials"
//	@Param			X-Device-ID	header		string								false	"An app's own device ID (UUID); browsers use the sitnis_device cookie instead"	format(uuid)
//	@Success		200			{object}	apidoc.Envelope{data=dto.Session}	"Signed in"
//	@Success		202			{object}	apidoc.Envelope{data=dto.Session}	"Password accepted; send a TOTP code with the pending token"
//	@Failure		401			{object}	apidoc.Problem						"Wrong email or password (invalid_credentials)"
//	@Failure		422			{object}	apidoc.Problem						"Invalid fields (code validation_error)"
//	@Failure		429			{object}	apidoc.Problem						"Too many attempts (code rate_limited)"
//	@Router			/api/v1/auth/login [post]
func Login(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		in, err := sienna.DecodeJSON[dto.LoginRequest](r, maxBody)
		if err != nil {
			return err
		}

		d := deviceOf(r)
		s, err := svc.Login(r.Context(), in.Email, in.Password, client(r, d))
		if err != nil {
			return handlererrors.Map(err)
		}

		rememberDevice(w, r, d)
		// No one is signed in yet, so the audit event names them here.
		audit.Add(r.Context(), slog.String("user", s.UserID.String()))

		if s.TOTPRequired {
			audit.Add(r.Context(), slog.Bool("totp_required", true))
			return sienna.Accepted(w, dto.FromSession(s))
		}

		return sienna.OK(w, dto.FromSession(s))
	}
}

// LoginTOTP handles POST /api/v1/auth/login/totp, the second login step:
// the pending token from Login as a bearer token, and a code.
//
//	@Summary		Log in: TOTP step
//	@Description	Send the pending token from the password step as "Authorization: Bearer" and a code from the authenticator app. A correct code verifies the session and returns a session token. Codes cannot be reused. After 5 wrong codes in 15 minutes the pending session is ended (429); start again with the password step.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.TOTPLoginRequest				true	"Code"
//	@Success		200		{object}	apidoc.Envelope{data=dto.Session}	"Signed in"
//	@Failure		401		{object}	apidoc.Problem						"Wrong code (invalid_credentials), or pending token invalid or expired (invalid_token)"
//	@Failure		429		{object}	apidoc.Problem						"Too many wrong codes (code rate_limited)"
//	@Router			/api/v1/auth/login/totp [post]
func LoginTOTP(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		tok, err := identity.BearerToken(r)
		if err != nil {
			return sienna.Unauthorized("Send the pending token from the password step as a bearer token.")
		}

		in, err := sienna.DecodeJSON[dto.TOTPLoginRequest](r, maxBody)
		if err != nil {
			return err
		}

		s, err := svc.VerifyTOTP(r.Context(), tok, in.Code, sienna.ClientIP(r.Context()))
		if err != nil {
			return handlererrors.Map(err)
		}

		audit.Add(r.Context(), slog.String("user", s.UserID.String()))

		return sienna.OK(w, dto.FromSession(s))
	}
}

// Refresh handles POST /api/v1/auth/refresh: exchanges the session's
// current token, sent as "Authorization: Bearer", for a new one. The token
// may have expired; the session must not have.
//
//	@Summary		Refresh the session token
//	@Description	Send the session's current token, even if it has expired, as a bearer token; returns a new one and extends the session by 30 days. A token that was already replaced is rejected, as is a revoked or expired session.
//	@Tags			auth
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dto.Session}	"New token"
//	@Failure		401	{object}	apidoc.Problem						"Session ended (code invalid_token)"
//	@Failure		429	{object}	apidoc.Problem						"Too many requests from this IP (code rate_limited)"
//	@Router			/api/v1/auth/refresh [post]
func Refresh(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		tok, err := identity.BearerToken(r)
		if err != nil {
			return sienna.Unauthorized("Send the session token as a bearer token.")
		}

		s, err := svc.Refresh(r.Context(), tok, sienna.ClientIP(r.Context()))
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dto.FromSession(s))
	}
}

// Logout handles POST /api/v1/auth/logout: ends the current session.
//
//	@Summary		Log out
//	@Description	Ends the current session; its token stops working immediately.
//	@Tags			auth
//	@Security		BearerAuth
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/auth/logout [post]
func Logout(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := currentUser(r)
		if err != nil {
			return err
		}

		if err := svc.Logout(r.Context(), u.Principal()); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}
