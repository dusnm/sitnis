// Package categories lets a household's members manage its categories:
// add their own, rename any, move any between groups, and delete their
// own; and the groups, which are for statistics. The defaults (with a
// taxonomy code) are where automatic categorization files items, so they
// can be renamed but not deleted.
package categories

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
)

// MaxName is the longest category name, in characters.
const MaxName = 60

var (
	// ErrInvalidName means the name is empty or longer than MaxName.
	ErrInvalidName = errors.New("category name must be 1 to 60 characters")
	// ErrInvalidGroupName means a group's name is empty or longer than
	// MaxName.
	ErrInvalidGroupName = errors.New("category group name must be 1 to 60 characters")
)

// Store reads and writes categories; *repositories/categories.Repository
// implements it.
type Store interface {
	List(ctx context.Context, householdID pgtype.UUID) ([]models.Category, error)
	Create(ctx context.Context, householdID pgtype.UUID, name string, groupID pgtype.UUID) (models.Category, error)
	Rename(ctx context.Context, householdID, id pgtype.UUID, name string) error
	Move(ctx context.Context, householdID, id, groupID pgtype.UUID) error
	Delete(ctx context.Context, householdID, id pgtype.UUID) error

	Groups(ctx context.Context, householdID pgtype.UUID) ([]models.CategoryGroup, error)
	CreateGroup(ctx context.Context, householdID pgtype.UUID, name string) (models.CategoryGroup, error)
	RenameGroup(ctx context.Context, householdID, id pgtype.UUID, name string) error
	DeleteGroup(ctx context.Context, householdID, id pgtype.UUID) error
}

// Service manages the acting member's household's categories; every
// member can do everything.
type Service struct {
	store Store
}

// New creates the service.
func New(store Store) *Service {
	return &Service{store: store}
}

// List returns the household's categories with their item counts.
func (s *Service) List(ctx context.Context, sc models.Scope) ([]models.Category, error) {
	return s.store.List(ctx, sc.HouseholdID)
}

// Create adds a category of the household's own, to a group (Ostalo
// when groupID is invalid).
func (s *Service) Create(ctx context.Context, sc models.Scope, name string, groupID pgtype.UUID) (models.Category, error) {
	name, err := clean(name)
	if err != nil {
		return models.Category{}, err
	}

	return s.store.Create(ctx, sc.HouseholdID, name, groupID)
}

// Rename renames one of the household's categories.
func (s *Service) Rename(ctx context.Context, sc models.Scope, id pgtype.UUID, name string) error {
	name, err := clean(name)
	if err != nil {
		return err
	}

	return s.store.Rename(ctx, sc.HouseholdID, id, name)
}

// Move puts one of the household's categories in another of its groups.
func (s *Service) Move(ctx context.Context, sc models.Scope, id, groupID pgtype.UUID) error {
	return s.store.Move(ctx, sc.HouseholdID, id, groupID)
}

// Groups returns the household's category groups.
func (s *Service) Groups(ctx context.Context, sc models.Scope) ([]models.CategoryGroup, error) {
	return s.store.Groups(ctx, sc.HouseholdID)
}

// CreateGroup adds a group of the household's own.
func (s *Service) CreateGroup(ctx context.Context, sc models.Scope, name string) (models.CategoryGroup, error) {
	name, err := clean(name)
	if err != nil {
		return models.CategoryGroup{}, ErrInvalidGroupName
	}

	return s.store.CreateGroup(ctx, sc.HouseholdID, name)
}

// RenameGroup renames one of the household's groups.
func (s *Service) RenameGroup(ctx context.Context, sc models.Scope, id pgtype.UUID, name string) error {
	name, err := clean(name)
	if err != nil {
		return ErrInvalidGroupName
	}

	return s.store.RenameGroup(ctx, sc.HouseholdID, id, name)
}

// DeleteGroup removes one of the household's groups; its categories move
// to Ostalo, which can't be deleted.
func (s *Service) DeleteGroup(ctx context.Context, sc models.Scope, id pgtype.UUID) error {
	return s.store.DeleteGroup(ctx, sc.HouseholdID, id)
}

// Delete removes one of the household's own categories; its items are
// left without one.
func (s *Service) Delete(ctx context.Context, sc models.Scope, id pgtype.UUID) error {
	return s.store.Delete(ctx, sc.HouseholdID, id)
}

// clean trims a name and checks its length.
func clean(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > MaxName {
		return "", ErrInvalidName
	}

	return name, nil
}
