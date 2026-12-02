package totp_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"sitnis/pkg/security/totp"
)

// RFC 6238 Appendix B. The SHA-1 seed is 20 bytes, the SHA-256 seed 32.
var (
	seedSHA1   = []byte("12345678901234567890")
	seedSHA256 = []byte("12345678901234567890123456789012")
)

func TestRFC6238Vectors(t *testing.T) {
	cases := []struct {
		unix         int64
		sha1, sha256 string
	}{
		{59, "94287082", "46119246"},
		{1111111109, "07081804", "68084774"},
		{1111111111, "14050471", "67062674"},
		{1234567890, "89005924", "91819424"},
		{2000000000, "69279037", "90698825"},
		{20000000000, "65353130", "77737706"},
	}

	for _, c := range cases {
		step := totp.Step(time.Unix(c.unix, 0))

		if got, err := totp.Generate(totp.SHA1, seedSHA1, step, 8); err != nil || got != c.sha1 {
			t.Errorf("SHA1 at %d = %q, %v; want %s", c.unix, got, err, c.sha1)
		}

		if got, err := totp.Generate(totp.SHA256, seedSHA256, step, 8); err != nil || got != c.sha256 {
			t.Errorf("SHA256 at %d = %q, %v; want %s", c.unix, got, err, c.sha256)
		}
	}
}

func TestSixDigitsAreTruncation(t *testing.T) {
	// The 6-digit code is the last 6 digits of the 8-digit one.
	step := totp.Step(time.Unix(1111111109, 0))
	six, _ := totp.Generate(totp.SHA1, seedSHA1, step, 6)
	if six != "081804" {
		t.Fatalf("6-digit code %q, want 081804", six)
	}
}

func TestVerifyWindow(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)

	for _, alg := range []totp.Algorithm{totp.SHA1, totp.SHA256} {
		key, err := totp.NewKey(alg)
		if err != nil || len(key) != alg.KeySize() {
			t.Fatalf("NewKey(%s) = %d bytes, %v", alg, len(key), err)
		}

		for _, offset := range []int64{-1, 0, 1} {
			step := totp.Step(now) + offset
			code, _ := totp.Generate(alg, key, step, totp.Digits)

			got, ok := totp.Verify(alg, key, code, now)
			if !ok || got != step {
				t.Errorf("%s offset %d: Verify = %d, %v; want %d, true", alg, offset, got, ok, step)
			}
		}

		for _, offset := range []int64{-2, 2} {
			code, _ := totp.Generate(alg, key, totp.Step(now)+offset, totp.Digits)
			if _, ok := totp.Verify(alg, key, code, now); ok {
				t.Errorf("%s offset %d accepted", alg, offset)
			}
		}
	}
}

func TestVerifyRejects(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	key, _ := totp.NewKey(totp.SHA256)
	code, _ := totp.Generate(totp.SHA256, key, totp.Step(now), totp.Digits)

	// A code generated with SHA-1 does not verify against SHA-256.
	sha1Code, _ := totp.Generate(totp.SHA1, key, totp.Step(now), totp.Digits)
	if sha1Code != code {
		if _, ok := totp.Verify(totp.SHA256, key, sha1Code, now); ok {
			t.Error("SHA-1 code accepted for a SHA-256 key")
		}
	}

	for _, bad := range []string{"", "12345", "1234567", "abcdef", code + " "} {
		if _, ok := totp.Verify(totp.SHA256, key, bad, now); ok {
			t.Errorf("Verify(%q) accepted", bad)
		}
	}

	if _, ok := totp.Verify("MD5", key, code, now); ok {
		t.Error("unknown algorithm accepted")
	}
}

func TestParseAlgorithm(t *testing.T) {
	if a, err := totp.ParseAlgorithm(""); err != nil || a != totp.SHA1 {
		t.Fatalf("default = %q, %v", a, err)
	}

	if a, err := totp.ParseAlgorithm("SHA256"); err != nil || a != totp.SHA256 {
		t.Fatalf("SHA256 = %q, %v", a, err)
	}

	for _, bad := range []string{"sha1", "SHA512", "MD5"} {
		if _, err := totp.ParseAlgorithm(bad); !errors.Is(err, totp.ErrUnknownAlgorithm) {
			t.Errorf("ParseAlgorithm(%q) = %v", bad, err)
		}
	}

	if _, err := totp.NewKey("SHA512"); err == nil {
		t.Error("NewKey accepted SHA512")
	}
}

func TestURIAndSecret(t *testing.T) {
	key := seedSHA256
	u, err := url.Parse(totp.URI("Sitniš", "ana@example.com", key, totp.SHA256))
	if err != nil {
		t.Fatal(err)
	}

	q := u.Query()
	if u.Scheme != "otpauth" || u.Host != "totp" || q.Get("algorithm") != "SHA256" ||
		q.Get("digits") != "6" || q.Get("period") != "30" || q.Get("issuer") != "Sitniš" {
		t.Fatalf("URI = %s", u)
	}

	if !strings.Contains(u.Path, "ana@example.com") {
		t.Fatalf("label missing account: %s", u.Path)
	}

	back, err := totp.ParseSecret(q.Get("secret"))
	if err != nil || string(back) != string(key) {
		t.Fatalf("secret round trip: %q, %v", back, err)
	}
}
