// Package households holds the API types for households.
package households

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
)

// Household is the caller's household in responses.
type Household struct {
	ID   string `json:"id"`
	Name string `json:"name" example:"Domaćinstvo Petrović"`
	// Personal is true while the caller is its only member.
	Personal bool     `json:"personal"`
	Members  []Member `json:"members"`
} //	@name	Household

// Member is a household member.
type Member struct {
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name" example:"Ana Petrović"`
	JoinedAt    string `json:"joined_at" format:"date-time"`
	// You marks the caller.
	You bool `json:"you"`
	// PhotoVersion changes with each new profile photo; empty without
	// one. The photo is at /api/v1/users/{user_id}/photo.
	PhotoVersion string `json:"photo_version,omitempty"`
} //	@name	HouseholdMember

// FromModel converts a household for the caller.
func FromModel(h models.Household, caller pgtype.UUID) Household {
	out := Household{ID: dto.FormatID(h.ID), Name: h.Name, Personal: h.Personal(), Members: make([]Member, 0, len(h.Members))}
	for _, m := range h.Members {
		out.Members = append(out.Members, Member{
			UserID: dto.FormatID(m.UserID), DisplayName: m.DisplayName,
			JoinedAt: m.JoinedAt.UTC().Format(time.RFC3339), You: m.UserID == caller,
			PhotoVersion: models.PhotoVersion(m.PhotoKey),
		})
	}

	return out
}

// PutRequest is the body of PUT /api/v1/household: the household's
// editable fields, replaced.
type PutRequest struct {
	Name string `json:"name" validate:"required" example:"Domaćinstvo Petrović"`
} //	@name	PutHouseholdRequest

// Validate implements sienna.Validator.
func (r PutRequest) Validate() error {
	var v sienna.ValidationError
	if n := utf8.RuneCountInString(strings.TrimSpace(r.Name)); n == 0 || n > 100 {
		v.Add("/name", "must be 1 to 100 characters")
	}

	return v.Err()
}

// Invite is a new invite code; it is shown only once.
type Invite struct {
	Code      string `json:"code" example:"K7MQ2XWA"`
	ExpiresAt string `json:"expires_at" format:"date-time"`
} //	@name	HouseholdInvite

// JoinRequest is the body of POST /api/v1/household/join.
type JoinRequest struct {
	// Code is the invite code; case, spaces and dashes don't matter.
	Code string `json:"code" validate:"required" example:"K7MQ-2XWA"`
} //	@name	JoinHouseholdRequest

// Validate implements sienna.Validator.
func (r JoinRequest) Validate() error {
	var v sienna.ValidationError
	if strings.TrimSpace(r.Code) == "" || len(r.Code) > 64 {
		v.Add("/code", "is required")
	}

	return v.Err()
}
