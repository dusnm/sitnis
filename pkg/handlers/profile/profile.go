// Package profile implements the signed-in user's profile endpoints and
// serves profile photos.
package profile

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtousers "sitnis/pkg/dto/users"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	"sitnis/pkg/services/users"
	"sitnis/pkg/storage"
)

// Service is what the handlers need; *services/users.Service implements
// it.
type Service interface {
	Profile(ctx context.Context, id pgtype.UUID) (users.Profile, error)
	SetDisplayName(ctx context.Context, id pgtype.UUID, name string) (models.User, error)
	SetCurrency(ctx context.Context, id pgtype.UUID, currency string) error
	SetSecondaryCurrency(ctx context.Context, id pgtype.UUID, currency string) error
	SetReportScope(ctx context.Context, id pgtype.UUID, scope models.ReportScope) error
	SetEmailPrefs(ctx context.Context, id pgtype.UUID, change func(models.EmailPrefs) models.EmailPrefs) error
	SetAppPrefs(ctx context.Context, id pgtype.UUID, change func(models.AppPrefs) models.AppPrefs) error
	SetPhoto(ctx context.Context, id pgtype.UUID, upload []byte) (models.User, error)
	DeletePhoto(ctx context.Context, id pgtype.UUID) error
	Photo(ctx context.Context, viewer, userID pgtype.UUID) (io.ReadCloser, storage.Info, string, error)
}

func userID(r *http.Request) (pgtype.UUID, error) {
	s, ok := identity.Scope(r.Context())
	if !ok {
		return pgtype.UUID{}, sienna.Unauthorized("Sign in as a user to manage your profile.")
	}

	return s.UserID, nil
}

func own(w http.ResponseWriter, r *http.Request, svc Service, id pgtype.UUID) error {
	p, err := svc.Profile(r.Context(), id)
	if err != nil {
		return handlererrors.Map(err)
	}

	return sienna.OK(w, dtousers.FromOwn(p.User, p.TOTPEnabled, p.InvitesLeft))
}

// Get handles GET /api/v1/profile.
//
//	@Summary		Get your profile
//	@Description	Your account: email, display name, photo version, whether two-factor is on, and how many registration invites you may still issue.
//	@Tags			profile
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtousers.OwnProfile}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/profile [get]
func Get(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := userID(r)
		if err != nil {
			return err
		}

		return own(w, r, svc, id)
	}
}

// Put handles PUT /api/v1/profile.
//
//	@Summary		Replace your profile's details
//	@Description	Replaces your display name and, when sent, the currency amounts are shown in (RSD, EUR, USD, CHF or GBP), the secondary currency the app can switch them to ("" clears it; not the display currency, code same_currency), whose expenses your monthly report covers, which notification emails you want (email_notifications) and which notifications reach your inbox and devices (app_notifications; only the fields sent change in both). A personal household still named after you follows.
//	@Tags			profile
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dtousers.UpdateRequest	true	"Profile"
//	@Success		200		{object}	apidoc.Envelope{data=dtousers.OwnProfile}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		422		{object}	apidoc.Problem	"Invalid display name (code validation_error)"
//	@Router			/api/v1/profile [put]
func Put(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := userID(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtousers.UpdateRequest](r, 4<<10)
		if err != nil {
			return err
		}

		if _, err := svc.SetDisplayName(r.Context(), id, in.DisplayName); err != nil {
			return handlererrors.Map(err)
		}

		if in.Currency != "" {
			if err := svc.SetCurrency(r.Context(), id, in.Currency); err != nil {
				return handlererrors.Map(err)
			}
		}

		// After the currency: setting it to the secondary one clears that.
		if in.SecondaryCurrency != nil {
			if err := svc.SetSecondaryCurrency(r.Context(), id, *in.SecondaryCurrency); err != nil {
				return handlererrors.Map(err)
			}
		}

		if in.ReportScope != "" {
			if err := svc.SetReportScope(r.Context(), id, models.ReportScope(in.ReportScope)); err != nil {
				return handlererrors.Map(err)
			}
		}

		if in.EmailNotifications != nil {
			if err := svc.SetEmailPrefs(r.Context(), id, in.EmailNotifications.Apply); err != nil {
				return handlererrors.Map(err)
			}
		}

		if in.AppNotifications != nil {
			if err := svc.SetAppPrefs(r.Context(), id, in.AppNotifications.Apply); err != nil {
				return handlererrors.Map(err)
			}
		}

		return own(w, r, svc, id)
	}
}

