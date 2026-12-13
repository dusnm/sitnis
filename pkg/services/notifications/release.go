package notifications

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
)

// ReleaseURL is the app's page about what changed, which an update's
// notification opens.
const ReleaseURL = "/whats-new"

// AnnounceRelease tells every user that the server now runs version, once
// per release: an inbox entry each, pushed to their devices. It does
// nothing for a build that isn't a release (version "dev", or anything but
// X.Y.Z with an optional leading "v"), on a server's first start, and for
// a release no newer than the last one announced (a restart, a
// rollback). Errors are logged; it never stops the server.
func (s *Service) AnnounceRelease(ctx context.Context, version string) {
	v, ok := releaseVersion(version)
	if !ok {
		return
	}

	users, err := s.store.AnnounceRelease(ctx, v.String(), func(announced string) bool {
		old, ok := releaseVersion(announced)
		return !ok || old.less(v)
	})
	if err != nil {
		s.logger.Error("announcing the release", slog.String("version", v.String()), slog.Any("error", err))
		return
	}

	if len(users) == 0 {
		return
	}

	s.logger.Info("announced the release", slog.String("version", v.String()), slog.Int("users", len(users)))
	msg := ReleaseMessage(v.String())
	for _, u := range users {
		if ctx.Err() != nil {
			return
		}

		if _, err := s.Push(ctx, u, msg); err != nil {
			s.logger.Warn("pushing the release", slog.Any("error", err))
		}
	}
}

// ReleaseMessage is the push about an update to version.
func ReleaseMessage(version string) Message {
	return Message{
		Title: "Sitniš je ažuriran",
		Body:  "Verzija " + version + " je spremna. Pogledajte šta je novo.",
		URL:   ReleaseURL,
		Tag:   "app-updated",
	}
}

// release is a release's version number.
type release [3]int

// releaseVersion parses "1.2.3" or "v1.2.3"; anything else (a
// development build, a pre-release) isn't a release.
func releaseVersion(s string) (release, bool) {
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return release{}, false
	}

	var r release
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p == "" || (len(p) > 1 && p[0] == '0') {
			return release{}, false
		}
		r[i] = n
	}

	return r, true
}

func (r release) less(o release) bool {
	for i := range r {
		if r[i] != o[i] {
			return r[i] < o[i]
		}
	}

	return false
}

func (r release) String() string {
	return strconv.Itoa(r[0]) + "." + strconv.Itoa(r[1]) + "." + strconv.Itoa(r[2])
}
