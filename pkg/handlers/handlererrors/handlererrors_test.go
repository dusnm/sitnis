package handlererrors_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/dusnm/sienna"

	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/repositories"
	"sitnis/pkg/services/auth"
	"sitnis/pkg/services/expenses"
	"sitnis/pkg/services/receipts"
)

func TestMap(t *testing.T) {
	errUnknown := errors.New("boom")
	cases := []struct {
		name   string
		err    error
		status int
	}{
		{"wrapped", fmt.Errorf("expenses.Create: %w", expenses.ErrDuplicateInvoice), http.StatusConflict},
		{"repository not found", fmt.Errorf("get: %w", repositories.ErrNotFound), http.StatusNotFound},
		{"expense not found", expenses.ErrNotFound, http.StatusNotFound},
		{"duplicate receipt", expenses.ErrDuplicateInvoice, http.StatusConflict},
		{"pending token", auth.ErrPendingToken, http.StatusUnauthorized},
		{"email taken", auth.ErrEmailTaken, http.StatusConflict},
		{"credentials", auth.ErrInvalidCredentials, http.StatusUnauthorized},
		{"category not owned", expenses.ErrCategoryNotOwned, http.StatusUnprocessableEntity},
		{"portal down", receipts.ErrPortalUnavailable, http.StatusServiceUnavailable},
		{"already http", sienna.Forbidden("no"), http.StatusForbidden},
		{"unknown", errUnknown, http.StatusInternalServerError},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := handlererrors.Map(c.err)
			if s := sienna.StatusOf(got); s != c.status {
				t.Fatalf("status %d, want %d (%v)", s, c.status, got)
			}

			if !errors.Is(got, c.err) {
				t.Fatalf("mapped error lost its cause: %v", got)
			}
		})
	}

	if handlererrors.Map(nil) != nil {
		t.Fatal("Map(nil) != nil")
	}
}
