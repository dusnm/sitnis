package auth

import (
	"net/http"

	"github.com/dusnm/sienna"

	dto "sitnis/pkg/dto/auth"
	"sitnis/pkg/handlers/handlererrors"
)

// ChangePassword handles POST /api/v1/auth/password. Other sessions are
// signed out.
//
//	@Summary		Change password
//	@Description	Needs the current password and, when two-factor is on, a code (totp_code); other sessions are signed out.
//	@Tags			auth
//	@Accept			json
//	@Security		BearerAuth
//	@Param			body	body	dto.PasswordRequest	true	"Current and new password"
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in, or wrong current password (invalid_credentials)"
//	@Failure		422	{object}	apidoc.Problem	"Invalid new password, or a missing (totp_required) or wrong (invalid_totp_code) code"
//	@Failure		429	{object}	apidoc.Problem	"Too many requests from this IP (code rate_limited)"
//	@Router			/api/v1/auth/password [post]
func ChangePassword(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := currentUser(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dto.PasswordRequest](r, maxBody)
		if err != nil {
			return err
		}

		if err := svc.ChangePassword(r.Context(), u.Principal(), in.Current, in.New, in.TOTPCode); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}
