// Package categories holds the API types for categories.
package categories

import (
	"sitnis/pkg/dto"
	"sitnis/pkg/models"
)

// Category is one of the household's categories.
type Category struct {
	ID   string `json:"id"`
	Name string `json:"name" example:"Mleko, mlečni i mešoviti proizvodi, jaja"`
	// Code is the taxonomy category it stands for (1-25 the government's,
	// 26-38 sitnis's own); absent for the household's own categories.
	// Items categorized automatically land in the category with their code.
	Code int `json:"code,omitempty" example:"1"`
} //	@name	Category

// FromModels converts categories for a response.
func FromModels(list []models.Category) []Category {
	out := make([]Category, 0, len(list))
	for _, c := range list {
		out = append(out, Category{ID: dto.FormatID(c.ID), Name: c.Name, Code: c.Code})
	}

	return out
}
