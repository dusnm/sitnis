package auth

import (
	"log/slog"
	"net/http"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/audit"

	dto "sitnis/pkg/dto/auth"
	"sitnis/pkg/handlers/handlererrors"
)

// Register handles POST /api/v1/auth/register: creates an account and
// signs it in.
//
//	@Summary		Register
//	@Description	Registration is by invitation: send the code from a registration link (/register?invite=<code>; POST /api/v1/invites makes one) or typed by hand; spaces around it are ignored. A missing, unknown, used or revoked code creates no account. Creates an account (with default categories) and signs it in. Passwords are 8 to 1024 bytes. The session records the User-Agent header as sent; Sitniš apps send "Sitnis/<version> (<OS> <version>; <device model>)". Sets the sitnis_device cookie (HttpOnly, 400 days): the device ID that interface settings are kept per; apps send X-Device-ID instead.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body		body		dto.RegisterRequest					true	"Account"
//	@Param			X-Device-ID	header		string								false	"An app's own device ID (UUID); browsers use the sitnis_device cookie instead"	format(uuid)
//	@Success		201			{object}	apidoc.Envelope{data=dto.Session}	"Signed in"
//	@Failure		422			{object}	apidoc.Problem						"Invite missing, unknown, used or revoked (code invalid_invite), a disposable-mail address (code disposable_email), or invalid fields"
//	@Failure		409			{object}	apidoc.Problem						"Email already registered"
//	@Failure		429			{object}	apidoc.Problem						"Too many requests from this IP (code rate_limited)"
//	@Router			/api/v1/auth/register [post]
func Register(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		in, err := sienna.DecodeJSON[dto.RegisterRequest](r, maxBody)
		if err != nil {
			return err
		}

		d := deviceOf(r)
		s, err := svc.Register(r.Context(), in.Email, in.DisplayName, in.Password, in.Invite, client(r, d))
		if err != nil {
			return handlererrors.Map(err)
		}

		rememberDevice(w, r, d)
		audit.Add(r.Context(), slog.String("user", s.UserID.String()))

		return sienna.Created(w, "", dto.FromSession(s))
	}
}
