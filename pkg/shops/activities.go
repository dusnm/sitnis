// Package shops finds what a shop sells from the business register
// (Agencija za privredne registre, APR): a receipt's business name is
// matched to a registered company, whose registered activity (KD2025)
// says, for specialist shops, which taxonomy category its items belong
// to. A clothing shop's unmatched items are clothes.
//
// It is a last resort, used only for items the price lists don't know,
// and only for activities where a basket is almost always one kind of
// thing: never for supermarkets or petrol stations.
package shops

// activities maps KD2025 activity codes (Klasifikacija delatnosti 2025,
// NACE Rev. 2.1; checked against the statistics office's codebook) to
// taxonomy codes, for specialist activities only.
var activities = map[string]int{
	// Food specialists: their own item names rarely match a price list.
	"4721": 3,  // voće i povrće
	"4722": 8,  // meso i proizvodi od mesa
	"4723": 9,  // riba
	"4724": 5,  // hleb, kolači i slatkiši
	"4775": 21, // kozmetički i toaletni proizvodi

	"4771": 26, // odeća
	"4772": 26, // obuća i proizvodi od kože

	"4751": 27, // tekstil
	"4752": 27, // metalna roba, građevinski materijal, boje i staklo
	"4753": 27, // tepisi, zidne i podne obloge
	"4755": 27, // nameštaj, osvetljenje, posuđe i ostalo za domaćinstvo

	"4740": 28, // informaciono-komunikaciona oprema
	"4754": 28, // električni aparati za domaćinstvo

	"4773": 29, // farmaceutski proizvodi
	"4774": 29, // medicinska i ortopedska pomagala

	"4761": 30, // knjige
	"4762": 30, // novine, periodika i kancelarijski materijal

	"4782": 31, // delovi i pribor za motorna vozila
	"4783": 31, // motocikli, delovi i pribor
	"9531": 31, // popravka i održavanje motornih vozila
	"9532": 31, // popravka i održavanje motocikala

	"4726": 32, // proizvodi od duvana

	"5611": 33, // restorani
	"5612": 33, // pokretni ugostiteljski objekti
	"5621": 33, // ketering za događaje
	"5630": 33, // pripremanje i posluživanje pića

	"4763": 34, // sportska oprema
	"9311": 34, // sportski objekti
	"9313": 34, // fitnes centri

	"4764": 35, // igre i igračke

	"4911": 36, // prevoz putnika železnicom
	"4931": 36, // redovni drumski prevoz putnika
	"4932": 36, // povremeni drumski prevoz putnika
	"4933": 36, // prevoz putnika na zahtev vozilom sa vozačem (taksi)

	"6110": 37, // telekomunikacije
	"6120": 37, // preprodaja telekomunikacija
	"6190": 37, // ostale telekomunikacije

	// Deliberately absent: 4711/4712 (supermarkets and other general
	// stores), 4727 (other food, e.g. drugstores), 4725 (drinks), 4730
	// (fuel stations, which sell snacks and coffee), 4776-4779 (mixed).
}

// CodeFor returns the taxonomy code for a specialist activity, or 0.
func CodeFor(activity string) int {
	return activities[activity]
}
