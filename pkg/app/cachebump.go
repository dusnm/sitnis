package app

import (
	"net/http"
	"strings"

	"github.com/dusnm/sienna"

	"sitnis/pkg/cache"
	"sitnis/pkg/identity"
)

// BumpCache tells the cache of heavy reads (pkg/cache) about every write
// through the API: after any request but GET, HEAD and OPTIONS by a
// signed-in member, it bumps their household, whether the request
// succeeded or not (one that failed may have written some). A request
// that moves members between households bumps every household (see
// BumpsAll). Use it after auth.Identify.
func BumpCache(b cache.Bumper) sienna.Middleware {
	return func(next sienna.HandlerFunc) sienna.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) error {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
				return next(w, r)
			}

			// The household before the request: a join or leave changes it.
			sc, ok := identity.Scope(r.Context())

			defer func() {
				switch {
				case BumpsAll(r.URL.Path):
					b.BumpAll()
				case ok:
					b.Bump(sc.HouseholdID)
				}
			}()

			return next(w, r)
		}
	}
}

// BumpsAll reports whether a write to path changes more than the
// caller's household: joining, leaving or removing a member changes two
// (the member's lines in reports, the member count), as do registering
// (with a household invite) and deleting an account.
func BumpsAll(path string) bool {
	rest, ok := strings.CutPrefix(path, apiPrefix)
	if !ok {
		return false
	}

	rest = strings.TrimSuffix(rest, "/")
	switch rest {
	case "/household/join", "/household/leave", "/me/delete", "/auth/register":
		return true
	}

	return strings.HasPrefix(rest, "/household/members/")
}
