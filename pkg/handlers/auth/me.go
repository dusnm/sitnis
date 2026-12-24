// Package auth implements the authentication endpoints.
package auth

import (
	"net/http"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"

	dto "sitnis/pkg/dto/auth"
)

// EmailVerifier is a principal that knows whether its address is
// verified; identity.User implements it.
type EmailVerifier interface {
	IsEmailVerified() bool
}

// Administrator is a principal that knows whether it administers the
// instance; identity.User implements it.
type Administrator interface {
	IsAdministrator() bool
}

// Me returns the authenticated principal, with whether its address is
// verified and whether the server requires that (it sends email). A nil
// svc means a server without email.
//
//	@Summary		Current principal
//	@Description	email_verified is whether the address is confirmed; email_required is whether the server sends email, in which case an unverified user may only verify it (other requests answer 403 email_unverified). is_admin is whether the user administers the instance.
//	@Tags			auth
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dto.Me}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/me [get]
func Me(svc EmailService) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		p := auth.Current(r.Context())
		if p == nil {
			return sienna.Unauthorized("Authentication is required.")
		}

		out := dto.Me{ID: p.PrincipalID(), EmailRequired: svc != nil && svc.EmailEnabled()}
		if v, ok := p.(EmailVerifier); ok {
			out.EmailVerified = v.IsEmailVerified()
		}

		if a, ok := p.(Administrator); ok {
			out.IsAdmin = a.IsAdministrator()
		}

		return sienna.OK(w, out)
	}
}
