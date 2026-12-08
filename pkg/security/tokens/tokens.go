// Package tokens issues and verifies session tokens: JWTs signed with
// Ed25519 (EdDSA), built on github.com/golang-jwt/jwt/v5. The same token
// authenticates the API and PowerSync, which fetches the public key from
// JWKS() at /.well-known/jwks.json.
//
// A token is only half of a session: the API also checks the session row
// (see services/auth), so revocation is immediate there. PowerSync only
// sees the token, which is why tokens are short-lived.
package tokens

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// Issuer is the iss claim of every token.
	Issuer = "sitnis"

	// Audience is the audience the API accepts; tokens also carry the
	// PowerSync audience.
	Audience = "sitnis"

	// SeedSize is the length of an Ed25519 private key seed.
	SeedSize = ed25519.SeedSize
)

// ErrInvalid wraps every verification failure.
var ErrInvalid = errors.New("invalid token")

// Claims are the token's claims. Subject is the user ID; PowerSync uses it
// as the user.
type Claims struct {
	jwt.RegisteredClaims
	// SessionID identifies the session row.
	SessionID string `json:"sid"`
}

// Signer signs and verifies tokens with one Ed25519 key. It is safe for
// concurrent use.
type Signer struct {
	private   ed25519.PrivateKey
	public    ed25519.PublicKey
	kid       string
	audiences []string
	lifetime  time.Duration
	now       func() time.Time
}

// New creates a Signer from a 32-byte seed. Tokens are issued for
// Audience and the extra audiences (PowerSync's) and live for lifetime.
func New(seed []byte, lifetime time.Duration, extraAudiences ...string) (*Signer, error) {
	if len(seed) != SeedSize {
		return nil, fmt.Errorf("tokens: signing key seed must be %d bytes, got %d", SeedSize, len(seed))
	}

	private := ed25519.NewKeyFromSeed(seed)
	public := private.Public().(ed25519.PublicKey)
	sum := sha256.Sum256(public)

	return &Signer{
		private:   private,
		public:    public,
		kid:       hex.EncodeToString(sum[:8]),
		audiences: append([]string{Audience}, extraAudiences...),
		lifetime:  lifetime,
		now:       time.Now,
	}, nil
}

// WithClock returns a copy that uses now as its clock, e.g. a test clock.
func (s *Signer) WithClock(now func() time.Time) *Signer {
	c := *s
	c.now = now

	return &c
}

// IssueOption changes how Issue signs one token.
type IssueOption func(*issueOptions)

type issueOptions struct {
	apiOnly bool
}

// APIOnly issues a token for Audience alone, without the extra audiences
// (PowerSync's): the API accepts it, PowerSync does not. Users whose
// email address is not verified yet get such tokens, so they cannot sync.
func APIOnly() IssueOption {
	return func(o *issueOptions) { o.apiOnly = true }
}

// Issue signs a token for a user's session. It returns the token and when
// it expires.
func (s *Signer) Issue(userID, sessionID string, opts ...IssueOption) (string, time.Time, error) {
	var o issueOptions
	for _, opt := range opts {
		opt(&o)
	}

	audiences := s.audiences
	if o.apiOnly {
		audiences = []string{Audience}
	}

	now := s.now()
	exp := now.Add(s.lifetime)

	// A random token ID makes every token unique. Ed25519 signatures are
	// deterministic, so without it two tokens issued for the same session
	// in the same second would be identical, and a refresh would hand back
	// the token it was meant to replace.
	jti := make([]byte, 16)
	_, _ = rand.Read(jti) // never fails (Go 1.24+)

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			ID:        base64.RawURLEncoding.EncodeToString(jti),
			Issuer:    Issuer,
			Subject:   userID,
			Audience:  audiences,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
		SessionID: sessionID,
	}

	t := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	t.Header["kid"] = s.kid

	signed, err := t.SignedString(s.private)
	if err != nil {
		return "", time.Time{}, err
	}

	return signed, exp, nil
}

// Verify checks a token's signature, algorithm, key, issuer, audience and
// expiry.
func (s *Signer) Verify(token string) (Claims, error) {
	return s.parse(token,
		jwt.WithIssuer(Issuer),
		jwt.WithAudience(Audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithTimeFunc(s.now),
	)
}

// VerifyIgnoringExpiry checks everything Verify does except expiry. Only
// refresh uses it, so an offline client can renew a token that expired
// while it was away; the session row decides whether that is allowed.
func (s *Signer) VerifyIgnoringExpiry(token string) (Claims, error) {
	c, err := s.parse(token, jwt.WithoutClaimsValidation())
	if err != nil {
		return Claims{}, err
	}

	if c.Issuer != Issuer || !slices.Contains(c.Audience, Audience) {
		return Claims{}, fmt.Errorf("%w: wrong issuer or audience", ErrInvalid)
	}

	return c, nil
}

func (s *Signer) parse(token string, opts ...jwt.ParserOption) (Claims, error) {
	opts = append(opts, jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}))

	var c Claims
	_, err := jwt.ParseWithClaims(token, &c, func(t *jwt.Token) (any, error) {
		if kid, _ := t.Header["kid"].(string); kid != s.kid {
			return nil, fmt.Errorf("unknown key %q", kid)
		}

		return s.public, nil
	}, opts...)
	if err != nil {
		return Claims{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	if c.Subject == "" || c.SessionID == "" {
		return Claims{}, fmt.Errorf("%w: missing sub or sid", ErrInvalid)
	}

	return c, nil
}

// JWK is a public key in JSON Web Key format.
type JWK struct {
	KeyType string `json:"kty"`
	Curve   string `json:"crv"`
	X       string `json:"x"`
	KeyID   string `json:"kid"`
	Alg     string `json:"alg"`
	Use     string `json:"use"`
}

// JWKS is a JSON Web Key Set.
type JWKS struct {
	Keys []JWK `json:"keys"`
}

// JWKS returns the public key set PowerSync verifies tokens with.
func (s *Signer) JWKS() JWKS {
	return JWKS{Keys: []JWK{{
		KeyType: "OKP",
		Curve:   "Ed25519",
		X:       base64.RawURLEncoding.EncodeToString(s.public),
		KeyID:   s.kid,
		Alg:     "EdDSA",
		Use:     "sig",
	}}}
}
