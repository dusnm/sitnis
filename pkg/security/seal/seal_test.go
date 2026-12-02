package seal_test

import (
	"bytes"
	"errors"
	"testing"

	"sitnis/pkg/security/seal"
)

func newBox(t *testing.T, fill byte) *seal.Box {
	t.Helper()

	b, err := seal.New(bytes.Repeat([]byte{fill}, seal.KeySize))
	if err != nil {
		t.Fatal(err)
	}

	return b
}

func TestSealOpen(t *testing.T) {
	box := newBox(t, 1)
	secret := []byte("totp secret 12345678")
	user := []byte("user-a")

	sealed := box.Seal(secret, user)
	if bytes.Contains(sealed, secret) {
		t.Fatal("plaintext visible in sealed value")
	}

	if again := box.Seal(secret, user); bytes.Equal(again, sealed) {
		t.Fatal("sealing twice gave the same output; nonce reused")
	}

	got, err := box.Open(sealed, user)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("Open = %q, %v", got, err)
	}
}

func TestOpenFails(t *testing.T) {
	box := newBox(t, 1)
	sealed := box.Seal([]byte("secret"), []byte("user-a"))

	tampered := bytes.Clone(sealed)
	tampered[len(tampered)-1] ^= 1

	badVersion := bytes.Clone(sealed)
	badVersion[0] = 9

	cases := map[string]func() ([]byte, error){
		"other user":  func() ([]byte, error) { return box.Open(sealed, []byte("user-b")) },
		"other key":   func() ([]byte, error) { return newBox(t, 2).Open(sealed, []byte("user-a")) },
		"tampered":    func() ([]byte, error) { return box.Open(tampered, []byte("user-a")) },
		"bad version": func() ([]byte, error) { return box.Open(badVersion, []byte("user-a")) },
		"truncated":   func() ([]byte, error) { return box.Open(sealed[:10], []byte("user-a")) },
		"empty":       func() ([]byte, error) { return box.Open(nil, []byte("user-a")) },
	}

	for name, open := range cases {
		if _, err := open(); !errors.Is(err, seal.ErrOpen) {
			t.Errorf("%s: error %v, want ErrOpen", name, err)
		}
	}
}

func TestNewRejectsShortKey(t *testing.T) {
	if _, err := seal.New(make([]byte, 16)); err == nil {
		t.Fatal("accepted a 16-byte key")
	}
}
