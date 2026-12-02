package users_test

import (
	"strings"
	"testing"

	"sitnis/pkg/dto/users"
)

func TestUpdateRequestValidate(t *testing.T) {
	cases := map[string]bool{
		"Ana Anić":                           false,
		"Душан":                              false,
		"  ":                                 true,
		"":                                   true,
		strings.Repeat("ž", 100):             false,
		strings.Repeat("ž", 101):             true,
		" " + strings.Repeat("a", 100) + " ": false,
	}

	for name, wantErr := range cases {
		err := users.UpdateRequest{DisplayName: name}.Validate()
		if (err != nil) != wantErr {
			t.Errorf("Validate(%q) = %v, want error %v", name, err, wantErr)
		}
	}
}
