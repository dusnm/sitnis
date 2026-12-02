package taxonomy

import "testing"

func TestAll(t *testing.T) {
	if len(All) != MaxCode {
		t.Fatalf("%d categories, want %d", len(All), MaxCode)
	}

	names := map[string]bool{}
	for i, c := range All {
		if c.Code != i+1 || c.Name == "" || names[c.Name] {
			t.Errorf("All[%d] = %+v", i, c)
		}

		names[c.Name] = true

		if (c.Origin == Government) != IsGovernment(c.Code) || !Valid(c.Code) || name(c.Code) != c.Name {
			t.Errorf("code %d: origin %v, government %v", c.Code, c.Origin, IsGovernment(c.Code))
		}
	}

	// Pinned to the rulebook's codebook and the confirmed own categories.
	for code, want := range map[int]string{1: "Mleko, mlečni i mešoviti proizvodi, jaja", 24: "Alkoholna pića", 25: "Stvari za kućne ljubimce",
		26: "Odeća i obuća", 36: "Prevoz", 37: "Telefon i internet", 38: "Komunalije i režije"} {
		if name(code) != want {
			t.Errorf("Name(%d) = %q, want %q", code, name(code), want)
		}
	}

	for _, code := range []int{0, -1, MaxCode + 1} {
		if Valid(code) || name(code) != "" {
			t.Errorf("code %d accepted", code)
		}
	}
}

// name returns a code's category name, or "" for an invalid code.
func name(code int) string {
	if !Valid(code) {
		return ""
	}

	return All[code-1].Name
}
