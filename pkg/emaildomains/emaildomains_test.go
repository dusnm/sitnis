package emaildomains

import "testing"

// TestBundledDisposable checks well-known disposable services, with
// subdomains, case and a trailing dot.
func TestBundledDisposable(t *testing.T) {
	c := New(nil, nil)
	for _, email := range []string{
		"a@mailinator.com",
		"a@sub.mailinator.com",
		"a@x.y.mailinator.com",
		"A@MAILINATOR.COM.",
		" a@mailinator.com ",
		"a@guerrillamail.com",
		"a@yopmail.com",
		`"odd@quoted"@yopmail.com`,
	} {
		if !c.Disposable(email) {
			t.Errorf("Disposable(%q) = false, want true", email)
		}
	}
}

// TestBundledNotDisposable checks real providers, the bundled allowlist
// and malformed input.
func TestBundledNotDisposable(t *testing.T) {
	c := New(nil, nil)
	for _, email := range []string{
		"a@gmail.com",
		"a@outlook.com",
		"a@example.rs",
		"a@fastmail.com", // bundled allowlist
		"a@mail.fastmail.com",
		"mailinator.com", // no '@'
		"",
		"a@",
		"a@com",
		"a@šđčćž.rs",
	} {
		if c.Disposable(email) {
			t.Errorf("Disposable(%q) = true, want false", email)
		}
	}
}

// TestIDN checks that an internationalized domain is matched in its
// punycode form.
func TestIDN(t *testing.T) {
	c := New([]string{"xn--4dall33a.rs"}, nil) // šđčć.rs
	if !c.Disposable("a@ŠĐČĆ.rs") {
		t.Error("Unicode domain not matched against its punycode form")
	}
	c = New([]string{"šđčć.rs"}, nil)
	if !c.Disposable("a@xn--4dall33a.rs") {
		t.Error("operator's Unicode domain not normalized to punycode")
	}
}

// TestOperatorOverrides checks APP_EMAIL_BLOCKED_DOMAINS and
// APP_EMAIL_ALLOWED_DOMAINS.
func TestOperatorOverrides(t *testing.T) {
	c := New([]string{"spam.example", "both.example", ""}, []string{"mailinator.com", "both.example"})
	cases := map[string]bool{
		"a@spam.example":         true,  // operator blocked
		"a@mx.spam.example":      true,  // covers subdomains
		"a@mailinator.com":       false, // operator allowed exempts bundled
		"a@sub.mailinator.com":   false,
		"a@both.example":         false, // allowed wins over blocked
		"a@yopmail.com":          true,  // bundled still applies
		"a@notspam.example":      false,
		"a@spam.example.example": false,
	}
	for email, want := range cases {
		if got := c.Disposable(email); got != want {
			t.Errorf("Disposable(%q) = %v, want %v", email, got, want)
		}
	}
}

// TestBundledSize guards against a truncated or empty vendored list.
func TestBundledSize(t *testing.T) {
	b := loadBundled()
	if n := len(b.blocked); n <= 1000 {
		t.Errorf("bundled blocklist has %d entries, want > 1000", n)
	}
	if len(b.allowed) == 0 {
		t.Error("bundled allowlist is empty")
	}
	for d := range b.allowed {
		if _, ok := b.blocked[d]; ok {
			t.Logf("%s is on both bundled lists; the allowlist wins", d)
		}
	}
}

// TestParseList checks comments, blank lines and case.
func TestParseList(t *testing.T) {
	set := parseList("# comment\n\n  Foo.COM  \r\nbar.org.\n")
	if len(set) != 2 {
		t.Fatalf("parseList: %d entries, want 2: %v", len(set), set)
	}
	for _, d := range []string{"foo.com", "bar.org"} {
		if _, ok := set[d]; !ok {
			t.Errorf("parseList: missing %q", d)
		}
	}
}
