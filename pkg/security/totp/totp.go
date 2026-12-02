// Package totp implements time-based one-time passwords (RFC 6238) with
// HMAC-SHA-1 or HMAC-SHA-256, 30-second steps and 6 digits.
//
// SHA-1 is the default because every authenticator app supports it; some
// apps ignore the algorithm in the setup link and always use SHA-1, so
// SHA-256 is only for users who know their app supports it.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"net/url"
	"time"
)

// Algorithm is the HMAC hash.
type Algorithm string

const (
	SHA1   Algorithm = "SHA1"
	SHA256 Algorithm = "SHA256"

	// Default is used when the user does not choose.
	Default = SHA1

	// Period is the length of a step.
	Period = 30 * time.Second

	// Digits is the length of a code.
	Digits = 6

	// Skew is how many steps before and after the current one are
	// accepted, for clock drift.
	Skew = 1
)

// ErrUnknownAlgorithm is returned for algorithms other than SHA1 and SHA256.
var ErrUnknownAlgorithm = errors.New("totp: unknown algorithm")

// ParseAlgorithm returns the algorithm named s, or Default for "".
func ParseAlgorithm(s string) (Algorithm, error) {
	switch Algorithm(s) {
	case "":
		return Default, nil
	case SHA1, SHA256:
		return Algorithm(s), nil
	}

	return "", fmt.Errorf("%w: %q", ErrUnknownAlgorithm, s)
}

func (a Algorithm) hash() (func() hash.Hash, error) {
	switch a {
	case SHA1:
		return sha1.New, nil
	case SHA256:
		return sha256.New, nil
	}

	return nil, fmt.Errorf("%w: %q", ErrUnknownAlgorithm, string(a))
}

// KeySize is the secret length for the algorithm: the hash output size,
// as RFC 4226 recommends (20 bytes for SHA-1, 32 for SHA-256).
func (a Algorithm) KeySize() int {
	if a == SHA256 {
		return sha256.Size
	}

	return sha1.Size
}

// NewKey returns a random secret for the algorithm.
func NewKey(alg Algorithm) ([]byte, error) {
	if _, err := alg.hash(); err != nil {
		return nil, err
	}

	key := make([]byte, alg.KeySize())
	_, _ = rand.Read(key) // never fails (Go 1.24+)

	return key, nil
}

// Step is the time step containing t.
func Step(t time.Time) int64 {
	return t.Unix() / int64(Period/time.Second)
}

// Generate returns the code for step with the given number of digits
// (RFC 4226 section 5.3 dynamic truncation).
func Generate(alg Algorithm, key []byte, step int64, digits int) (string, error) {
	h, err := alg.hash()
	if err != nil {
		return "", err
	}

	if digits < 6 || digits > 9 {
		return "", fmt.Errorf("totp: %d digits is out of range", digits)
	}

	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))

	m := hmac.New(h, key)
	m.Write(msg[:])
	sum := m.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff

	mod := uint32(1)
	for range digits {
		mod *= 10
	}

	return fmt.Sprintf("%0*d", digits, bin%mod), nil
}

// Verify checks a 6-digit code at time now, accepting Skew steps either
// side. It returns the matching step, which the caller must record so the
// same code is never accepted again.
func Verify(alg Algorithm, key []byte, code string, now time.Time) (int64, bool) {
	if len(code) != Digits {
		return 0, false
	}

	current := Step(now)
	matched, ok := int64(0), false

	// Check every candidate step so timing does not reveal which matched.
	for step := current - Skew; step <= current+Skew; step++ {
		want, err := Generate(alg, key, step, Digits)
		if err != nil {
			return 0, false
		}

		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 && !ok {
			matched, ok = step, true
		}
	}

	return matched, ok
}

// Secret encodes a key for manual entry in an authenticator app (base32
// without padding).
func Secret(key []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(key)
}

// ParseSecret decodes a Secret.
func ParseSecret(s string) ([]byte, error) {
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(s)
}

// URI is the otpauth:// link authenticator apps read from a QR code.
func URI(issuer, account string, key []byte, alg Algorithm) string {
	q := url.Values{}
	q.Set("secret", Secret(key))
	q.Set("issuer", issuer)
	q.Set("algorithm", string(alg))
	q.Set("digits", fmt.Sprint(Digits))
	q.Set("period", fmt.Sprint(int(Period/time.Second)))

	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)

	return "otpauth://totp/" + label + "?" + q.Encode()
}
