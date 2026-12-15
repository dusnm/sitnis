// Package settings implements the user's interface settings endpoints.
package settings

import (
	"context"
	"net/http"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	dto "sitnis/pkg/dto/users"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
)

// Service reads and replaces the settings of the session's user on the
// session's device; *services/users.Service implements it.
type Service interface {
	Settings(ctx context.Context, sessionID pgtype.UUID) (models.Settings, error)
	PutSettings(ctx context.Context, sessionID pgtype.UUID, s models.Settings) (models.Settings, error)
}

// sessionID is the request's session: it names the user and the device.
func sessionID(r *http.Request) (pgtype.UUID, error) {
	u, ok := identity.CurrentUser(r.Context())
	if !ok || !u.SessionID.Valid {
		return pgtype.UUID{}, sienna.Unauthorized("Sign in as a user to manage your settings.")
	}

	return u.SessionID, nil
}

// Get handles GET /api/v1/settings.
//
//	@Summary		Get this device's interface settings
//	@Description	Font size, color mode, accent color, theme and whether the menu shows icons only on this device (the one the session was started on; see the sitnis_device cookie): screens differ, so each device has its own. The defaults (16, system, teal, sitnis, false, no updated_at) until the device saves its own.
//	@Tags			settings
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dto.Settings}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/settings [get]
func Get(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := sessionID(r)
		if err != nil {
			return err
		}

		s, err := svc.Settings(r.Context(), id)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dto.FromSettings(s))
	}
}

// Put handles PUT /api/v1/settings.
//
//	@Summary		Replace this device's interface settings
//	@Description	Replaces all interface settings of this device at once; your other devices keep theirs.
//	@Tags			settings
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dto.SettingsRequest	true	"Settings"
//	@Success		200		{object}	apidoc.Envelope{data=dto.Settings}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		422		{object}	apidoc.Problem	"A value out of range (code validation_error)"
//	@Router			/api/v1/settings [put]
func Put(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := sessionID(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dto.SettingsRequest](r, 1<<10)
		if err != nil {
			return err
		}

		s, err := svc.PutSettings(r.Context(), id, in.Model())
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dto.FromSettings(s))
	}
}
