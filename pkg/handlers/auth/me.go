// Package auth implements the authentication endpoints.
package auth

import (
	"net/http"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"

	dto "sitnis/pkg/dto/auth"
)

// Me returns the authenticated principal.
//
//	@Summary	Current principal
//	@Tags		auth
//	@Produce	json
//	@Security	BearerAuth
//	@Success	200	{object}	apidoc.Envelope{data=dto.Me}
//	@Failure	401	{object}	apidoc.Problem	"Not signed in"
//	@Router		/api/v1/me [get]
func Me() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		p := auth.Current(r.Context())
		if p == nil {
			return sienna.Unauthorized("Authentication is required.")
		}

		return sienna.OK(w, dto.Me{ID: p.PrincipalID()})
	}
}
