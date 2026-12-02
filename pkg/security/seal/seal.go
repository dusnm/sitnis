// Package seal encrypts small secrets, such as TOTP keys, with
// AES-256-GCM before they are stored. The key lives outside the database
// (APP_TOTP_KEY), so a database leak alone does not reveal the secrets.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

// KeySize is the length of a sealing key.
const KeySize = 32

const version byte = 1

// ErrOpen means a sealed value could not be decrypted: it was modified,
// sealed with another key, or bound to other associated data.
var ErrOpen = errors.New("seal: cannot open")

// Box seals and opens values with one key. It is safe for concurrent use.
type Box struct {
	aead cipher.AEAD
}

// New creates a Box from a KeySize-byte key.
func New(key []byte) (*Box, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("seal: key must be %d bytes, got %d", KeySize, len(key))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	return &Box{aead: aead}, nil
}

// Seal encrypts plaintext. ad (e.g. the user ID) is authenticated but not
// stored: Open fails unless given the same ad, so a sealed value copied to
// another row cannot be opened there. Output: version | nonce | ciphertext.
func (b *Box) Seal(plaintext, ad []byte) []byte {
	nonce := make([]byte, b.aead.NonceSize())
	_, _ = rand.Read(nonce) // never fails (Go 1.24+)

	out := make([]byte, 0, 1+len(nonce)+len(plaintext)+b.aead.Overhead())
	out = append(out, version)
	out = append(out, nonce...)

	return b.aead.Seal(out, nonce, plaintext, ad)
}

// Open decrypts a value from Seal.
func (b *Box) Open(sealed, ad []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < 1+n+b.aead.Overhead() || sealed[0] != version {
		return nil, ErrOpen
	}

	plain, err := b.aead.Open(nil, sealed[1:1+n], sealed[1+n:], ad)
	if err != nil {
		return nil, ErrOpen
	}

	return plain, nil
}
