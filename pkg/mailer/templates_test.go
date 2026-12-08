package mailer

import (
	"bytes"
	"flag"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"sitnis/pkg/models"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/golden")

const unsubscribeURL = "https://sitnis.example.com/email/unsubscribe/tok_AbC-123"

// sampleTime is 2. 12. 2026. u 14:05 in Belgrade.
var sampleTime = time.Date(2026, 12, 2, 13, 5, 0, 0, time.UTC)

func sampleCommon() Common {
	return Common{
		SiteURL:        "https://sitnis.example.com",
		UnsubscribeURL: unsubscribeURL,
		SettingsURL:    "https://sitnis.example.com/settings#obavestenja",
	}
}

// sample is one email to render: its golden file's name, kind and data.
type sample struct {
	name string
	kind models.EmailKind
	data Data
}

// samples covers every kind and every security and household event.
func samples() []sample {
	c := sampleCommon()
	out := []sample{
		{"verify", models.EmailVerify, &VerifyData{Common: c, URL: "https://sitnis.example.com/verify-email?token=v3r1fy", ValidFor: "48 sati"}},
		{"reset", models.EmailReset, &ResetData{Common: c, URL: "https://sitnis.example.com/reset-password?token=r3s3t", ValidFor: "1 sat"}},
		{"change_confirm", models.EmailChangeConfirm, &ChangeConfirmData{Common: c, URL: "https://sitnis.example.com/confirm-email?token=ch4ng3", NewEmail: "ana.nova@example.com", ValidFor: "48 sati"}},
		{"change_notice", models.EmailChangeNotice, &ChangeNoticeData{Common: c, NewEmail: "ana.nova@example.com", When: sampleTime}},
		{"password_changed", models.EmailPasswordChanged, &PasswordChangedData{Common: c, When: sampleTime, IP: "203.0.113.7"}},
		{"report", models.EmailReport, &ReportData{Common: c, Month: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), MonthName: "novembar 2026.", Total: "45.320,50 RSD", Household: "Petrovići", InboxURL: "https://sitnis.example.com/inbox", Attached: true}},
		{"report-link", models.EmailReport, &ReportData{Common: c, Month: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), MonthName: "novembar 2026.", Total: "3.456,00 RSD", InboxURL: "https://sitnis.example.com/inbox"}},
		{"account_deleted", models.EmailAccountDeleted, &AccountDeletedData{Common: Common{SiteURL: c.SiteURL}, Email: "ana@example.com", When: sampleTime, GivenTo: "Marko"}},
		{"account_deleted-all", models.EmailAccountDeleted, &AccountDeletedData{Common: Common{SiteURL: c.SiteURL}, Email: "ana@example.com", When: sampleTime}},
		{"data_export", models.EmailDataExport, &DataExportData{Common: c, Expires: "15. decembra 2026.", FilesURL: "https://sitnis.example.com/files#podaci"}},
	}
	for _, e := range []SecurityEvent{SecurityNewSignIn, SecurityPasswordChanged, SecurityTOTPEnabled, SecurityTOTPDisabled} {
		out = append(out, sample{"security-" + string(e), models.EmailSecurity, &SecurityData{
			Common: c, Event: e, When: sampleTime, Device: "Firefox 140 na Linux", IP: "203.0.113.7",
			SessionsURL: "https://sitnis.example.com/settings#sesije",
		}})
	}
	for _, e := range []HouseholdEvent{HouseholdMemberJoined, HouseholdRemoved} {
		out = append(out, sample{"household-" + string(e), models.EmailHousehold, &HouseholdData{
			Common: c, Event: e, Household: "Petrovići", Member: "Marko",
			HouseholdURL: "https://sitnis.example.com/household",
		}})
	}

	return out
}

func newTestRenderer(t *testing.T) *Renderer {
	t.Helper()

	r, err := NewRenderer(false)
	if err != nil {
		t.Fatal(err)
	}

	return r
}

