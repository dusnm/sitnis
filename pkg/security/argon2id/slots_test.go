package argon2id

import (
	"context"
	"errors"
	"testing"

	"sitnis/pkg/models"
)

// With every slot taken, Hash waits and gives up when its context ends.
func TestHashWaitsForSlot(t *testing.T) {
	for range maxConcurrent {
		slots <- struct{}{}
	}
	defer func() {
		for range maxConcurrent {
			<-slots
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Hash(ctx, "lozinka123", NewSalt(), models.Argon2Params{Time: 1, Memory: 64, Threads: 1})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Hash with all slots busy = %v, want context.Canceled", err)
	}
}
