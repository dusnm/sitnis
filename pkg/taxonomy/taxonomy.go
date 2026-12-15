// Package taxonomy is the list of categories sitnis sorts items into: the
// 25 government categories of the retail price lists (codes 1-25, from
// "Šifarnik klasifikacija" in Pravilnik o uslovima, sadržaju i načinu
// objavljivanja cenovnika, Sl. glasnik RS 76/2026), followed by sitnis's
// own for what those lists don't cover (26 onward: clothing, hardware,
// fuel, eating out, bills, ...).
//
// A user's category stands for one code (categories.code), kept when it
// is renamed; automatic categorization finds an item's code and puts the
// item in the user's category with that code.
package taxonomy

// Origin says who defines a category.
type Origin int

const (
	// Government categories are numbered by the rulebook; the retail
	// chains' price lists use them.
	Government Origin = iota
	// Sitnis categories are sitnis's own.
	Sitnis
)

// Category is one category of the taxonomy. Name is what users see;
// government categories keep the codebook's numbering but may be named
// differently (pricelists keeps the codebook's own names).
type Category struct {
	Code   int
	Name   string
	Origin Origin
}

// Code bounds.
const (
	// MaxGovernment is the last government code; they start at 1.
	MaxGovernment = 25
	// MaxCode is the last code.
	MaxCode = 39
)

// Subscriptions is Pretplate, the category subscriptions' charges go in.
const Subscriptions = 39

// All lists every category in code order; All[i].Code == i+1.
var All = []Category{
	{1, "Mleko, mlečni i mešoviti proizvodi, jaja", Government},
	{2, "Bezalkoholna pića, kafa, čaj", Government},
	{3, "Sveže voće i povrće", Government},
	{4, "Prerada voća i povrća", Government},
	{5, "Hleb i peciva", Government},
	{6, "Mahunarke", Government},
	{7, "Smrznuti proizvodi", Government},
	{8, "Sveže i prerađeno meso", Government},
	{9, "Sveža i prerađena riba", Government},
	{10, "Slani konditori", Government},
	{11, "Slatki konditori i cerealije", Government},
	{12, "Šećer i med", Government},
	{13, "Brašno", Government},
	{14, "Testenine", Government},
	{15, "Ulja i masti", Government},
	{16, "Sirće", Government},
	{17, "Pirinač", Government},
	{18, "So i začini", Government},
	{19, "Kućna hemija", Government},
	{20, "Papirna i kuhinjska galanterija", Government},
	{21, "Lična higijena i kozmetika", Government},
	{22, "Hrana za bebe", Government},
	{23, "Pelene", Government},
	{24, "Alkoholna pića", Government},
	// Renamed from the codebook's "Hrana za kućne ljubimce": it also
	// takes pet shops' supplies (collars, toys, litter).
	{25, "Stvari za kućne ljubimce", Government},

	{26, "Odeća i obuća", Sitnis},
	{27, "Kuća, bašta i alat", Sitnis},
	{28, "Tehnika i kućni aparati", Sitnis},
	{29, "Lekovi i apoteka", Sitnis},
	{30, "Knjige, štampa i školski pribor", Sitnis},
	{31, "Gorivo i održavanje vozila", Sitnis},
	{32, "Duvan", Sitnis},
	{33, "Kafići i restorani", Sitnis},
	{34, "Sport i rekreacija", Sitnis},
	{35, "Igračke i oprema za decu", Sitnis},
	{36, "Prevoz", Sitnis},
	{37, "Telefon i internet", Sitnis},
	{38, "Komunalije i režije", Sitnis},
	// Subscriptions' charges (pkg/subscription) are put here.
	{39, "Pretplate", Sitnis},
}

// Valid reports whether code is a category of the taxonomy.
func Valid(code int) bool {
	return code >= 1 && code <= MaxCode
}

// IsGovernment reports whether code is one of the government categories.
func IsGovernment(code int) bool {
	return code >= 1 && code <= MaxGovernment
}