func TestRenderEveryKind(t *testing.T) {
	r := newTestRenderer(t)
	seen := map[models.EmailKind]bool{}

	for _, s := range samples() {
		t.Run(s.name, func(t *testing.T) {
			got, err := r.Render(s.kind, s.data)
			if err != nil {
				t.Fatal(err)
			}
			seen[s.kind] = true

			if got.UnsubscribeURL != unsubscribeURL && s.kind != models.EmailAccountDeleted {
				t.Errorf("UnsubscribeURL = %q, want the footer's %q", got.UnsubscribeURL, unsubscribeURL)
			}

			if got.Subject == "" || strings.ContainsAny(got.Subject, "\r\n") || got.Subject != strings.TrimSpace(got.Subject) {
				t.Errorf("subject %q: want one non-empty trimmed line", got.Subject)
			}
			if strings.TrimSpace(got.Text) == "" || strings.TrimSpace(got.HTML) == "" {
				t.Fatal("empty part")
			}

			for part, body := range map[string]string{"text": got.Text, "html": got.HTML} {
				if strings.Contains(body, "<no value>") {
					t.Errorf("%s part has <no value>", part)
				}
				if !strings.Contains(body, unsubscribeURL) && s.kind != models.EmailAccountDeleted {
					t.Errorf("%s part lacks the unsubscribe URL", part)
				}
				if !strings.Contains(body, "Ova poruka je poslata automatski sa sitnis.example.com.") {
					t.Errorf("%s part lacks the footer", part)
				}
			}

			if s.kind != models.EmailAccountDeleted && !strings.Contains(got.Text, "\n"+unsubscribeURL+"\n") {
				t.Error("text part: unsubscribe URL isn't on its own line")
			}
			for line := range strings.SplitSeq(got.Text, "\n") {
				if utf8.RuneCountInString(line) > textWidth && strings.Contains(line, " ") {
					t.Errorf("text line longer than %d: %q", textWidth, line)
				}
			}

			title := regexp.MustCompile(`<title>(.*)</title>`).FindStringSubmatch(got.HTML)
			if title == nil || html.UnescapeString(title[1]) != got.Subject {
				t.Errorf("html <title> %q doesn't match subject %q", title, got.Subject)
			}
			for _, want := range []string{`<html lang="sr-Latn"`, `name="color-scheme"`, `name="supported-color-schemes"`, `role="presentation"`} {
				if !strings.Contains(got.HTML, want) {
					t.Errorf("html lacks %s", want)
				}
			}
			// The one image is the logo, sent inline: nothing loads from the web.
			imgs := regexp.MustCompile(`<img [^>]*src="([^"]*)"`).FindAllStringSubmatch(got.HTML, -1)
			if len(imgs) != 1 || imgs[0][1] != "cid:"+LogoCID || len(InlineFor(got.HTML)) != 1 {
				t.Errorf("images %q, want only the inline logo", imgs)
			}
			// Mail never addresses the recipient: no greeting, no name to
			// decline into the vocative.
			if strings.Contains(got.Text, "Zdravo") || strings.Contains(got.HTML, "Zdravo") {
				t.Error("has a greeting")
			}
			for _, bad := range []string{"<script", "<link", "@import", "ZgotmplZ"} {
				if strings.Contains(got.HTML, bad) {
					t.Errorf("html has %s", bad)
				}
			}
		})
	}

	for _, k := range models.EmailKinds {
		if !seen[k] {
			t.Errorf("no sample rendered for %s", k)
		}
	}
}

func TestRenderTimeInBelgrade(t *testing.T) {
	got, err := newTestRenderer(t).Render(models.EmailChangeNotice, &ChangeNoticeData{Common: sampleCommon(), NewEmail: "a@example.com", When: sampleTime})
	if err != nil {
		t.Fatal(err)
	}

	if want := "2. 12. 2026. u 14:05"; !strings.Contains(got.Text, want) || !strings.Contains(got.HTML, want) {
		t.Errorf("want time %q in both parts", want)
	}
}

