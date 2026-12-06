// Package categories holds the API types for categories.
package categories

import (
	"strings"
	"unicode/utf8"

	"github.com/dusnm/sienna"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
	svc "sitnis/pkg/services/categories"
)

// Category is one of the household's categories.
type Category struct {
	ID   string `json:"id"`
	Name string `json:"name" example:"Mleko, mlečni i mešoviti proizvodi, jaja"`
	// Code is the taxonomy category it stands for (1-25 the government's,
	// 26-38 sitnis's own); absent for the household's own categories.
	// Items categorized automatically land in the category with their code.
	// Categories with a code can be renamed but not deleted.
	Code int `json:"code,omitempty" example:"1"`
	// Items is how many of the household's items are in it.
	Items int `json:"items" example:"12"`
	// GroupID is the category group it counts toward in statistics.
	GroupID string `json:"group_id" format:"uuid"`
} //	@name	Category

// Group is one of the household's category groups, which statistics
// sum categories by.
type Group struct {
	ID   string `json:"id" format:"uuid"`
	Name string `json:"name" example:"Namirnice"`
	// Code is the default group it stands for (1-13); absent for the
	// household's own. 13 is Ostalo, which can't be deleted: categories
	// of a deleted group, and new ones without a group, go there.
	Code int `json:"code,omitempty" example:"1"`
} //	@name	CategoryGroup

// FromGroups converts groups for a response.
func FromGroups(list []models.CategoryGroup) []Group {
	out := make([]Group, 0, len(list))
	for _, g := range list {
		out = append(out, FromGroup(g))
	}

	return out
}

// FromGroup converts a group for a response.
func FromGroup(g models.CategoryGroup) Group {
	return Group{ID: dto.FormatID(g.ID), Name: g.Name, Code: g.Code}
}

// FromModel converts a category for a response.
func FromModel(c models.Category) Category {
	return Category{ID: dto.FormatID(c.ID), Name: c.Name, Code: c.Code, Items: c.Items, GroupID: dto.FormatID(c.GroupID)}
}

// FromModels converts categories for a response.
func FromModels(list []models.Category) []Category {
	out := make([]Category, 0, len(list))
	for _, c := range list {
		out = append(out, FromModel(c))
	}

	return out
}

// NameRequest is the body of POST /api/v1/category-groups and
// PUT /api/v1/category-groups/{id}.
type NameRequest struct {
	Name string `json:"name" validate:"required" example:"Kućni ljubimci"`
} //	@name	CategoryNameRequest

// Validate implements sienna.Validator.
func (r NameRequest) Validate() error {
	var v sienna.ValidationError
	if !validName(r.Name) {
		v.Add("/name", "must be 1 to 60 characters")
	}

	return v.Err()
}

// CreateRequest is the body of POST /api/v1/categories.
type CreateRequest struct {
	Name string `json:"name" validate:"required" example:"Kućni ljubimci"`
	// GroupID is the group it goes in; Ostalo when left out.
	GroupID string `json:"group_id,omitempty" format:"uuid"`
} //	@name	CategoryCreateRequest

// Validate implements sienna.Validator.
func (r CreateRequest) Validate() error {
	var v sienna.ValidationError
	if !validName(r.Name) {
		v.Add("/name", "must be 1 to 60 characters")
	}

	if _, err := dto.ParseID(r.GroupID); err != nil {
		v.Add("/group_id", "must be a UUID")
	}

	return v.Err()
}

// UpdateRequest is the body of PUT /api/v1/categories/{id}: a new name,
// another group, or both.
type UpdateRequest struct {
	Name string `json:"name,omitempty" example:"Kućni ljubimci"`
	// GroupID moves the category to another of the household's groups.
	GroupID string `json:"group_id,omitempty" format:"uuid"`
} //	@name	CategoryUpdateRequest

// Validate implements sienna.Validator.
func (r UpdateRequest) Validate() error {
	var v sienna.ValidationError
	if r.Name == "" && r.GroupID == "" {
		v.Add("", "give a name, a group_id or both")
	}

	if r.Name != "" && !validName(r.Name) {
		v.Add("/name", "must be 1 to 60 characters")
	}

	if _, err := dto.ParseID(r.GroupID); err != nil {
		v.Add("/group_id", "must be a UUID")
	}

	return v.Err()
}

func validName(name string) bool {
	n := utf8.RuneCountInString(strings.Join(strings.Fields(name), " "))
	return n > 0 && n <= svc.MaxName
}
