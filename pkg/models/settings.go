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

// PhoneTabs are the pages a phone's bottom bar can hold, around Skeniraj
// (always in the middle): Početna, Troškovi, Pretraga, Obaveštenja,
// Statistika, Obaveze, Domaćinstvo, Datoteke and Podešavanja. The ones
// left out are in the top bar's "more" menu.
var PhoneTabs = []string{"home", "expenses", "search", "inbox", "stats", "obligations", "household", "files", "settings"}

// PhoneTabCount is how many a bar holds: two on each side of Skeniraj.
const PhoneTabCount = 4

// DefaultPhoneTabs are the bar until a user picks their own.
var DefaultPhoneTabs = [PhoneTabCount]string{"home", "expenses", "search", "inbox"}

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
	// PhoneTabs are the bottom bar's pages on a phone, left to right, two
	// before Skeniraj and two after. All empty when saving: keep the
	// stored ones (an app from before the choice).
	PhoneTabs [PhoneTabCount]string
	// UpdatedAt is zero for the defaults (never saved).
	UpdatedAt time.Time
}

// DefaultSettings are used until a user saves their own.
func DefaultSettings() Settings {
	return Settings{FontSize: DefaultFontSize, ColorMode: "system", Accent: "teal", Theme: DefaultTheme, PhoneTabs: DefaultPhoneTabs}
}

// ValidColorMode reports whether m is one of ColorModes.
func ValidColorMode(m string) bool { return slices.Contains(ColorModes, m) }

// ValidAccent reports whether a is one of Accents.
func ValidAccent(a string) bool { return slices.Contains(Accents, a) }

// ValidTheme reports whether t is one of Themes.
func ValidTheme(t string) bool { return slices.Contains(Themes, t) }

// ValidPhoneTabs reports whether tabs are PhoneTabCount different pages
// of PhoneTabs.
func ValidPhoneTabs(tabs []string) bool {
	if len(tabs) != PhoneTabCount {
		return false
	}

	for i, t := range tabs {
		if !slices.Contains(PhoneTabs, t) || slices.Contains(tabs[:i], t) {
			return false
		}
	}

	return true
}