func TestRenderEscapesUserData(t *testing.T) {
	member := `<script>alert("x")</script>`
	got, err := newTestRenderer(t).Render(models.EmailHousehold, &HouseholdData{
		Common: sampleCommon(), Event: HouseholdMemberJoined, Household: "<b>Kuća</b>", Member: member,
		HouseholdURL: "https://sitnis.example.com/household",
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, raw := range []string{"<script>", "<b>Kuća</b>"} {
		if strings.Contains(got.HTML, raw) {
			t.Errorf("html part has unescaped %s", raw)
		}
	}
	if !strings.Contains(got.HTML, "&lt;script&gt;") {
		t.Error("html part lacks the escaped name")
	}
	if !strings.Contains(got.Text, member) || !strings.Contains(got.Subject, member) {
		t.Error("text part and subject should keep the name as is")
	}
}

func TestRenderRejectsWrongData(t *testing.T) {
	r := newTestRenderer(t)
	c := sampleCommon()

	cases := map[string]struct {
		kind models.EmailKind
		data Data
	}{
		"wrong type":      {models.EmailVerify, &ResetData{Common: c}},
		"value, not ptr":  {models.EmailVerify, &c},
		"nil":             {models.EmailVerify, nil},
		"nil pointer":     {models.EmailVerify, (*VerifyData)(nil)},
		"unknown kind":    {models.EmailKind("nope"), &VerifyData{Common: c}},
		"security event":  {models.EmailSecurity, &SecurityData{Common: c, Event: "nope"}},
		"household event": {models.EmailHousehold, &HouseholdData{Common: c}},
	}
	for name, tc := range cases {
		if _, err := r.Render(tc.kind, tc.data); err == nil {
			t.Errorf("%s: no error", name)
		}
	}

	_, err := r.Render(models.EmailVerify, &ResetData{Common: c})
	if err == nil || !strings.Contains(err.Error(), "*mailer.VerifyData") || !strings.Contains(err.Error(), "*mailer.ResetData") {
		t.Errorf("error %v should name both types", err)
	}
}

func TestRenderDevReadsFromDisk(t *testing.T) {
	// NewRenderer(true) reads pkg/mailer/templates from the repository root.
	t.Chdir("../..")
	if _, err := NewRenderer(true); err != nil {
		t.Fatal(err)
	}
	t.Chdir("pkg/mailer")

	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("templates")); err != nil {
		t.Fatal(err)
	}
	r, err := newRenderer(os.DirFS(dir), true)
	if err != nil {
		t.Fatal(err)
	}

	data := &VerifyData{Common: sampleCommon(), URL: "https://sitnis.example.com/v", ValidFor: "48 sati"}
	before, err := r.Render(models.EmailVerify, data)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, "verify.txt.tmpl")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src = bytes.Replace(src, []byte("Potvrdite adresu e-pošte{{end}}"), []byte("Izmenjeno na disku{{end}}"), 1)
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}

	after, err := r.Render(models.EmailVerify, data)
	if err != nil {
		t.Fatal(err)
	}
	if before.Subject == after.Subject || after.Subject != "Izmenjeno na disku" {
		t.Errorf("subject %q after editing the template, want the edit", after.Subject)
	}
}

func TestPageStates(t *testing.T) {
	r := newTestRenderer(t)
	data := PageData{
		Email:          `ana<x>@example.com`,
		UnsubscribeURL: "https://sitnis.example.com/email/unsubscribe/tok",
		ResubscribeURL: "https://sitnis.example.com/email/resubscribe/tok",
		SiteURL:        "https://sitnis.example.com",
		SettingsURL:    "https://sitnis.example.com/settings#obavestenja",
	}
	want := map[PageState][]string{
		PageConfirm:      {"Odjava od obaveštenja e-poštom", "Odjavi me", `action="https://sitnis.example.com/email/unsubscribe/tok"`, "ana&lt;x&gt;@example.com"},
		PageUnsubscribed: {"Više nećete dobijati obaveštenja e-poštom", "i dalje stižu", "Ponovo uključi", `action="https://sitnis.example.com/email/resubscribe/tok"`, data.SettingsURL},
		PageResubscribed: {"ponovo uključena"},
		PageNotFound:     {"Link nije važeći"},
	}

	for state, parts := range want {
		data.State = state
		var buf bytes.Buffer
		if err := r.Page(&buf, data); err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		page := buf.String()

		for _, p := range append(parts, "<!DOCTYPE html>", `lang="sr-Latn"`) {
			if !strings.Contains(page, p) {
				t.Errorf("%s page lacks %q", state, p)
			}
		}
		for _, bad := range []string{"<script", "<link", "<no value>", "ana<x>"} {
			if strings.Contains(page, bad) {
				t.Errorf("%s page has %s", state, bad)
			}
		}
		golden(t, "page-"+string(state)+".html", page)
	}

	if err := r.Page(&bytes.Buffer{}, PageData{State: "nope"}); err == nil {
		t.Error("unknown state: no error")
	}
}

func TestGolden(t *testing.T) {
	r := newTestRenderer(t)

	for _, s := range samples() {
		got, err := r.Render(s.kind, s.data)
		if err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		golden(t, s.name+".txt", "Subject: "+got.Subject+"\n\n"+got.Text)
		golden(t, s.name+".html", got.HTML)
	}
}

// golden compares got with testdata/golden/name, or rewrites it with
// -update.
func golden(t *testing.T, name, got string) {
	t.Helper()

	path := filepath.Join("testdata", "golden", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test -run Golden -update)", err)
	}
	if got != string(want) {
		t.Errorf("%s differs from the golden file; review and run go test ./pkg/mailer -run 'Golden|Page' -update", name)
	}
}
