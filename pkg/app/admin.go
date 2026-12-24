package app

import (
	"errors"
	"net/http"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/auth"
)

// ErrAdminOnly refuses a signed-in user who isn't an administrator.
var ErrAdminOnly = errors.New("the user is not an administrator")

// Administrator is a principal that knows whether it administers the
// instance; identity.User implements it.
type Administrator interface {
	IsAdministrator() bool
}

// RequireAdmin lets only administrators through: 401 without a
// signed-in user, 403 with code admin_only for anyone else. Use it after
// auth.Identify; users.is_admin is read with every request, so a revoke
// takes effect at once.
func RequireAdmin() sienna.Middleware {
	return func(next sienna.HandlerFunc) sienna.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			p := auth.Current(r.Context())
			if p == nil {
				return sienna.Unauthorized("Authentication is required.")
			}

			if a, ok := p.(Administrator); !ok || !a.IsAdministrator() {
				return sienna.Wrap(ErrAdminOnly, http.StatusForbidden, "Only the server's administrators may do this.").
					WithCode("admin_only")
			}

			return next(w, r)
		}
	}
}
