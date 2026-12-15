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
		26: "Odeća i obuća", 36: "Prevoz", 37: "Telefon i internet", 38: "Komunalije i režije", 39: "Pretplate"} {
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

func TestGroups(t *testing.T) {
	if len(Groups) != MaxGroup || Groups[len(Groups)-1].Code != Other {
		t.Fatalf("%d groups, last %d", len(Groups), Groups[len(Groups)-1].Code)
	}

	in := map[int]int{}
	names := map[string]bool{}
	for i, g := range Groups {
		if g.Code != i+1 || g.Name == "" || names[g.Name] {
			t.Errorf("Groups[%d] = %+v", i, g)
		}
		names[g.Name] = true

		for _, c := range g.Categories {
			in[c]++
			if GroupOf(c) != g.Code {
				t.Errorf("GroupOf(%d) = %d, want %d", c, GroupOf(c), g.Code)
			}
		}
	}

	// Every category is in exactly one group.
	for _, c := range All {
		if in[c.Code] != 1 {
			t.Errorf("category %d (%s) is in %d groups", c.Code, c.Name, in[c.Code])
		}
	}

	if GroupOf(0) != Other || GroupOf(99) != Other {
		t.Error("own and unknown categories belong in Ostalo")
	}
}
