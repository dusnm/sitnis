package profile

import (
	"context"
	"net/http"

	"github.com/dusnm/sienna"

	dtousers "sitnis/pkg/dto/users"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	authsvc "sitnis/pkg/services/auth"
)

// EmailChanger asks for address changes; *services/auth.Service
// implements it.
type EmailChanger interface {
	RequestEmailChange(ctx context.Context, p authsvc.Principal, newEmail, password string) error
}

// ChangeEmail handles PUT /api/v1/profile/email.
//
//	@Summary		Change your email address
//	@Description	Needs your password. A confirmation link (valid for 24 hours) goes to the new address and a notice to the current one; the address changes only when the link is opened (POST /api/v1/auth/email/confirm). Works while your address is unverified, to fix a mistyped one. Addresses at disposable-mail services are refused.
//	@Tags			profile
//	@Accept			json
//	@Security		BearerAuth
//	@Param			body	body	dtousers.ChangeEmailRequest	true	"New address and your password"
//	@Success		202		"Link sent to the new address"
//	@Failure		401		{object}	apidoc.Problem	"Not signed in, or wrong password (invalid_credentials)"
//	@Failure		409		{object}	apidoc.Problem	"Another account has the address (email_taken), or the server sends no email (email_disabled)"
//	@Failure		422		{object}	apidoc.Problem	"A disposable-mail address (disposable_email), your current address (same_email), or invalid fields (validation_error)"
//	@Failure		429		{object}	apidoc.Problem	"Too many requests from this IP (code rate_limited)"
//	@Router			/api/v1/profile/email [put]
func ChangeEmail(svc EmailChanger) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, ok := identity.CurrentUser(r.Context())
		if !ok {
			return sienna.Unauthorized("Sign in as a user to change your email address.")
		}

		in, err := sienna.DecodeJSON[dtousers.ChangeEmailRequest](r, 4<<10)
		if err != nil {
			return err
		}

		if err := svc.RequestEmailChange(r.Context(), u.Principal(), in.Email, in.Password); err != nil {
			return handlererrors.Map(err)
		}

		w.WriteHeader(http.StatusAccepted)

		return nil
	}
}
