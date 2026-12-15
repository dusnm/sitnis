// Package useragent describes a raw User-Agent header for display: app,
// browser, operating system and device. Sessions store the header as
// sent; this package is only used when showing it.
//
// Browsers are recognised by github.com/LumenResearch/uasurfer. Sitniš's own
// apps identify themselves as
//
//	Sitnis/<version> (<OS> <OS version>; <device model>)
//
// e.g. "Sitnis/1.2.0 (Android 16; Pixel 8)", which uasurfer does not know.
// The desktop app (desktop/) sends a browser's header, so the web pages it
// shows treat its engine right, with "SitnisDesktop/<version>" at the end:
// it is described as the app, on the system the header names.
package useragent

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/LumenResearch/uasurfer"
)

// AppName is the product token Sitniš's apps send.
const AppName = "Sitnis"

// Info is what a User-Agent says. Unknown parts are empty.
type Info struct {
	App            string `json:"app,omitempty"`
	AppVersion     string `json:"app_version,omitempty"`
	Browser        string `json:"browser,omitempty"`
	BrowserVersion string `json:"browser_version,omitempty"`
	OS             string `json:"os,omitempty"`
	OSVersion      string `json:"os_version,omitempty"`
	// Device is the kind of device: computer, phone, tablet, tv, wearable
	// or console.
	Device string `json:"device,omitempty"`
	// DeviceModel is only known for Sitniš's apps, e.g. "Pixel 8".
	DeviceModel string `json:"device_model,omitempty"`
} //	@name	UserAgentInfo

// appRE matches "Sitnis/1.2.0" optionally followed by
// "(Android 16; Pixel 8)".
var appRE = regexp.MustCompile(`^` + AppName + `/([0-9A-Za-z.+-]+)(?:\s*\(([^)]*)\))?`)

// desktopRE matches the desktop app's token, "SitnisDesktop/1.3.1".
var desktopRE = regexp.MustCompile(`\b` + AppName + `Desktop/([0-9A-Za-z.+-]+)`)

// Describe parses a User-Agent header.
func Describe(ua string) Info {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return Info{}
	}

	parsed := uasurfer.Parse(ua)
	info := Info{
		Browser:        name(parsed.Browser.Name.StringTrimPrefix()),
		BrowserVersion: version(parsed.Browser.Version),
		OS:             name(parsed.OS.Name.StringTrimPrefix()),
		OSVersion:      version(parsed.OS.Version),
		Device:         strings.ToLower(name(parsed.DeviceType.StringTrimPrefix())),
	}

	// A version alone says nothing: uasurfer knows Safari only on Apple's
	// systems, and gives a WebKit browser on Linux as an unknown "18".
	if info.Browser == "" {
		info.BrowserVersion = ""
	}

	if m := desktopRE.FindStringSubmatch(ua); m != nil {
		info.App, info.AppVersion = AppName, m[1]
		info.Browser, info.BrowserVersion = "", ""
		info.Device = "computer"
	}

	if m := appRE.FindStringSubmatch(ua); m != nil {
		info.App, info.AppVersion = AppName, m[1]
		info.Browser, info.BrowserVersion = "", ""

		if os, model, ok := strings.Cut(m[2], ";"); ok || m[2] != "" {
			if osName, osVersion := splitOS(strings.TrimSpace(os)); osName != "" {
				info.OS, info.OSVersion = osName, osVersion
			}

			info.DeviceModel = strings.TrimSpace(model)
		}
	}

	if info.Device == "" && info.App != "" && (info.OS == "Android" || info.OS == "iOS") {
		info.Device = "phone"
	}

	return info
}

// Label is a one-line description, e.g. "Sitniš 1.2.0 on Pixel 8,
// Android 16" or "Firefox 133 on Linux"; "Unknown device" when nothing is
// known.
func (i Info) Label() string {
	what := join(i.App, i.AppVersion)
	if what == "Sitnis" || strings.HasPrefix(what, "Sitnis ") {
		what = "Sitniš" + strings.TrimPrefix(what, "Sitnis")
	}

	if what == "" {
		what = join(i.Browser, i.BrowserVersion)
	}

	where := join(i.OS, i.OSVersion)
	if i.DeviceModel != "" {
		where = strings.TrimSuffix(i.DeviceModel+", "+where, ", ")
	}

	switch {
	case what != "" && where != "":
		return what + " on " + where
	case what != "":
		return what
	case where != "":
		return where
	}

	return "Unknown device"
}

// splitOS splits "Android 16" or "iOS 18.1" into name and version.
func splitOS(s string) (string, string) {
	if s == "" {
		return "", ""
	}

	i := strings.LastIndexByte(s, ' ')
	if i < 0 || !strings.ContainsAny(s[i+1:i+2], "0123456789") {
		return s, ""
	}

	return s[:i], s[i+1:]
}

func name(s string) string {
	if s == "Unknown" {
		return ""
	}

	return s
}

func version(v uasurfer.Version) string {
	switch {
	case v.Major == 0 && v.Minor == 0 && v.Patch == 0:
		return ""
	case v.Patch != 0:
		return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	case v.Minor != 0:
		return fmt.Sprintf("%d.%d", v.Major, v.Minor)
	}

	return fmt.Sprint(v.Major)
}

func join(a, b string) string {
	return strings.TrimSpace(a + " " + b)
}
