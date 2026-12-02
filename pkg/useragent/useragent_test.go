package useragent_test

import (
	"testing"

	"sitnis/pkg/useragent"
)

func TestDescribe(t *testing.T) {
	cases := []struct {
		ua    string
		want  useragent.Info
		label string
	}{
		{
			"Sitnis/1.2.0 (Android 16; Pixel 8)",
			useragent.Info{App: "Sitnis", AppVersion: "1.2.0", OS: "Android", OSVersion: "16", Device: "phone", DeviceModel: "Pixel 8"},
			"Sitniš 1.2.0 on Pixel 8, Android 16",
		},
		{
			"Sitnis/1.0.3 (iOS 18.1; iPhone15,2)",
			useragent.Info{App: "Sitnis", AppVersion: "1.0.3", OS: "iOS", OSVersion: "18.1", Device: "phone", DeviceModel: "iPhone15,2"},
			"Sitniš 1.0.3 on iPhone15,2, iOS 18.1",
		},
		{
			"Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0",
			useragent.Info{Browser: "Firefox", BrowserVersion: "133", OS: "Linux", Device: "computer"},
			"Firefox 133 on Linux",
		},
		{
			"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36",
			useragent.Info{Browser: "Chrome", BrowserVersion: "131", OS: "Android", OSVersion: "10", Device: "phone"},
			"Chrome 131 on Android 10",
		},
		{"", useragent.Info{}, "Unknown device"},
	}

	for _, c := range cases {
		got := useragent.Describe(c.ua)
		if got != c.want {
			t.Errorf("Describe(%q)\n got  %+v\n want %+v", c.ua, got, c.want)
		}

		if l := got.Label(); l != c.label {
			t.Errorf("Label(%q) = %q, want %q", c.ua, l, c.label)
		}
	}
}

func TestCurlAndGarbage(t *testing.T) {
	// Whatever uasurfer makes of these, Describe must not panic and the
	// label must not be empty.
	for _, ua := range []string{"curl/8.11.1", "okhttp/4.12.0", "Sitnis/", "Sitnis/1.0 (", "(((", "Sitnis/1.0 (Android; )"} {
		if useragent.Describe(ua).Label() == "" {
			t.Errorf("empty label for %q", ua)
		}
	}
}
