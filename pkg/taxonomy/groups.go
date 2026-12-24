package taxonomy

// Group is one of the default category groups, used only for statistics:
// spending is summed by the groups its categories belong to. Every
// household starts with these (categories.group_id); members can rename
// them, move categories between them, and add or delete their own.
type Group struct {
	Code int
	Name string
	// Categories are the taxonomy codes that start in the group.
	Categories []int
}

// Group codes.
const (
	// MaxGroup is the last group code; they start at 1.
	MaxGroup = 13
	// Other is Ostalo, the group that always exists: a household's own
	// categories start there, and a deleted group's categories move there.
	Other = 13
)

// Groups lists the default groups in code order; Groups[i].Code == i+1.
var Groups = []Group{
	{1, "Namirnice", []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18}},
	{2, "Alkohol i duvan", []int{24, 32}},
	{3, "Higijena i kućna hemija", []int{19, 20, 21}},
	{4, "Deca", []int{22, 23, 35}},
	{5, "Ljubimci", []int{25}},
	{6, "Odeća i obuća", []int{26}},
	{7, "Dom i tehnika", []int{27, 28}},
	{8, "Zdravlje", []int{29}},
	{9, "Obrazovanje i slobodno vreme", []int{30, 34, 39}},
	{10, "Prevoz", []int{31, 36}},
	{11, "Kafići i restorani", []int{33}},
	{12, "Računi i komunalije", []int{37, 38}},
	{Other, "Ostalo", nil},
}

// GroupOf returns the default group of a category code; Other for 0 (a
// household's own category) or an unknown code.
func GroupOf(code int) int {
	for _, g := range Groups {
		for _, c := range g.Categories {
			if c == code {
				return g.Code
			}
		}
	}

	return Other
}

// BudgetShares are a typical household's budget split by default group, in
// percent, indexed by group code (index 0 unused): the split a budget
// starts from when the household has no spending to go by. They add up
// to 100.
var BudgetShares = [MaxGroup + 1]int{
	1:     35, // Namirnice
	2:     1,  // Alkohol i duvan
	3:     5,  // Higijena i kućna hemija
	4:     3,  // Deca
	5:     1,  // Ljubimci
	6:     5,  // Odeća i obuća
	7:     7,  // Dom i tehnika
	8:     5,  // Zdravlje
	9:     4,  // Obrazovanje i slobodno vreme
	10:    10, // Prevoz
	11:    8,  // Kafići i restorani
	12:    15, // Računi i komunalije
	Other: 1,
}
