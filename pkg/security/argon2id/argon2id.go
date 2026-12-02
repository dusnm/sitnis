// Package argon2id hashes and verifies passwords with Argon2id
// (golang.org/x/crypto/argon2). Each hash is stored with its salt and the
// parameters it was made with (models.Auth), so parameters can be raised
// later.
package argon2id

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"

	"sitnis/pkg/models"
)

const (
	// SaltSize is the length of new salts.
	SaltSize = 16

	// KeySize is the length of new hashes.
	KeySize = 32

	// MinPassword and MaxPassword bound password length in bytes. The
	// maximum keeps huge inputs from tying up the server.
	MinPassword = 8
	MaxPassword = 1024

	// maxConcurrent bounds memory use: each hash takes params.Memory KiB
	// (64 MiB by default).
	maxConcurrent = 4
)

var (
	// ErrPasswordLength means the password is shorter than MinPassword or
	// longer than MaxPassword bytes.
	ErrPasswordLength = errors.New("password must be between 8 and 1024 bytes")

	// ErrMismatch means the password does not match the hash.
	ErrMismatch = errors.New("password does not match")
)

var slots = make(chan struct{}, maxConcurrent)

// CheckLength validates a new password's length.
func CheckLength(password string) error {
	if len(password) < MinPassword || len(password) > MaxPassword {
		return ErrPasswordLength
	}

	return nil
}

// NewSalt returns a random salt.
func NewSalt() []byte {
	salt := make([]byte, SaltSize)
	_, _ = rand.Read(salt) // never fails (Go 1.24+)

	return salt
}

// Hash derives a KeySize-byte hash. It waits for a free slot so at most
// maxConcurrent hashes run at once, and gives up when ctx is done.
func Hash(ctx context.Context, password string, salt []byte, p models.Argon2Params) ([]byte, error) {
	return hash(ctx, password, salt, p, KeySize)
}

func hash(ctx context.Context, password string, salt []byte, p models.Argon2Params, keyLen uint32) ([]byte, error) {
	if len(password) > MaxPassword {
		return nil, ErrPasswordLength
	}

	if p.Time == 0 || p.Memory == 0 || p.Threads == 0 {
		return nil, fmt.Errorf("argon2id: invalid parameters %+v", p)
	}

	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	return argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, keyLen), nil
}

// Verify checks password against stored credentials, using the stored
// parameters and hash length. It returns ErrMismatch for a wrong password.
func Verify(ctx context.Context, password string, a models.Auth) error {
	if len(a.PasswordHash) == 0 {
		return ErrMismatch
	}

	got, err := hash(ctx, password, a.PasswordSalt, a.Argon2, uint32(len(a.PasswordHash)))
	if err != nil {
		if errors.Is(err, ErrPasswordLength) {
			return ErrMismatch
		}

		return err
	}

	if subtle.ConstantTimeCompare(got, a.PasswordHash) != 1 {
		return ErrMismatch
	}

	return nil
}
