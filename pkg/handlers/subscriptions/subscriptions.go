// Package subscriptions handles /api/v1/subscriptions: recurring payments
// that become an expense every period until they are cancelled.
package subscriptions

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtosubs "sitnis/pkg/dto/subscriptions"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	"sitnis/pkg/services/subscriptions"
	"sitnis/pkg/storage"
)

// Service is what the handlers need; *services/subscriptions.Service
// implements it.
type Service interface {
	List(ctx context.Context, sc models.Scope, owner pgtype.UUID) ([]models.Subscription, error)
	Get(ctx context.Context, sc models.Scope, id pgtype.UUID) (models.Subscription, error)
	Create(ctx context.Context, sc models.Scope, s models.Subscription) (models.Subscription, error)
	Update(ctx context.Context, sc models.Scope, id pgtype.UUID, c subscriptions.Change) (models.Subscription, error)
	Cancel(ctx context.Context, sc models.Scope, id pgtype.UUID) (models.Subscription, error)
	Resume(ctx context.Context, sc models.Scope, id pgtype.UUID, next time.Time) (models.Subscription, error)
	Delete(ctx context.Context, sc models.Scope, id pgtype.UUID) error
	Icon(ctx context.Context, sc models.Scope, id pgtype.UUID) (io.ReadCloser, storage.Info, models.Subscription, error)
}

const notFound = "The subscription was not found."

func scope(r *http.Request) (models.Scope, error) {
	s, ok := identity.Scope(r.Context())
	if !ok {
		return models.Scope{}, sienna.Unauthorized("Sign in as a user to manage subscriptions.")
	}

	return s, nil
}

// request reads the scope and the {id} path parameter; a malformed ID is
// not found.
func request(r *http.Request) (models.Scope, pgtype.UUID, error) {
	sc, err := scope(r)
	if err != nil {
		return sc, pgtype.UUID{}, err
	}

	id, err := dto.ParseID(r.PathValue("id"))
	if err != nil || !id.Valid {
		return sc, pgtype.UUID{}, sienna.NotFound(notFound)
	}

	return sc, id, nil
}

// List handles GET /api/v1/subscriptions.
//
//	@Summary		List subscriptions
//	@Description	The household's subscriptions: the active ones, soonest charge first, then the cancelled ones, the latest cancelled first. With owner_id, only that member's.
//	@Tags			subscriptions
//	@Produce		json
//	@Security		BearerAuth
//	@Param			owner_id	query		string	false	"Only this member's"	format(uuid)
//	@Success		200			{object}	apidoc.Envelope{data=[]dtosubs.Subscription}
//	@Failure		401			{object}	apidoc.Problem	"Not signed in"
//	@Failure		422			{object}	apidoc.Problem	"Invalid owner_id (code validation_error)"
//	@Router			/api/v1/subscriptions [get]
func List(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		owner, err := dtosubs.ParseListQuery(r.URL.Query())
		if err != nil {
			return err
		}

		list, err := svc.List(r.Context(), sc, owner)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtosubs.FromModels(list))
	}
}

// Get handles GET /api/v1/subscriptions/{id}.
//
//	@Summary		Get a subscription
//	@Tags			subscriptions
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Subscription ID"	format(uuid)
//	@Success		200	{object}	apidoc.Envelope{data=dtosubs.Subscription}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such subscription (code subscription_not_found)"
//	@Router			/api/v1/subscriptions/{id} [get]
func Get(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, id, err := request(r)
		if err != nil {
			return err
		}

		s, err := svc.Get(r.Context(), sc, id)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtosubs.FromModel(s))
	}
}

// Create handles POST /api/v1/subscriptions.
//
//	@Summary		Add a subscription
//	@Description	Adds a recurring payment to your household: every week, month, N months (2 to 24) or year, from next_due_on (today or later, in Belgrade), a charge becomes an expense of its owner (you, or the member owner_id names), with one item ("Pretplata 12/2026", "Pretplata 12/2026–02/2027", "Pretplata 2026" or "Pretplata 51. nedelja 2026") in the household's Pretplate category. Charges are made daily at 06:00; one due today is made at once. Charges already paid aren't made. With a website, its icon is fetched in the background: icon_status is pending until it is ready or failed.
//	@Tags			subscriptions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dtosubs.CreateRequest	true	"Subscription"
//	@Success		201		{object}	apidoc.Envelope{data=dtosubs.Subscription}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		422		{object}	apidoc.Problem	"Invalid body (code validation_error), a next charge in the past (code past_date), or an owner who isn't a member (code owner_not_member)"
//	@Router			/api/v1/subscriptions [post]
func Create(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtosubs.CreateRequest](r, 8<<10)
		if err != nil {
			return err
		}

		s, err := svc.Create(r.Context(), sc, in.ToModel())
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.Created(w, "/api/v1/subscriptions/"+s.ID.String(), dtosubs.FromModel(s))
	}
}

