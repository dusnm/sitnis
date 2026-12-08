package mailer

import (
	_ "embed"
	"strings"
)

// LogoCID is the Content-ID the layout's <img src="cid:…"> shows.
const LogoCID = "logo@sitnis"

// logoPNG is the app's coin icon (ui/static/favicon.svg) rendered at 96 px
// for a 32 px image, sharp on high-density screens. PNG rather than SVG,
// which mail clients don't show, and rather than JPEG, to keep the round
// coin transparent on both the light and the dark background.
//
//go:embed assets/logo.png
var logoPNG []byte

// InlineFor returns the inline images an HTML body refers to: the logo,
// when the body shows it.
func InlineFor(html string) []Inline {
	if !strings.Contains(html, "cid:"+LogoCID) {
		return nil
	}

	return []Inline{{ContentID: LogoCID, ContentType: "image/png", Data: logoPNG}}
}
