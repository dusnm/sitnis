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

// Settings are a user's interface preferences.
type Settings struct {
	// FontSize is the root font size in CSS pixels.
	FontSize  int
	ColorMode string
	Accent    string
	// UpdatedAt is zero for the defaults (never saved).
	UpdatedAt time.Time
}

// DefaultSettings are used until a user saves their own.
func DefaultSettings() Settings {
	return Settings{FontSize: DefaultFontSize, ColorMode: "system", Accent: "teal"}
}

// ValidColorMode reports whether m is one of ColorModes.
func ValidColorMode(m string) bool { return slices.Contains(ColorModes, m) }

// ValidAccent reports whether a is one of Accents.
func ValidAccent(a string) bool { return slices.Contains(Accents, a) }
