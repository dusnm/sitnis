// Package dataexports implements the endpoints for copies of a user's
// personal data (GDPR / ZZPL access and portability).
package dataexports

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
	_ "time/tzdata" // Europe/Belgrade without the system's zoneinfo

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtoexports "sitnis/pkg/dto/dataexports"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
)

// Exports is what the handlers need; *services/dataexport.Service
// implements it.
type Exports interface {
	Request(ctx context.Context, userID pgtype.UUID) (models.DataExport, error)
	List(ctx context.Context, userID pgtype.UUID) ([]models.DataExport, error)
	Open(ctx context.Context, userID, id pgtype.UUID) (io.ReadCloser, models.DataExport, error)
}

// belgrade is the time zone the file name's date is in.
var belgrade = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Belgrade")
	if err != nil {
		return time.FixedZone("CET", 3600)
	}

	return loc
}()

func user(r *http.Request) (identity.User, error) {
	u, ok := identity.CurrentUser(r.Context())
	if !ok || !u.ID.Valid {
		return identity.User{}, sienna.Unauthorized("Sign in as a user to export your data.")
	}

	return u, nil
}

// Request handles POST /api/v1/me/exports.
//
//	@Summary		Ask for a copy of your data
//	@Description	Starts compiling your personal data (profile, expenses you own or added for others, sessions, devices, inbox, invites, monthly reports, photo) into a ZIP in the background. When it is ready you get a notification (and an email) and can download it for 7 days. While one is pending, asking again returns it; otherwise you can ask once a day.
//	@Tags			profile
//	@Produce		json
//	@Security		BearerAuth
//	@Success		202	{object}	apidoc.Envelope{data=dtoexports.DataExport}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		429	{object}	apidoc.Problem	"Asked less than a day after the previous request (export_too_soon)"
//	@Router			/api/v1/me/exports [post]
func Request(svc Exports) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		e, err := svc.Request(r.Context(), u.ID)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.Accepted(w, dtoexports.FromModel(e))
	}
}

// List handles GET /api/v1/me/exports.
//
//	@Summary		List your data exports
//	@Description	Your requested copies, newest first. A ready one can be downloaded until expires_at; expired ones are deleted soon after.
//	@Tags			profile
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=[]dtoexports.DataExport}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/me/exports [get]
func List(svc Exports) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		list, err := svc.List(r.Context(), u.ID)
		if err != nil {
			return handlererrors.Map(err)
		}

		out := make([]dtoexports.DataExport, len(list))
		for i, e := range list {
			out[i] = dtoexports.FromModel(e)
		}

		return sienna.OK(w, out)
	}
}

// ZIP handles GET /api/v1/me/exports/{id}/zip.
//
//	@Summary		Download a data export
//	@Description	The copy of your data as a ZIP (an attachment named sitnis-podaci-YYYY-MM-DD.zip, the day it was made). Its README.txt says what each file holds.
//	@Tags			profile
//	@Produce		application/zip
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Export ID"	format(uuid)
//	@Success		200
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such export of yours"
//	@Failure		409	{object}	apidoc.Problem	"Pending, failed or expired (export_not_ready)"
//	@Router			/api/v1/me/exports/{id}/zip [get]
func ZIP(svc Exports) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		id, err := dto.ParseID(r.PathValue("id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The data export was not found.")
		}

		body, e, err := svc.Open(r.Context(), u.ID, id)
		if err != nil {
			return handlererrors.Map(err)
		}
		defer func() { _ = body.Close() }()

		h := w.Header()
		h.Set("Content-Type", "application/zip")
		h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="sitnis-podaci-%s.zip"`, e.ReadyAt.In(belgrade).Format(time.DateOnly)))
		h.Set("Content-Length", strconv.FormatInt(e.Size, 10))
		h.Set("Cache-Control", "private, no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, body)
		}

		return nil
	}
}
