package tokens

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func newSigner(t *testing.T, fill byte) *Signer {
	t.Helper()

	s, err := New(bytes.Repeat([]byte{fill}, SeedSize), 15*time.Minute, "sitnis-powersync")
	if err != nil {
		t.Fatal(err)
	}

	return s
}

func TestIssueVerify(t *testing.T) {
	s := newSigner(t, 1)

	tok, exp, err := s.Issue("user-1", "session-1")
	if err != nil {
		t.Fatal(err)
	}

	if d := time.Until(exp); d < 14*time.Minute || d > 15*time.Minute {
		t.Fatalf("expires in %v", d)
	}

	c, err := s.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}

	if c.Subject != "user-1" || c.SessionID != "session-1" || c.Issuer != Issuer ||
		len(c.Audience) != 2 || c.Audience[1] != "sitnis-powersync" {
		t.Fatalf("claims %+v", c)
	}

	// Header: EdDSA with our kid.
	header, _ := base64.RawURLEncoding.DecodeString(strings.Split(tok, ".")[0])
	if !strings.Contains(string(header), `"alg":"EdDSA"`) || !strings.Contains(string(header), s.kid) {
		t.Fatalf("header %s", header)
	}
}

// Tokens for the same session issued at the same instant must differ, or
// a refresh would return the token it replaces.
func TestTokensAreUnique(t *testing.T) {
	s := newSigner(t, 1)
	fixed := time.Unix(1_800_000_000, 0)
	s = s.WithClock(func() time.Time { return fixed })

	a, _, _ := s.Issue("user-1", "session-1")
	b, _, _ := s.Issue("user-1", "session-1")
	if a == b {
		t.Fatal("two tokens issued at the same instant are identical")
	}
}

func TestVerifyRejects(t *testing.T) {
	s := newSigner(t, 1)
	good, _, _ := s.Issue("user-1", "session-1")
	parts := strings.Split(good, ".")

	expired := newSigner(t, 1)
	expired.now = func() time.Time { return time.Now().Add(-time.Hour) }
	expiredTok, _, _ := expired.Issue("user-1", "session-1")

	otherKey, _, _ := newSigner(t, 2).Issue("user-1", "session-1")

	// A token whose payload was changed after signing.
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	forged := parts[0] + "." + base64.RawURLEncoding.EncodeToString(bytes.Replace(payload, []byte("user-1"), []byte("user-2"), 1)) + "." + parts[2]

	// alg "none".
	none := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{"iss": Issuer, "aud": Audience, "sub": "user-1", "sid": "s", "exp": time.Now().Add(time.Hour).Unix()})
	none.Header["kid"] = s.kid
	noneTok, _ := none.SignedString(jwt.UnsafeAllowNoneSignatureType)

	// Algorithm confusion: HS256 signed with the public key's bytes.
	hs := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"iss": Issuer, "aud": Audience, "sub": "user-1", "sid": "s", "exp": time.Now().Add(time.Hour).Unix()})
	hs.Header["kid"] = s.kid
	hsTok, _ := hs.SignedString([]byte(s.public))

	// Valid signature but wrong audience, and missing sid.
	wrongAud := signRaw(t, s, jwt.MapClaims{"iss": Issuer, "aud": "someone-else", "sub": "user-1", "sid": "s", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()})
	noSID := signRaw(t, s, jwt.MapClaims{"iss": Issuer, "aud": Audience, "sub": "user-1", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()})
	noExp := signRaw(t, s, jwt.MapClaims{"iss": Issuer, "aud": Audience, "sub": "user-1", "sid": "s", "iat": time.Now().Unix()})

	// Unknown kid.
	unknownKid := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims{"iss": Issuer, "aud": Audience, "sub": "user-1", "sid": "s", "exp": time.Now().Add(time.Hour).Unix()})
	unknownKid.Header["kid"] = "deadbeef"
	unknownKidTok, _ := unknownKid.SignedString(s.private)

	cases := map[string]string{
		"expired":     expiredTok,
		"other key":   otherKey,
		"forged":      forged,
		"alg none":    noneTok,
		"hs256":       hsTok,
		"wrong aud":   wrongAud,
		"no sid":      noSID,
		"no exp":      noExp,
		"unknown kid": unknownKidTok,
		"garbage":     "not.a.token",
		"empty":       "",
	}

	for name, tok := range cases {
		if _, err := s.Verify(tok); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Verify = %v, want ErrInvalid", name, err)
		}
	}
}

