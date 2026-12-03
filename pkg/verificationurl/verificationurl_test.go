package verificationurl_test

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/url"
	"strings"
	"testing"

	"sitnis/pkg/models"
	"sitnis/pkg/verificationurl"
)

// payload builds a minimal valid 572-byte payload whose base64 contains
// both "+" and "/", the characters that need care in a URL: the encrypted
// data is all 0xFF ("/" at any alignment), and the signature, which
// starts at byte 300 (a whole number of base64 groups), repeats 0xFBEFBE
// ("++++").
func payload() []byte {
	b := []byte{3}
	b = append(b, "AB12CD34EF56GH78"...)
	b = binary.LittleEndian.AppendUint32(b, 42)
	b = binary.LittleEndian.AppendUint32(b, 41)
	b = binary.LittleEndian.AppendUint64(b, 4500000)
	b = binary.BigEndian.AppendUint64(b, 1795631452000)
	b = append(b, 0, 0, 0)
	b = append(b, bytes.Repeat([]byte{0xFF}, 256)...)
	b = append(b, bytes.Repeat([]byte{0xFB, 0xEF, 0xBE}, 86)[:256]...)
	sum := md5.Sum(b)

	return append(b, sum[:]...)
}

const base = "https://suf.purs.gov.rs/v/?vl="

func TestDecodeLinkForms(t *testing.T) {
	std := base64.StdEncoding.EncodeToString(payload())
	if !strings.Contains(std, "+") || !strings.Contains(std, "/") {
		t.Fatal("test payload's base64 lacks + or /")
	}

	cases := map[string]string{
		"percent-encoded (as printed in QR codes)": base + url.QueryEscape(std),
		"lowercase escapes":                        base + strings.NewReplacer("+", "%2b", "/", "%2f", "=", "%3d").Replace(std),
		"other parameters around it":               "https://suf.purs.gov.rs/v/?x=1&vl=" + url.QueryEscape(std) + "&y=2",
		// Some issuers print "+" raw, which a query reads as a space.
		"raw + (as some issuers print it)": base + std,
		"raw +, canonicalised":             mustCanonical(t, base+std),
	}

	for name, link := range cases {
		t.Run(name, func(t *testing.T) {
			p, err := verificationurl.Decode(link)
			if err != nil {
				t.Fatal(err)
			}

			if p.RequestedBy != "AB12CD34" || p.TotalCounter != 42 || p.TotalAmount != 4500000 || !p.Checksum.Valid {
				t.Fatalf("payload %+v", p)
			}
		})
	}
}

func TestDecodeErrors(t *testing.T) {
	std := base64.StdEncoding.EncodeToString(payload())

	cases := []struct {
		name, link string
		want       error
	}{
		{"not a URL", "https://suf.purs.gov.rs/v/?vl=%zz\x7f", verificationurl.ErrInvalidURL},
		{"no vl", "https://suf.purs.gov.rs/v/?x=1", verificationurl.ErrNoPayload},
		{"empty vl", base, verificationurl.ErrNoPayload},
		{"not base64", base + "not*base64!", verificationurl.ErrEncoding},
		// Query drops a parameter it can't unescape, so it reads as missing.
		{"bad escape", base + "abc%zz", verificationurl.ErrNoPayload},
		// Padding is part of the format.
		{"no padding", base + url.QueryEscape(strings.TrimRight(std, "=")), verificationurl.ErrEncoding},
		// Base64URL ("-" and "_") is not the format.
		{"base64url", base + base64.URLEncoding.EncodeToString(payload()), verificationurl.ErrEncoding},
		{"too short", base + url.QueryEscape(std[:100]), models.ErrVPLength},
		{"wrong version", base + url.QueryEscape(base64.StdEncoding.EncodeToString(append([]byte{2}, payload()[1:]...))), models.ErrVPVersion},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := verificationurl.Decode(c.link); !errors.Is(err, c.want) {
				t.Fatalf("error %v, want %v", err, c.want)
			}
		})
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(base + url.QueryEscape(base64.StdEncoding.EncodeToString(payload())))
	f.Add(base)
	f.Add("vl=%%%")

	f.Fuzz(func(t *testing.T, link string) {
		_, _ = verificationurl.Decode(link) // must not panic
	})
}

func mustCanonical(t *testing.T, link string) string {
	t.Helper()

	c, err := verificationurl.Canonical(link)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestCanonical(t *testing.T) {
	// A raw "+" in vl is base64's plus (base64 has no spaces): it is
	// written %2B, the way the format specifies, so the stored link
	// decodes, and both spellings of a receipt are one link.
	const want = "https://suf.purs.gov.rs/v/?vl=A1%2Bo/4=="
	for _, in := range []string{
		want,
		"https://suf.purs.gov.rs/v/?vl=A1+o/4==",
		" https://suf.purs.gov.rs:443/v/?vl=A1+o/4==\n",
		"HTTPS://SUF.purs.gov.rs:443/v/?vl=A1+o/4==",
		"https://suf.purs.gov.rs:/v/?vl=A1+o/4==",
	} {
		got, err := verificationurl.Canonical(in)
		if err != nil || got != want {
			t.Errorf("Canonical(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	// Only vl's "+" changes; other parameters are kept as written.
	if got, err := verificationurl.Canonical("https://suf.purs.gov.rs/v/?x=a+b&vl=A1+o&y=c+d"); err != nil ||
		got != "https://suf.purs.gov.rs/v/?x=a+b&vl=A1%2Bo&y=c+d" {
		t.Errorf("Canonical with other parameters = %q, %v", got, err)
	}

	for _, bad := range []string{
		"http://suf.purs.gov.rs/v/?vl=A",
		"https://suf.purs.gov.rs:8443/v/?vl=A",
		"https://suf.purs.gov.rs:80/v/?vl=A",
		"https://user@suf.purs.gov.rs/v/?vl=A",
		"https://suf.purs.gov.rs.evil.com/v/?vl=A",
		"https://evil.com/v/?vl=A",
		"https:suf.purs.gov.rs/v/?vl=A",
	} {
		if got, err := verificationurl.Canonical(bad); err == nil {
			t.Errorf("Canonical(%q) = %q, want an error", bad, got)
		}
	}
}
