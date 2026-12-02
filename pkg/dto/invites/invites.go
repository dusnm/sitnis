// Package invites holds the API types for registration invites.
package invites

import (
	"time"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
)

// Invite is one of your registration invites. Its code isn't kept, so
// it only appears in Created.
type Invite struct {
	ID        string `json:"id"`
	Status    string `json:"status" enums:"unused,used,revoked"`
	CreatedAt string `json:"created_at" format:"date-time"`
	// UsedBy is who registered with it (their current display name).
	UsedBy string `json:"used_by,omitempty"`
	UsedAt string `json:"used_at,omitempty" format:"date-time"`
} //	@name	RegistrationInvite

// List is GET /api/v1/invites.
type List struct {
	Invites []Invite `json:"invites"`
	Limit   int      `json:"limit" example:"10"`
	Left    int      `json:"left" example:"7"`
} //	@name	RegistrationInvites

// Created is a new invite with its code, shown only this once.
type Created struct {
	ID   string `json:"id"`
	Code string `json:"code" example:"q3V9kZx0d2Wl7m1sTn4bYA"`
	// Path is the registration link without the origin.
	Path      string `json:"path" example:"/register?invite=q3V9kZx0d2Wl7m1sTn4bYA"`
	CreatedAt string `json:"created_at" format:"date-time"`
	// Left is how many invites you may still issue.
	Left int `json:"left" example:"6"`
} //	@name	RegistrationInviteCreated

// Inviter is GET /api/v1/auth/invites/{code}.
type Inviter struct {
	// InvitedBy is the inviter's display name; empty for invites from
	// the server's administrator.
	InvitedBy string `json:"invited_by" example:"Ana Petrović"`
} //	@name	RegistrationInviter

// FromModel converts an invite.
func FromModel(i models.Invite) Invite {
	out := Invite{ID: dto.FormatID(i.ID), Status: i.Status(), CreatedAt: i.CreatedAt.UTC().Format(time.RFC3339)}
	if !i.UsedAt.IsZero() {
		out.UsedBy = i.UsedByName
		out.UsedAt = i.UsedAt.UTC().Format(time.RFC3339)
	}

	return out
}
