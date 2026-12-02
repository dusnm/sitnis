package shops

import (
	"errors"
	"strings"
	"testing"

	"sitnis/pkg/taxonomy"
)

func TestNameKey(t *testing.T) {
	for _, pair := range [][2]string{
		{"CORTIX DOO, BEOGRAD (NOVI BEOGRAD)", "CORTIX DOO BEOGRAD"},
		{"dm drogerie markt doo za trgovinu Beograd", "dm drogerie markt doo Beograd"},
		{"DRUŠTVO SA OGRANIČENOM ODGOVORNOŠĆU ZA PROIZVODNJU I TRGOVINU MIVA, KOVIN", "MIVA DOO KOVIN"},
		{"Aqua Trade doo Šabac", "AQUA TRADE"},
		{"ПОШТА СРБИЈЕ ДРУШТВО С ОГРАНИЧЕНОМ ОДГОВОРНОШЋУ, БЕОГРАД", "POŠTA SRBIJE DOO BEOGRAD"},
	} {
		a, b := NameKey(pair[0]), NameKey(pair[1])
		if a == "" || a != b {
			t.Errorf("NameKey(%q) = %q, NameKey(%q) = %q", pair[0], a, pair[1], b)
		}
	}

	if got := NameKey("CORTIX DOO, BEOGRAD (NOVI BEOGRAD)"); got != "cortix" {
		t.Errorf("cortix: %q", got)
	}

	if got := NameKey("PREDUZEĆE ZA TRGOVINU DOO BEOGRAD"); got != "" {
		t.Errorf("only legal and place words: %q", got)
	}
}

// KD2025 codes the map may use, as the statistics office's codebook
// lists them (Klasifikacija delatnosti 2025).
var kd2025 = setOf("4721", "4722", "4723", "4724", "4726", "4740", "4751", "4752", "4753", "4754", "4755",
	"4761", "4762", "4763", "4764", "4771", "4772", "4773", "4774", "4775", "4782", "4783", "4911", "4931",
	"4932", "4933", "5611", "5612", "5621", "5630", "6110", "6120", "6190", "9311", "9313", "9531", "9532")

func TestActivities(t *testing.T) {
	for act, code := range activities {
		if !kd2025[act] || !taxonomy.Valid(code) {
			t.Errorf("%s → %d", act, code)
		}
	}

	// Mixed baskets never count: supermarkets, other food (drugstores),
	// drinks, fuel stations.
	for _, act := range []string{"4711", "4712", "4725", "4727", "4730", "4776", "4778"} {
		if CodeFor(act) != 0 {
			t.Errorf("%s is mapped", act)
		}
	}

	if CodeFor("4771") != 26 || CodeFor("5630") != 33 {
		t.Fatal("clothing or cafés unmapped")
	}
}

const sample = `{
    "DatumPreseka": "2026-11-30",
    "Podaci": {
        "20700181": {"PoslovnoIme": "CORTIX DOO, BEOGRAD (NOVI BEOGRAD)", "SifraOpstine": "70181", "NazivOpstine": "НОВИ БЕОГРАД",
            "NazivStatus": "Активан", "DatumOsnivanja": "2010-01-01", "NazivPravneForme": "Друштво са ограниченом одговорношћу", "SifraDelatnosti": "4771"},
        "17202154": {"PoslovnoIme": "ELUPLASTIC DOO BEOGRAD - U STEČAJU", "NazivOpstine": "ПАЛИЛУЛА (БЕОГРАД)", "NazivStatus": "У стечају", "SifraDelatnosti": "2224"},
        "17411195": {"PoslovnoIme": "dm drogerie markt doo za trgovinu Beograd", "NazivOpstine": "НОВИ БЕОГРАД", "NazivStatus": "Активан", "SifraDelatnosti": "4727", "Extra": [1, 2]}
    },
    "Napomena": "x"
}`

func TestParseRegister(t *testing.T) {
	var got []Company
	date, err := ParseRegister(strings.NewReader(sample), func(c Company) error {
		got = append(got, c)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// The company in bankruptcy is left out.
	if date != "2026-11-30" || len(got) != 2 || got[0] != (Company{MB: "20700181", Name: "CORTIX DOO, BEOGRAD (NOVI BEOGRAD)", Municipality: "НОВИ БЕОГРАД", Activity: "4771"}) || got[1].MB != "17411195" {
		t.Fatalf("date %q, companies %+v", date, got)
	}

	for _, bad := range []string{`[]`, `{"DatumPreseka": "2026-11-30"}`, `{"Podaci": []}`, `not json`} {
		if _, err := ParseRegister(strings.NewReader(bad), func(Company) error { return nil }); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}

	stop := errors.New("stop")
	if _, err := ParseRegister(strings.NewReader(sample), func(Company) error { return stop }); !errors.Is(err, stop) {
		t.Fatalf("callback error: %v", err)
	}
}