// PutPhoto handles PUT /api/v1/profile/photo.
//
//	@Summary		Set your profile photo
//	@Description	Send the picture itself as the body: JPEG, PNG, WebP or HEIF (HEIC), at most 15 MiB and 40 megapixels. The type is read from the bytes, not the Content-Type. It is stored as a new 512×512 JPEG of its centered square, upright, without any of the original's metadata.
//	@Tags			profile
//	@Accept			image/jpeg,image/png,image/webp,image/heic,image/heif
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		string	true	"The picture"	format(binary)
//	@Success		200		{object}	apidoc.Envelope{data=dtousers.OwnProfile}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		413		{object}	apidoc.Problem	"Over 15 MiB or 40 megapixels (code photo_too_large)"
//	@Failure		422		{object}	apidoc.Problem	"Not a supported image (code invalid_photo)"
//	@Router			/api/v1/profile/photo [put]
func PutPhoto(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := userID(r)
		if err != nil {
			return err
		}

		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, users.MaxPhotoSize))
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return handlererrors.Map(users.ErrPhotoTooLarge)
		}

		if err != nil {
			return sienna.BadRequest("The photo could not be read.")
		}

		if _, err := svc.SetPhoto(r.Context(), id, body); err != nil {
			return handlererrors.Map(err)
		}

		return own(w, r, svc, id)
	}
}

// DeletePhoto handles DELETE /api/v1/profile/photo.
//
//	@Summary		Remove your profile photo
//	@Tags			profile
//	@Security		BearerAuth
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/profile/photo [delete]
func DeletePhoto(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := userID(r)
		if err != nil {
			return err
		}

		if err := svc.DeletePhoto(r.Context(), id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// Photo handles GET /api/v1/users/{id}/photo.
//
//	@Summary		Get a profile photo
//	@Description	Your own, or a member of your household's: a 512×512 JPEG. The ETag is the photo version (see photo_version); send If-None-Match to get 304 while it is current. Ask for ?v=<photo_version> to let the browser keep that version for good; without it (or with an old version) the response must be revalidated, so a changed photo shows up at once.
//	@Tags			profile
//	@Produce		image/jpeg
//	@Security		BearerAuth
//	@Param			id	path	string	true	"User ID"	format(uuid)
//	@Param			v	query	string	false	"The photo_version asked for"
//	@Success		200
//	@Success		304
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No photo, or not someone in your household"
//	@Router			/api/v1/users/{id}/photo [get]
func Photo(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		viewer, err := userID(r)
		if err != nil {
			return err
		}

		id, err := dto.ParseID(r.PathValue("id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The user was not found.")
		}

		body, info, version, err := svc.Photo(r.Context(), viewer, id)
		if err != nil {
			return handlererrors.Map(err)
		}
		defer func() { _ = body.Close() }()

		h := w.Header()
		etag := `"` + version + `"`
		h.Set("ETag", etag)
		// The URL names the version it wants: the browser may keep it. The
		// bare URL serves whatever version is current, so it's revalidated
		// every time (a 304 while the photo is the same).
		if r.URL.Query().Get("v") == version {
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

		h.Set("Content-Type", "image/jpeg")
		h.Set("Content-Length", strconv.FormatInt(info.Size, 10))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, body)
		}

		return nil
	}
}