// Update handles PATCH /api/v1/subscriptions/{id}.
//
//	@Summary		Change a subscription
//	@Description	Changes an active subscription's name, amount, currency, period, next charge, website or owner; absent fields stay. The expenses already charged stay as they are: a new amount applies from the next charge. A new period or next charge (today or later) makes the schedule count from the next charge; one due today is charged at once. A new website fetches its icon again; "" removes it.
//	@Tags			subscriptions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Subscription ID"	format(uuid)
//	@Param			body	body		dtosubs.UpdateRequest	true	"Changes"
//	@Success		200		{object}	apidoc.Envelope{data=dtosubs.Subscription}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		404		{object}	apidoc.Problem	"No such subscription (code subscription_not_found)"
//	@Failure		409		{object}	apidoc.Problem	"It is cancelled; resume it first (code subscription_cancelled)"
//	@Failure		422		{object}	apidoc.Problem	"Invalid body (code validation_error), a next charge in the past (code past_date), or an owner who isn't a member (code owner_not_member)"
//	@Router			/api/v1/subscriptions/{id} [patch]
func Update(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, id, err := request(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtosubs.UpdateRequest](r, 8<<10)
		if err != nil {
			return err
		}

		s, err := svc.Update(r.Context(), sc, id, in.ToChange())
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtosubs.FromModel(s))
	}
}

// Cancel handles POST /api/v1/subscriptions/{id}/cancel.
//
//	@Summary		Cancel a subscription
//	@Description	Stops charging it. It stays listed (cancelled_at), with the expenses it made, until it is resumed or deleted.
//	@Tags			subscriptions
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Subscription ID"	format(uuid)
//	@Success		200	{object}	apidoc.Envelope{data=dtosubs.Subscription}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such subscription (code subscription_not_found)"
//	@Failure		409	{object}	apidoc.Problem	"Already cancelled (code subscription_cancelled)"
//	@Router			/api/v1/subscriptions/{id}/cancel [post]
func Cancel(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, id, err := request(r)
		if err != nil {
			return err
		}

		s, err := svc.Cancel(r.Context(), sc, id)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtosubs.FromModel(s))
	}
}

// Resume handles POST /api/v1/subscriptions/{id}/resume.
//
//	@Summary		Resume a subscription
//	@Description	Charges a cancelled subscription again, from next_due_on (today or later); the schedule counts from it. One due today is charged at once.
//	@Tags			subscriptions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Subscription ID"	format(uuid)
//	@Param			body	body		dtosubs.ResumeRequest	true	"Next charge"
//	@Success		200		{object}	apidoc.Envelope{data=dtosubs.Subscription}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		404		{object}	apidoc.Problem	"No such subscription (code subscription_not_found)"
//	@Failure		409		{object}	apidoc.Problem	"It isn't cancelled (code subscription_active)"
//	@Failure		422		{object}	apidoc.Problem	"Invalid body (code validation_error), or a date in the past (code past_date)"
//	@Router			/api/v1/subscriptions/{id}/resume [post]
func Resume(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, id, err := request(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtosubs.ResumeRequest](r, 1<<10)
		if err != nil {
			return err
		}

		s, err := svc.Resume(r.Context(), sc, id, in.Day())
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtosubs.FromModel(s))
	}
}

// Delete handles DELETE /api/v1/subscriptions/{id}.
//
//	@Summary		Delete a subscription
//	@Description	Deletes it, active or cancelled, with its icon. The expenses it made stay, no longer linked to it.
//	@Tags			subscriptions
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Subscription ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such subscription (code subscription_not_found)"
//	@Router			/api/v1/subscriptions/{id} [delete]
func Delete(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, id, err := request(r)
		if err != nil {
			return err
		}

		if err := svc.Delete(r.Context(), sc, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// Icon handles GET /api/v1/subscriptions/{id}/icon.
//
//	@Summary		Get a subscription's icon
//	@Description	The service's icon, fetched from its website: a 64×64 PNG. The ETag is icon_version; send If-None-Match to get 304 while it is current. Ask for ?v=<icon_version> to let the browser keep that version for good.
//	@Tags			subscriptions
//	@Produce		image/png
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Subscription ID"	format(uuid)
//	@Param			v	query	string	false	"The icon_version asked for"
//	@Success		200
//	@Success		304
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such subscription (code subscription_not_found), or no icon (yet) (code no_icon)"
//	@Router			/api/v1/subscriptions/{id}/icon [get]
func Icon(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, id, err := request(r)
		if err != nil {
			return err
		}

		body, info, s, err := svc.Icon(r.Context(), sc, id)
		if err != nil {
			return handlererrors.Map(err)
		}
		defer func() { _ = body.Close() }()

		version := dtosubs.IconVersion(s)
		h := w.Header()
		etag := `"` + version + `"`
		h.Set("ETag", etag)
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

		h.Set("Content-Type", "image/png")
		h.Set("Content-Length", strconv.FormatInt(info.Size, 10))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, body)
		}

		return nil
	}
}
