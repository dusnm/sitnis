// Package invites implements the registration invite endpoints.
package invites

import (
	"context"
	"net/http"
	"time"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtoinv "sitnis/pkg/dto/invites"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	invitesvc "sitnis/pkg/services/invites"
)

// Service is what the handlers need; *services/invites.Service implements
// it.
type Service interface {
	Create(ctx context.Context, userID pgtype.UUID) (string, models.Invite, error)
	List(ctx context.Context, userID pgtype.UUID) ([]models.Invite, int, error)
	Revoke(ctx context.Context, userID, id pgtype.UUID) error
	Inviter(ctx context.Context, code string) (string, error)
}

func userID(r *http.Request) (pgtype.UUID, error) {
	s, ok := identity.Scope(r.Context())
	if !ok {
		return pgtype.UUID{}, sienna.Unauthorized("Sign in as a user to manage invites.")
	}

	return s.UserID, nil
}

// List handles GET /api/v1/invites.
//
//	@Summary		List your registration invites
//	@Description	Invites you issued, newest first, and how many you may still issue (10 in all; one revoked before use comes back).
//	@Tags			invites
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtoinv.List}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/invites [get]
func List(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := userID(r)
		if err != nil {
			return err
		}

		list, left, err := svc.List(r.Context(), id)
		if err != nil {
			return handlererrors.Map(err)
		}

		out := dtoinv.List{Invites: make([]dtoinv.Invite, 0, len(list)), Limit: models.InvitesPerUser, Left: left}
		for _, i := range list {
			out.Invites = append(out.Invites, dtoinv.FromModel(i))
		}

		return sienna.OK(w, out)
	}
}

// Create handles POST /api/v1/invites.
//
//	@Summary		Issue a registration invite
//	@Description	A link that lets one person create an account. The code is shown only now; only its hash is kept. Each user may issue 10.
//	@Tags			invites
//	@Produce		json
//	@Security		BearerAuth
//	@Success		201	{object}	apidoc.Envelope{data=dtoinv.Created}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		409	{object}	apidoc.Problem	"No invites left (code invites_exhausted)"
//	@Router			/api/v1/invites [post]
func Create(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := userID(r)
		if err != nil {
			return err
		}

		code, inv, err := svc.Create(r.Context(), id)
		if err != nil {
			return handlererrors.Map(err)
		}

		_, left, err := svc.List(r.Context(), id)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.Created(w, "", dtoinv.Created{
			ID: dto.FormatID(inv.ID), Code: code, Path: invitesvc.Path(code),
			CreatedAt: inv.CreatedAt.UTC().Format(time.RFC3339), Left: left,
		})
	}
}

// Revoke handles DELETE /api/v1/invites/{id}.
//
//	@Summary		Revoke a registration invite
//	@Description	Revokes one of your unused invites; its link stops working and you may issue another.
//	@Tags			invites
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Invite ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"Not one of your invites"
//	@Failure		409	{object}	apidoc.Problem	"Already used (code invite_used)"
//	@Router			/api/v1/invites/{id} [delete]
func Revoke(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		uid, err := userID(r)
		if err != nil {
			return err
		}

		id, err := dto.ParseID(r.PathValue("id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The invite was not found.")
		}

		if err := svc.Revoke(r.Context(), uid, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// Inviter handles GET /api/v1/auth/invites/{code}, for the registration
// page.
//
//	@Summary		Check a registration invite
//	@Description	Whether an invite code can be used, and who sent it. No sign-in needed; rate-limited.
//	@Tags			invites
//	@Produce		json
//	@Param			code	path		string	true	"Invite code"
//	@Success		200		{object}	apidoc.Envelope{data=dtoinv.Inviter}
//	@Failure		404		{object}	apidoc.Problem	"Unknown, used or revoked (code invalid_invite)"
//	@Failure		429		{object}	apidoc.Problem	"Too many requests (code rate_limited)"
//	@Router			/api/v1/auth/invites/{code} [get]
func Inviter(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		code := r.PathValue("code")
		if len(code) > 100 {
			return handlererrors.Map(invitesvc.ErrNotFound)
		}

		name, err := svc.Inviter(r.Context(), code)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoinv.Inviter{InvitedBy: name})
	}
}
