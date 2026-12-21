// Package users holds the API types for user profiles.
package users

import (
	"net/mail"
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
	// EmailNotifications turns notification emails on or off; omitted,
	// or a field of it omitted, it stays as it is.
	EmailNotifications *EmailNotificationsUpdate `json:"email_notifications,omitempty"`
	// AppNotifications turns inbox notifications on or off; omitted, or a
	// field of it omitted, it stays as it is.
	AppNotifications *AppNotificationsUpdate `json:"app_notifications,omitempty"`
}

// EmailNotificationsUpdate changes which notification emails the user
// wants; an omitted field stays as it is.
type EmailNotificationsUpdate struct {
	MonthlyReport *bool `json:"monthly_report,omitempty"`
	Security      *bool `json:"security,omitempty"`
	Household     *bool `json:"household,omitempty"`
} //	@name	EmailNotificationsUpdate

// Apply returns p with the fields set in u changed.
func (u EmailNotificationsUpdate) Apply(p models.EmailPrefs) models.EmailPrefs {
	if u.MonthlyReport != nil {
		p.Reports = *u.MonthlyReport
	}

	if u.Security != nil {
		p.Security = *u.Security
	}

	if u.Household != nil {
		p.Household = *u.Household
	}

	return p
}

// EmailNotifications are the notification emails the user wants. Mail
// the account needs (address verification, password reset, address
// change) is always sent.
type EmailNotifications struct {
	// MonthlyReport: the monthly report, its PDF attached.
	MonthlyReport bool `json:"monthly_report"`
	// Security: a sign-in on a new device, password and two-factor
	// changes.
	Security bool `json:"security"`
	// Household: someone joined your household, or you were removed.
	Household bool `json:"household"`
} //	@name	EmailNotifications

// AppNotificationsUpdate changes which notifications reach the inbox;
// an omitted field stays as it is.
type AppNotificationsUpdate struct {
	MonthlyReport   *bool `json:"monthly_report,omitempty"`
	ExpenseAssigned *bool `json:"expense_assigned,omitempty"`
	ChequeDue       *bool `json:"cheque_due,omitempty"`
} //	@name	AppNotificationsUpdate

// Apply returns p with the fields set in u changed.
func (u AppNotificationsUpdate) Apply(p models.AppPrefs) models.AppPrefs {
	if u.MonthlyReport != nil {
		p.Reports = *u.MonthlyReport
	}

	if u.ExpenseAssigned != nil {
		p.Expenses = *u.ExpenseAssigned
	}

	if u.ChequeDue != nil {
		p.Cheques = *u.ChequeDue
	}

	return p
}

// AppNotifications are the notifications the user wants in the inbox,
// which are also pushed to devices that turned push on. "Your data is
// ready" (data_export) is always sent.
type AppNotifications struct {
	// MonthlyReport: a monthly report is ready.
	MonthlyReport bool `json:"monthly_report"`
	// ExpenseAssigned: another member added an expense for you, or gave
	// you one.
	ExpenseAssigned bool `json:"expense_assigned"`
	// ChequeDue: one of your cheques can be cashed tomorrow.
	ChequeDue bool `json:"cheque_due"`
} //	@name	AppNotifications

// FromAppPrefs converts preferences for an API response.
func FromAppPrefs(p models.AppPrefs) AppNotifications {
	return AppNotifications{MonthlyReport: p.Reports, ExpenseAssigned: p.Expenses, ChequeDue: p.Cheques}
}

// FromEmailPrefs converts preferences for an API response.
func FromEmailPrefs(p models.EmailPrefs) EmailNotifications {
	return EmailNotifications{MonthlyReport: p.Reports, Security: p.Security, Household: p.Household}
}

// ChangeEmailRequest is the body of PUT /api/v1/profile/email: asks to
// change the account's address. A link goes to the new address; the
// address changes when it is opened.
type ChangeEmailRequest struct {
	Email    string `json:"email" validate:"required" example:"ana.nova@example.com"`
	Password string `json:"password" validate:"required"`
} //	@name	ChangeEmailRequest

// Validate implements sienna.Validator.
func (r ChangeEmailRequest) Validate() error {
	var v sienna.ValidationError
	CheckEmail(&v, "/email", r.Email)

	if r.Password == "" {
		v.Add("/password", "is required")
	}

	return v.Err()
}

// MaxEmail is the longest email address, in bytes (RFC 5321).
const MaxEmail = 254

