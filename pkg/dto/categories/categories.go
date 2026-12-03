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
} //	@name	Category

// FromModel converts a category for a response.
func FromModel(c models.Category) Category {
	return Category{ID: dto.FormatID(c.ID), Name: c.Name, Code: c.Code, Items: c.Items}
}

// FromModels converts categories for a response.
func FromModels(list []models.Category) []Category {
	out := make([]Category, 0, len(list))
	for _, c := range list {
		out = append(out, FromModel(c))
	}

	return out
}

// NameRequest is the body of POST /api/v1/categories and
// PUT /api/v1/categories/{id}.
type NameRequest struct {
	Name string `json:"name" validate:"required" example:"Kućni ljubimci"`
} //	@name	CategoryNameRequest

// Validate implements sienna.Validator.
func (r NameRequest) Validate() error {
	var v sienna.ValidationError
	if n := utf8.RuneCountInString(strings.Join(strings.Fields(r.Name), " ")); n == 0 || n > svc.MaxName {
		v.Add("/name", "must be 1 to 60 characters")
	}

	return v.Err()
}
