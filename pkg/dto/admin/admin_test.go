package admin

import "testing"

func TestArchiveTag(t *testing.T) {
	for name, want := range map[string]string{
		"daily-2026-12-25T03-30-10":              "daily",
		"pre-upgrade-1.10.0-2026-12-24T22-18-00": "pre-upgrade-1.10.0",
		"by-hand":                                "by-hand",
		"-2026-12-25T03-30-10":                   "-2026-12-25T03-30-10",
	} {
		if got := archiveTag(name); got != want {
			t.Errorf("archiveTag(%q) = %q, want %q", name, got, want)
		}
	}
}