// CheckEmail adds a problem to v when email is not a bare address
// (user@domain, no name or brackets), or is too long.
func CheckEmail(v *sienna.ValidationError, pointer, email string) {
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email || len(email) > MaxEmail {
		v.Add(pointer, "must be an email address")
	}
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
	// Theme is the palette behind the accent.
	Theme string `json:"theme" enums:"sitnis,racun,grafit,ponoc,kontrast" example:"sitnis"`
	// MenuIcons shows the menu on a computer (a column on the left) as
	// icons only, without the labels.
	MenuIcons bool `json:"menu_icons" example:"false"`
	// PhoneTabs are the pages in a phone's bottom bar, left to right: two
	// before Skeniraj, two after. The rest are in the "more" menu.
	PhoneTabs []string `json:"phone_tabs" enums:"home,expenses,search,inbox,stats,obligations,household,files,settings" example:"home,expenses,search,inbox"`
	// UpdatedAt is when they were last saved; absent for the defaults.
	UpdatedAt string `json:"updated_at,omitempty" format:"date-time"`
} //	@name	Settings

// SettingsRequest replaces the user's interface settings.
type SettingsRequest struct {
	FontSize  int    `json:"font_size" minimum:"12" maximum:"22" example:"16"`
	ColorMode string `json:"color_mode" enums:"system,light,dark" example:"system"`
	Accent    string `json:"accent" enums:"orange,olive,green,teal,cyan,blue,purple,pink,red" example:"teal"`
	// Theme is the palette; left out (an app from before themes), sitnis.
	Theme string `json:"theme,omitempty" enums:"sitnis,racun,grafit,ponoc,kontrast" example:"sitnis"`
	// MenuIcons shows the menu on a computer as icons only; left out, false.
	MenuIcons bool `json:"menu_icons" example:"false"`
	// PhoneTabs are four different pages for a phone's bottom bar, left to
	// right; left out (an app from before the choice), the saved ones stay.
	PhoneTabs []string `json:"phone_tabs,omitempty" enums:"home,expenses,search,inbox,stats,obligations,household,files,settings" example:"home,expenses,search,inbox"`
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

	if r.Theme != "" && !models.ValidTheme(r.Theme) {
		v.Add("/theme", "must be one of: "+strings.Join(models.Themes, ", "))
	}

	if r.PhoneTabs != nil && !models.ValidPhoneTabs(r.PhoneTabs) {
		v.Add("/phone_tabs", "must be 4 different pages of: "+strings.Join(models.PhoneTabs, ", "))
	}

	return v.Err()
}

// Model converts the request.
func (r SettingsRequest) Model() models.Settings {
	theme := r.Theme
	if theme == "" {
		theme = models.DefaultTheme
	}

	out := models.Settings{FontSize: r.FontSize, ColorMode: r.ColorMode, Accent: r.Accent, Theme: theme, MenuIcons: r.MenuIcons}
	copy(out.PhoneTabs[:], r.PhoneTabs)

	return out
}

// FromSettings converts settings for an API response.
func FromSettings(s models.Settings) Settings {
	out := Settings{FontSize: s.FontSize, ColorMode: s.ColorMode, Accent: s.Accent, Theme: s.Theme, MenuIcons: s.MenuIcons, PhoneTabs: s.PhoneTabs[:]}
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
	// EmailVerified is true once the address was confirmed by a mailed
	// link. While the server sends email, unverified users can only
	// verify (or change the address).
	EmailVerified bool `json:"email_verified"`
	// EmailNotifications are the notification emails the user wants.
	EmailNotifications EmailNotifications `json:"email_notifications"`
	// AppNotifications are the notifications the user wants in the inbox.
	AppNotifications AppNotifications `json:"app_notifications"`
} //	@name	Profile

// Quota is how many registration invites the user may issue.
type Quota struct {
	Limit int `json:"limit" example:"10"`
	Left  int `json:"left" example:"7"`
} //	@name	InviteQuota

// FromOwn converts the user's own profile.
func FromOwn(u models.User, totp bool, invitesLeft int) OwnProfile {
	return OwnProfile{
		ID:                 dto.FormatID(u.ID),
		Email:              u.Email,
		DisplayName:        u.DisplayName,
		Currency:           u.Currency,
		SecondaryCurrency:  u.SecondaryCurrency,
		ReportScope:        string(u.ReportScope),
		PhotoVersion:       models.PhotoVersion(u.PhotoKey),
		TOTPEnabled:        totp,
		Invites:            Quota{Limit: models.InvitesPerUser, Left: invitesLeft},
		EmailVerified:      u.EmailVerified(),
		EmailNotifications: FromEmailPrefs(u.EmailPrefs),
		AppNotifications:   FromAppPrefs(u.AppPrefs),
	}
}
