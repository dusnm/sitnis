package models

import (
	"slices"
	"time"
)

// Interface settings limits and choices; the database checks the same.
const (
	MinFontSize     = 12
	MaxFontSize     = 22
	DefaultFontSize = 16
)

// ColorModes are the color modes: follow the system, or force one.
var ColorModes = []string{"system", "light", "dark"}

// Accents are the accent colors the UI offers, by name.
var Accents = []string{"orange", "olive", "green", "teal", "cyan", "blue", "purple", "pink", "red"}

// Themes are the palettes behind the accent (background, cards, text),
// each with a light and a dark variant: Sitniš, Račun, Grafit, Ponoć and
// Visok kontrast.
var Themes = []string{"sitnis", "racun", "grafit", "ponoc", "kontrast"}

// DefaultTheme is the original palette.
const DefaultTheme = "sitnis"

// Settings are a user's interface preferences.
type Settings struct {
	// FontSize is the root font size in CSS pixels.
	FontSize  int
	ColorMode string
	Accent    string
	Theme     string
	// MenuIcons narrows the menu on a computer's screen (a column on the
	// left) to icons, without the labels. Phones have the bottom bar.
	MenuIcons bool
	// UpdatedAt is zero for the defaults (never saved).
	UpdatedAt time.Time
}

// DefaultSettings are used until a user saves their own.
func DefaultSettings() Settings {
	return Settings{FontSize: DefaultFontSize, ColorMode: "system", Accent: "teal", Theme: DefaultTheme}
}

// ValidColorMode reports whether m is one of ColorModes.
func ValidColorMode(m string) bool { return slices.Contains(ColorModes, m) }

// ValidAccent reports whether a is one of Accents.
func ValidAccent(a string) bool { return slices.Contains(Accents, a) }

// ValidTheme reports whether t is one of Themes.
func ValidTheme(t string) bool { return slices.Contains(Themes, t) }
