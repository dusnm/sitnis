// Package categories implements the category endpoints.
package categories

import (
	"context"
	"net/http"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtocat "sitnis/pkg/dto/categories"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
)

// Service manages the caller's household's categories;
// *services/categories.Service implements it.
type Service interface {
	List(ctx context.Context, s models.Scope) ([]models.Category, error)
	Create(ctx context.Context, s models.Scope, name string, groupID pgtype.UUID) (models.Category, error)
	Rename(ctx context.Context, s models.Scope, id pgtype.UUID, name string) error
	Move(ctx context.Context, s models.Scope, id, groupID pgtype.UUID) error
	Delete(ctx context.Context, s models.Scope, id pgtype.UUID) error

	Groups(ctx context.Context, s models.Scope) ([]models.CategoryGroup, error)
	CreateGroup(ctx context.Context, s models.Scope, name string) (models.CategoryGroup, error)
	RenameGroup(ctx context.Context, s models.Scope, id pgtype.UUID, name string) error
	DeleteGroup(ctx context.Context, s models.Scope, id pgtype.UUID) error
}

const notFound = "The category was not found."

func scope(r *http.Request) (models.Scope, error) {
	s, ok := identity.Scope(r.Context())
	if !ok {
		return models.Scope{}, sienna.Unauthorized("Sign in as a user to manage categories.")
	}

	return s, nil
}

// pathID reads the {id} path parameter; a malformed one is not found.
func pathID(r *http.Request) (pgtype.UUID, error) {
	id, err := dto.ParseID(r.PathValue("id"))
	if err != nil || !id.Valid {
		return pgtype.UUID{}, sienna.NotFound(notFound)
	}

	return id, nil
}

// List handles GET /api/v1/categories.
//
//	@Summary		List categories
//	@Description	Your household's categories, shared by its members, with how many items each has: the coded ones (code 1-38) in code order, then the household's own by name.
//	@Tags			categories
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=[]dtocat.Category}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/categories [get]
func List(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		list, err := svc.List(r.Context(), sc)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtocat.FromModels(list))
	}
}

// Create handles POST /api/v1/categories.
//
//	@Summary		Add a category
//	@Description	Adds a category of your household's own, to a group (Ostalo when left out); any member may. Names are unique in the household, ignoring case.
//	@Tags			categories
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dtocat.CreateRequest	true	"Category"
//	@Success		201		{object}	apidoc.Envelope{data=dtocat.Category}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		409		{object}	apidoc.Problem	"Name taken (code category_exists)"
//	@Failure		422		{object}	apidoc.Problem	"Invalid name (code validation_error), or no such group (code group_not_found)"
//	@Router			/api/v1/categories [post]
func Create(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtocat.CreateRequest](r, 4<<10)
		if err != nil {
			return err
		}

		groupID, _ := dto.ParseID(in.GroupID)
		c, err := svc.Create(r.Context(), sc, in.Name, groupID)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.Created(w, "", dtocat.FromModel(c))
	}
}

// Update handles PUT /api/v1/categories/{id}.
//
//	@Summary		Rename a category or move it to another group
//	@Description	Renames one of your household's categories, defaults included (a renamed default keeps its code, so automatic categorization still files items into it), and/or moves it to another of your groups.
//	@Tags			categories
//	@Accept			json
//	@Security		BearerAuth
//	@Param			id		path	string					true	"Category ID"	format(uuid)
//	@Param			body	body	dtocat.UpdateRequest	true	"New name, group or both"
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such category"
//	@Failure		409	{object}	apidoc.Problem	"Name taken (code category_exists)"
//	@Failure		422	{object}	apidoc.Problem	"Invalid name or neither given (code validation_error), or no such group (code group_not_found)"
//	@Router			/api/v1/categories/{id} [put]
func Update(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtocat.UpdateRequest](r, 4<<10)
		if err != nil {
			return err
		}

		if groupID, _ := dto.ParseID(in.GroupID); groupID.Valid {
			if err := svc.Move(r.Context(), sc, id, groupID); err != nil {
				return handlererrors.Map(err)
			}
		}

		if in.Name != "" {
			if err := svc.Rename(r.Context(), sc, id, in.Name); err != nil {
				return handlererrors.Map(err)
			}
		}

		return sienna.NoContent(w)
	}
}

// Delete handles DELETE /api/v1/categories/{id}.
//
//	@Summary		Delete a category
//	@Description	Deletes one of your household's own categories; its items are left without a category. Defaults (with a code) can't be deleted.
//	@Tags			categories
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Category ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such category"
//	@Failure		409	{object}	apidoc.Problem	"A default category (code category_default)"
//	@Router			/api/v1/categories/{id} [delete]
func Delete(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := pathID(r)
		if err != nil {
			return err
		}

		if err := svc.Delete(r.Context(), sc, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}
