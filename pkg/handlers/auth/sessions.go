package auth

import (
	"net/http"

	"github.com/dusnm/sienna"

	"sitnis/pkg/dto"
	authdto "sitnis/pkg/dto/auth"
	"sitnis/pkg/handlers/handlererrors"
)

// Sessions handles GET /api/v1/auth/sessions: the user's signed-in
// devices.
//
//	@Summary		List sessions
//	@Description	The user's signed-in devices; "current" marks the one making the request. user_agent is the header as sent at login; client and label describe it (app, browser, OS, device) for display.
//	@Tags			sessions
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=[]authdto.SessionInfo}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/auth/sessions [get]
func Sessions(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := currentUser(r)
		if err != nil {
			return err
		}

		list, err := svc.Sessions(r.Context(), u.ID)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, authdto.FromSessions(list, u.SessionID))
	}
}

// RevokeSession handles DELETE /api/v1/auth/sessions/{id}: signs one
// device out.
//
//	@Summary		Revoke a session
//	@Description	Signs one device out; its token stops working immediately (PowerSync accepts it until it expires, at most 15 minutes).
//	@Tags			sessions
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Session ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such session"
//	@Router			/api/v1/auth/sessions/{id} [delete]
func RevokeSession(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := currentUser(r)
		if err != nil {
			return err
		}

		id, err := dto.ParseID(r.PathValue("id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The session was not found.")
		}

		if err := svc.RevokeSession(r.Context(), u.ID, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// RevokeOtherSessions handles DELETE /api/v1/auth/sessions: signs out
// every device except this one.
//
//	@Summary		Revoke all other sessions
//	@Description	Signs out every device except the one making the request.
//	@Tags			sessions
//	@Security		BearerAuth
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/auth/sessions [delete]
func RevokeOtherSessions(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := currentUser(r)
		if err != nil {
			return err
		}

		if _, err := svc.RevokeOtherSessions(r.Context(), u.Principal()); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}
