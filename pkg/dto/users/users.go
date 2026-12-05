// Package users holds the API types for user profiles.
package users

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dusnm/sienna"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
)

// MaxDisplayName is the longest display name, in characters.
const MaxDisplayName = 100

// UpdateRequest replaces a user's profile details.
type UpdateRequest struct {
	DisplayName string `json:"display_name"`
	// Currency is what amounts are shown in (RSD, EUR, USD, CHF or GBP); omitted,
	// it stays as it is.
	Currency string `json:"currency,omitempty" enums:"RSD,EUR,USD,CHF,GBP" example:"RSD"`
	// SecondaryCurrency is a second currency the app can switch every
	// amount to (one of the same five, not Currency); "" clears it, and
	// omitted, it stays as it is.
	SecondaryCurrency *string `json:"secondary_currency,omitempty" enums:"RSD,EUR,USD,CHF,GBP" example:"EUR"`
	// ReportScope is whose expenses the monthly report covers: the
	// household's or only your own; omitted, it stays as it is.
	ReportScope string `json:"report_scope,omitempty" enums:"household,own" example:"household"`
}

// Validate implements sienna.Validator.
func (r UpdateRequest) Validate() error {
	var v sienna.ValidationError
	CheckDisplayName(&v, "/display_name", r.DisplayName)

	if c := r.SecondaryCurrency; c != nil && *c != "" && !models.ValidReportCurrency(*c) {
		v.Add("/secondary_currency", "must be empty or one of: "+strings.Join(models.ReportCurrencies, ", "))
	}

	if r.ReportScope != "" && !models.ValidReportScope(r.ReportScope) {
		v.Add("/report_scope", "must be one of: household, own")
	}

	if r.Currency != "" && !models.ValidReportCurrency(r.Currency) {
		v.Add("/currency", "must be one of: "+strings.Join(models.ReportCurrencies, ", "))
	}

	return v.Err()
}

// CheckDisplayName adds a problem to v when name is blank or too long.
// The name is stored as given, not trimmed.
func CheckDisplayName(v *sienna.ValidationError, pointer, name string) {
	switch {
	case strings.TrimSpace(name) == "":
		v.Add(pointer, "is required")
	case utf8.RuneCountInString(strings.TrimSpace(name)) > MaxDisplayName:
		v.Add(pointer, "must be at most 100 characters")
	}
}

// Settings are the user's interface settings, in GET and PUT
// /api/v1/settings.
type Settings struct {
	// FontSize is the root font size in CSS pixels, 12–22.
	FontSize int `json:"font_size" minimum:"12" maximum:"22" example:"16"`
	// ColorMode follows the system, or forces light or dark.
	ColorMode string `json:"color_mode" enums:"system,light,dark" example:"system"`
	// Accent is the theme color.
	Accent string `json:"accent" enums:"orange,olive,green,teal,cyan,blue,purple,pink,red" example:"teal"`
	// UpdatedAt is when they were last saved; absent for the defaults.
	UpdatedAt string `json:"updated_at,omitempty" format:"date-time"`
} //	@name	Settings

// SettingsRequest replaces the user's interface settings.
type SettingsRequest struct {
	FontSize  int    `json:"font_size" minimum:"12" maximum:"22" example:"16"`
	ColorMode string `json:"color_mode" enums:"system,light,dark" example:"system"`
	Accent    string `json:"accent" enums:"orange,olive,green,teal,cyan,blue,purple,pink,red" example:"teal"`
} //	@name	SettingsRequest

// Validate implements sienna.Validator.
func (r SettingsRequest) Validate() error {
	var v sienna.ValidationError
	if r.FontSize < models.MinFontSize || r.FontSize > models.MaxFontSize {
		v.Add("/font_size", "must be between 12 and 22")
	}

	if !models.ValidColorMode(r.ColorMode) {
		v.Add("/color_mode", "must be one of: system, light, dark")
	}

	if !models.ValidAccent(r.Accent) {
		v.Add("/accent", "must be one of: "+strings.Join(models.Accents, ", "))
	}

	return v.Err()
}

// Model converts the request.
func (r SettingsRequest) Model() models.Settings {
	return models.Settings{FontSize: r.FontSize, ColorMode: r.ColorMode, Accent: r.Accent}
}

// FromSettings converts settings for an API response.
func FromSettings(s models.Settings) Settings {
	out := Settings{FontSize: s.FontSize, ColorMode: s.ColorMode, Accent: s.Accent}
	if !s.UpdatedAt.IsZero() {
		out.UpdatedAt = s.UpdatedAt.UTC().Format(time.RFC3339)
	}

	return out
}

// OwnProfile is the signed-in user's account, in GET and PUT
// /api/v1/profile.
type OwnProfile struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	// Currency is what amounts are shown in; others are converted at the
	// NBS middle rate.
	Currency string `json:"currency" example:"RSD"`
	// SecondaryCurrency is the currency the app can switch amounts to;
	// absent for none.
	SecondaryCurrency string `json:"secondary_currency,omitempty" example:"EUR"`
	// ReportScope is whose expenses the monthly report covers.
	ReportScope string `json:"report_scope" enums:"household,own" example:"household"`
	// PhotoVersion changes with each new photo; empty without one. The
	// photo is at /api/v1/users/{id}/photo.
	PhotoVersion string `json:"photo_version,omitempty"`
	TOTPEnabled  bool   `json:"totp_enabled"`
	Invites      Quota  `json:"invites"`
} //	@name	Profile

// Quota is how many registration invites the user may issue.
type Quota struct {
	Limit int `json:"limit" example:"10"`
	Left  int `json:"left" example:"7"`
} //	@name	InviteQuota

// FromOwn converts the user's own profile.
func FromOwn(u models.User, totp bool, invitesLeft int) OwnProfile {
	return OwnProfile{
		ID:                dto.FormatID(u.ID),
		Email:             u.Email,
		DisplayName:       u.DisplayName,
		Currency:          u.Currency,
		SecondaryCurrency: u.SecondaryCurrency,
		ReportScope:       string(u.ReportScope),
		PhotoVersion:      models.PhotoVersion(u.PhotoKey),
		TOTPEnabled:       totp,
		Invites:           Quota{Limit: models.InvitesPerUser, Left: invitesLeft},
	}
}