func TestVerifyIgnoringExpiry(t *testing.T) {
	s := newSigner(t, 1)
	old := newSigner(t, 1)
	old.now = func() time.Time { return time.Now().Add(-48 * time.Hour) }
	expiredTok, _, _ := old.Issue("user-1", "session-1")

	c, err := s.VerifyIgnoringExpiry(expiredTok)
	if err != nil || c.SessionID != "session-1" {
		t.Fatalf("expired token not accepted for refresh: %+v, %v", c, err)
	}

	// The signature is still checked.
	otherKey, _, _ := newSigner(t, 2).Issue("user-1", "session-1")
	if _, err := s.VerifyIgnoringExpiry(otherKey); !errors.Is(err, ErrInvalid) {
		t.Fatalf("other key accepted: %v", err)
	}

	wrongAud := signRaw(t, s, jwt.MapClaims{"iss": Issuer, "aud": "x", "sub": "u", "sid": "s"})
	if _, err := s.VerifyIgnoringExpiry(wrongAud); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wrong audience accepted: %v", err)
	}
}

func TestJWKS(t *testing.T) {
	s := newSigner(t, 1)
	set := s.JWKS()
	if len(set.Keys) != 1 {
		t.Fatalf("%d keys", len(set.Keys))
	}

	k := set.Keys[0]
	x, err := base64.RawURLEncoding.DecodeString(k.X)
	if err != nil || !bytes.Equal(x, s.public) || k.KeyID != s.kid || k.Alg != "EdDSA" || k.Curve != "Ed25519" || k.KeyType != "OKP" {
		t.Fatalf("JWK %+v", k)
	}

	// A token verifies with the published key alone.
	tok, _, _ := s.Issue("user-1", "session-1")
	parts := strings.Split(tok, ".")
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	if !ed25519.Verify(ed25519.PublicKey(x), []byte(parts[0]+"."+parts[1]), sig) {
		t.Fatal("token does not verify with the JWKS key")
	}
}

func TestNewRejectsBadSeed(t *testing.T) {
	if _, err := New(make([]byte, 16), time.Minute); err == nil {
		t.Fatal("accepted a short seed")
	}
}

func signRaw(t *testing.T, s *Signer, claims jwt.MapClaims) string {
	t.Helper()

	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	tok.Header["kid"] = s.kid

	out, err := tok.SignedString(s.private)
	if err != nil {
		t.Fatal(err)
	}

	return out
}

func FuzzVerify(f *testing.F) {
	s, _ := New(bytes.Repeat([]byte{1}, SeedSize), time.Minute)
	good, _, _ := s.Issue("u", "s")
	for _, seed := range []string{good, "", "a.b.c", "eyJhbGciOiJub25lIn0..", good + "x"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, tok string) {
		c, err := s.Verify(tok)
		if err == nil && (c.Subject == "" || c.SessionID == "") {
			t.Fatalf("accepted token without sub/sid: %q", tok)
		}

		if err == nil && tok != good {
			// Only tokens signed with our key may verify; anything else
			// that verifies must at least carry valid claims.
			if _, err := s.Verify(tok); err != nil {
				t.Fatal("verification not deterministic")
			}
		}
	})
}

// An API-only token (an unverified user's) leaves PowerSync's audience
// out but still passes the API's checks, refresh included.
func TestIssueAPIOnly(t *testing.T) {
	s := newSigner(t, 1)

	tok, _, err := s.Issue("user-1", "session-1", APIOnly())
	if err != nil {
		t.Fatal(err)
	}

	c, err := s.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}

	if len(c.Audience) != 1 || c.Audience[0] != Audience {
		t.Fatalf("audience %v, want only %q", c.Audience, Audience)
	}

	if _, err := s.VerifyIgnoringExpiry(tok); err != nil {
		t.Fatal(err)
	}

	// The signer's own audiences are untouched for the next token.
	full, _, _ := s.Issue("user-1", "session-1")
	if c, _ := s.Verify(full); len(c.Audience) != 2 {
		t.Fatalf("full token audience %v", c.Audience)
	}
}
