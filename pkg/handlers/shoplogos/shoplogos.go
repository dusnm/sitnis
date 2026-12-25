// Package shoplogos serves the logos of the shops on the price lists.
package shoplogos

import (
	"context"
	"io"
	"net/http"
	"strconv"

	"github.com/dusnm/sienna"

	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/storage"
)

// Service opens a stored logo; *services/shoplogos.Logos implements it.
type Service interface {
	Logo(ctx context.Context, orgID string) (io.ReadCloser, storage.Info, int, error)
}

// Logo handles GET /api/v1/shop-logos/{id}.
//
//	@Summary		Get a shop's logo
//	@Description	The logo of a shop whose price list is on data.gov.rs: a 128×128 PNG, redrawn from the logo on its catalog profile (or its website's icon). Expenses carry the shop's logo ID and version (logo.id, logo.version). Ask for ?v=<version> to let the browser keep that version for good.
//	@Tags			expenses
//	@Produce		image/png
//	@Security		BearerAuth
//	@Param			id	path	string	true	"The shop's catalog organization ID"
//	@Param			v	query	int		false	"The logo version asked for"
//	@Success		200
//	@Success		304
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No logo for that shop (yet) (code no_shop_logo)"
//	@Router			/api/v1/shop-logos/{id} [get]
func Logo(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		body, info, version, err := svc.Logo(r.Context(), r.PathValue("id"))
		if err != nil {
			return handlererrors.Map(err)
		}
		defer func() { _ = body.Close() }()

		v := strconv.Itoa(version)
		h := w.Header()
		etag := `"` + v + `"`
		h.Set("ETag", etag)
		if r.URL.Query().Get("v") == v {
			h.Set("Cache-Control", "private, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "private, no-cache")
		}

		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return nil
		}

		h.Set("Content-Type", "image/png")
		h.Set("Content-Length", strconv.FormatInt(info.Size, 10))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, body)
		}

		return nil
	}
}
