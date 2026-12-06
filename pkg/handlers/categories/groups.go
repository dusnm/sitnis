package categories

import (
	"net/http"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtocat "sitnis/pkg/dto/categories"
	"sitnis/pkg/handlers/handlererrors"
)

const groupNotFound = "The category group was not found."

// groupID reads the {id} path parameter of a group; a malformed one is
// not found.
func groupID(r *http.Request) (pgtype.UUID, error) {
	id, err := dto.ParseID(r.PathValue("id"))
	if err != nil || !id.Valid {
		return pgtype.UUID{}, sienna.NotFound(groupNotFound)
	}

	return id, nil
}

// Groups handles GET /api/v1/category-groups.
//
//	@Summary		List category groups
//	@Description	Your household's category groups, which statistics sum categories by: the defaults (code 1-12) in code order, then the household's own by name, then Ostalo (code 13). Every category is in one; see its group_id.
//	@Tags			categories
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=[]dtocat.Group}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/category-groups [get]
func Groups(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		list, err := svc.Groups(r.Context(), sc)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtocat.FromGroups(list))
	}
}

// CreateGroup handles POST /api/v1/category-groups.
//
//	@Summary		Add a category group
//	@Description	Adds a group of your household's own; any member may. Names are unique in the household, ignoring case.
//	@Tags			categories
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		dtocat.NameRequest	true	"Group"
//	@Success		201		{object}	apidoc.Envelope{data=dtocat.Group}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		409		{object}	apidoc.Problem	"Name taken (code group_exists)"
//	@Failure		422		{object}	apidoc.Problem	"Invalid name (code validation_error)"
//	@Router			/api/v1/category-groups [post]
func CreateGroup(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtocat.NameRequest](r, 4<<10)
		if err != nil {
			return err
		}

		g, err := svc.CreateGroup(r.Context(), sc, in.Name)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.Created(w, "", dtocat.FromGroup(g))
	}
}

// RenameGroup handles PUT /api/v1/category-groups/{id}.
//
//	@Summary		Rename a category group
//	@Description	Renames one of your household's groups, defaults included.
//	@Tags			categories
//	@Accept			json
//	@Security		BearerAuth
//	@Param			id		path	string				true	"Group ID"	format(uuid)
//	@Param			body	body	dtocat.NameRequest	true	"New name"
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such group"
//	@Failure		409	{object}	apidoc.Problem	"Name taken (code group_exists)"
//	@Failure		422	{object}	apidoc.Problem	"Invalid name (code validation_error)"
//	@Router			/api/v1/category-groups/{id} [put]
func RenameGroup(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := groupID(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtocat.NameRequest](r, 4<<10)
		if err != nil {
			return err
		}

		if err := svc.RenameGroup(r.Context(), sc, id, in.Name); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// DeleteGroup handles DELETE /api/v1/category-groups/{id}.
//
//	@Summary		Delete a category group
//	@Description	Deletes one of your household's groups; its categories move to Ostalo, which can't be deleted.
//	@Tags			categories
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Group ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such group"
//	@Failure		409	{object}	apidoc.Problem	"Ostalo (code group_default)"
//	@Router			/api/v1/category-groups/{id} [delete]
func DeleteGroup(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		sc, err := scope(r)
		if err != nil {
			return err
		}

		id, err := groupID(r)
		if err != nil {
			return err
		}

		if err := svc.DeleteGroup(r.Context(), sc, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}
