package argon2id_test

import (
	"errors"
	"strings"
	"testing"

	"sitnis/pkg/models"
	"sitnis/pkg/security/argon2id"
)

// Cheap parameters keep the tests fast; production uses
// models.DefaultArgon2Params.
var cheap = models.Argon2Params{Time: 1, Memory: 64, Threads: 1}

func TestHashAndVerify(t *testing.T) {
	ctx := t.Context()
	salt := argon2id.NewSalt()

	h, err := argon2id.Hash(ctx, "ispravna lozinka", salt, cheap)
	if err != nil || len(h) != argon2id.KeySize {
		t.Fatalf("Hash = %d bytes, %v", len(h), err)
	}

	a := models.Auth{PasswordHash: h, PasswordSalt: salt, Argon2: cheap}
	if err := argon2id.Verify(ctx, "ispravna lozinka", a); err != nil {
		t.Fatalf("Verify correct password: %v", err)
	}

	for _, wrong := range []string{"pogrešna lozinka", "ispravna lozinkA", "", strings.Repeat("x", 2000)} {
		if err := argon2id.Verify(ctx, wrong, a); !errors.Is(err, argon2id.ErrMismatch) {
			t.Errorf("Verify(%.20q) = %v, want ErrMismatch", wrong, err)
		}
	}

	// Same password, different salt: different hash.
	other, _ := argon2id.Hash(ctx, "ispravna lozinka", argon2id.NewSalt(), cheap)
	if string(other) == string(h) {
		t.Fatal("salt had no effect")
	}
}

func TestVerifyUsesStoredParameters(t *testing.T) {
	ctx := t.Context()
	salt := argon2id.NewSalt()
	old := models.Argon2Params{Time: 2, Memory: 32, Threads: 1}

	h, _ := argon2id.Hash(ctx, "lozinka123", salt, old)
	a := models.Auth{PasswordHash: h, PasswordSalt: salt, Argon2: old}

	if err := argon2id.Verify(ctx, "lozinka123", a); err != nil {
		t.Fatalf("verify with stored old parameters: %v", err)
	}

	if !a.NeedsRehash(models.DefaultArgon2Params) {
		t.Fatal("old parameters should need a rehash")
	}
}

func TestCheckLength(t *testing.T) {
	for pw, ok := range map[string]bool{
		"short":                   false,
		"12345678":                true,
		strings.Repeat("ž", 512):  true, // 1024 bytes
		strings.Repeat("a", 1025): false,
	} {
		if err := argon2id.CheckLength(pw); (err == nil) != ok {
			t.Errorf("CheckLength(%d bytes) = %v", len(pw), err)
		}
	}
}
