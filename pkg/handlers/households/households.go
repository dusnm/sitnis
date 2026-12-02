// Package households implements the household endpoints.
package households

import (
	"context"
	"net/http"
	"time"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtohh "sitnis/pkg/dto/households"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
	svc "sitnis/pkg/services/households"
)

// Service manages the caller's household; *services/households.Service
// implements it.
type Service interface {
	Get(ctx context.Context, s models.Scope) (models.Household, error)
	Rename(ctx context.Context, s models.Scope, name string) (models.Household, error)
	CreateInvite(ctx context.Context, s models.Scope) (svc.Invite, error)
	Join(ctx context.Context, s models.Scope, code string) (models.Household, error)
	Leave(ctx context.Context, s models.Scope) (models.Household, error)
	Remove(ctx context.Context, s models.Scope, memberID pgtype.UUID) error
}

func scope(r *http.Request) (models.Scope, error) {
	s, ok := identity.Scope(r.Context())
	if !ok {
		return models.Scope{}, sienna.Unauthorized("Sign in as a user to manage your household.")
	}

	return s, nil
}

// Get handles GET /api/v1/household.
//
//	@Summary		Get your household
//	@Description	The household you're in, with its members. Every user is in one: a personal household (personal: true) until they join another. Its members share all expenses.
//	@Tags			household
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtohh.Household}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/household [get]
func Get(s Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		h, err := s.Get(r.Context(), sc)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtohh.FromModel(h, sc.UserID))
	}
}

// Put handles PUT /api/v1/household.
//
//	@Summary		Replace your household's details
//	@Description	Replaces the household's editable fields (its name); any member may.
//	@Tags			household
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dtohh.PutRequest	true	"Household"
//	@Success		200		{object}	apidoc.Envelope{data=dtohh.Household}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		422		{object}	apidoc.Problem	"Invalid name (code validation_error)"
//	@Router			/api/v1/household [put]
func Put(s Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtohh.PutRequest](r, 4<<10)
		if err != nil {
			return err
		}

		h, err := s.Rename(r.Context(), sc, in.Name)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtohh.FromModel(h, sc.UserID))
	}
}

// CreateInvite handles POST /api/v1/household/invites.
//
//	@Summary		Create an invite code
//	@Description	A single-use code, valid for 7 days, that lets someone join your household (with their expenses). It is shown only once; any member may create one.
//	@Tags			household
//	@Produce		json
//	@Security		BearerAuth
//	@Success		201	{object}	apidoc.Envelope{data=dtohh.Invite}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/household/invites [post]
func CreateInvite(s Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		inv, err := s.CreateInvite(r.Context(), sc)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.Created(w, "", dtohh.Invite{Code: inv.Code, ExpiresAt: inv.ExpiresAt.Format(time.RFC3339)})
	}
}

// Join handles POST /api/v1/household/join.
//
//	@Summary		Join a household
//	@Description	Joins the household of an invite code. Your expenses move into it, and its members can see and change them (and you theirs); your item categories are matched to the household's. Your personal household is removed.
//	@Tags			household
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dtohh.JoinRequest	true	"Invite code"
//	@Success		200		{object}	apidoc.Envelope{data=dtohh.Household}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		404		{object}	apidoc.Problem	"Unknown, used or expired code"
//	@Failure		409		{object}	apidoc.Problem	"Already a member"
//	@Failure		429		{object}	apidoc.Problem	"Too many attempts"
//	@Router			/api/v1/household/join [post]
func Join(s Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtohh.JoinRequest](r, 4<<10)
		if err != nil {
			return err
		}

		h, err := s.Join(r.Context(), sc, in.Code)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtohh.FromModel(h, sc.UserID))
	}
}

// Leave handles POST /api/v1/household/leave.
//
//	@Summary		Leave your household
//	@Description	Moves you, with the expenses you added, to a new personal household; the others keep theirs. The only member can't leave.
//	@Tags			household
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtohh.Household}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		409	{object}	apidoc.Problem	"You're the only member"
//	@Router			/api/v1/household/leave [post]
func Leave(s Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		h, err := s.Leave(r.Context(), sc)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtohh.FromModel(h, sc.UserID))
	}
}

// RemoveMember handles DELETE /api/v1/household/members/{user_id}.
//
//	@Summary		Remove a member
//	@Description	Moves another member, with the expenses they added, to a new personal household; any member may. To leave yourself, use POST /household/leave.
//	@Tags			household
//	@Security		BearerAuth
//	@Param			user_id	path	string	true	"Member's user ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"Not a member of your household"
//	@Failure		409	{object}	apidoc.Problem	"That's you: leave instead"
//	@Router			/api/v1/household/members/{user_id} [delete]
func RemoveMember(s Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := dto.ParseID(r.PathValue("user_id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The member was not found.")
		}

		if err := s.Remove(r.Context(), sc, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}
