// Package itemexport exports the household's items, as filtered in
// Stavke, to a spreadsheet: one row per item line, with its expense's
// date, shop and receipt, its category and group, who added it, and the
// amount converted to the member's currency at today's NBS middle rate;
// and a second sheet saying what the file holds.
package itemexport

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	ratesvc "sitnis/pkg/services/rates"
	"sitnis/pkg/spreadsheet"
)

// MaxRows is the most items an export holds.
const MaxRows = 100_000

// page is how many items are read at a time.
const page = 1000

// MissingItems names the row of a receipt without items.
const MissingItems = "Stavke nedostaju"

// ErrTooMany means more than MaxRows items match: narrow the filters.
var ErrTooMany = errors.New("too many items to export")

// Items lists the household's items; *repositories/expenses.Repository
// implements it.
type Items interface {
	ListItems(ctx context.Context, householdID pgtype.UUID, f models.ItemFilter, limit, offset int) ([]models.ListedItem, models.Totals, error)
}

// Categories lists the household's categories and their groups;
// *repositories/categories.Repository implements it.
type Categories interface {
	List(ctx context.Context, householdID pgtype.UUID) ([]models.Category, error)
	Groups(ctx context.Context, householdID pgtype.UUID) ([]models.CategoryGroup, error)
}

// Households reads a household with its members;
// *repositories/households.Repository implements it.
type Households interface {
	Get(ctx context.Context, id pgtype.UUID) (models.Household, error)
}

// Users reads a user (their name and currency);
// *repositories/users.Repository implements it.
type Users interface {
	GetByID(ctx context.Context, id pgtype.UUID) (models.User, error)
}

// Rates gives the exchange rate list in effect on a day;
// *services/rates.Service implements it.
type Rates interface {
	On(ctx context.Context, day time.Time) (models.RateList, error)
}

// Service exports items.
type Service struct {
	items      Items
	categories Categories
	households Households
	users      Users
	rates      Rates
	loc        *time.Location
	now        func() time.Time
}

// New creates the service; times are written in loc (Belgrade).
func New(items Items, categories Categories, households Households, users Users, rates Rates, loc *time.Location) *Service {
	return &Service{items: items, categories: categories, households: households, users: users, rates: rates, loc: loc, now: time.Now}
}

// File is an export ready to send.
type File struct {
	Name        string
	ContentType string
	Rows        int
	Data        []byte
}

// Export writes the household's items matching f in the format, amounts
// also converted to currency (empty: the member's own).
func (s *Service) Export(ctx context.Context, sc models.Scope, f models.ItemFilter, format spreadsheet.Format, currency string) (File, error) {
	f.ViewerID = sc.UserID
	items, err := s.list(ctx, sc.HouseholdID, f)
	if err != nil {
		return File{}, err
	}

	user, err := s.users.GetByID(ctx, sc.UserID)
	if err != nil {
		return File{}, err
	}

	to := cmp.Or(currency, user.Currency, models.DefaultCurrency)

	household, err := s.households.Get(ctx, sc.HouseholdID)
	if err != nil {
		return File{}, err
	}

	cats, err := s.categories.List(ctx, sc.HouseholdID)
	if err != nil {
		return File{}, err
	}

	groups, err := s.categories.Groups(ctx, sc.HouseholdID)
	if err != nil {
		return File{}, err
	}

	book := ratesvc.NewBook(ctx, s.rates.On)
	b := builder{
		loc: s.loc, now: s.now(), to: to, book: book, conv: book.Converter(to, ratesvc.Day(s.now())),
		shared:    len(household.Members) > 1,
		byMember:  f.OwnerID.Valid,
		household: household,
		category:  map[pgtype.UUID]models.Category{},
		group:     map[pgtype.UUID]models.CategoryGroup{},
	}
	for _, c := range cats {
		b.category[c.ID] = c
	}
	for _, g := range groups {
		b.group[g.ID] = g
	}

	itemsSheet := b.items(items)
	if err := b.book.Err(); err != nil {
		return File{}, err
	}
	info := b.info(f, user, len(items), cats, groups)

	var buf bytes.Buffer
	if err := spreadsheet.Write(&buf, format, itemsSheet, info); err != nil {
		return File{}, err
	}

	return File{
		Name:        fmt.Sprintf("sitnis-stavke-%s.%s", s.now().In(s.loc).Format(time.DateOnly), format),
		ContentType: format.ContentType(),
		Rows:        len(items),
		Data:        buf.Bytes(),
	}, nil
}

// list reads every matching item, a page at a time.
func (s *Service) list(ctx context.Context, householdID pgtype.UUID, f models.ItemFilter) ([]models.ListedItem, error) {
	var out []models.ListedItem
	for {
		batch, totals, err := s.items.ListItems(ctx, householdID, f, page, len(out))
		if err != nil {
			return nil, err
		}

		total := totals.Count

		if total > MaxRows {
			return nil, ErrTooMany
		}

		out = append(out, batch...)
		if len(batch) < page || len(out) >= total {
			return out, nil
		}
	}
}

// builder turns items into the sheets.
type builder struct {
	loc *time.Location
	now time.Time
	to  string
	// conv converts amounts (see services/rates.Converter); failed is
	// whether one couldn't be.
	book   *ratesvc.Book
	conv   *ratesvc.Converter
	failed bool
	shared bool
	// byMember: the items are one member's, with their part of each line
	// (models.ListedItem.Portion), which differs on split bills.
	byMember  bool
	household models.Household
	category  map[pgtype.UUID]models.Category
	group     map[pgtype.UUID]models.CategoryGroup
}

var sources = map[models.CategorySource]string{
	models.CategoryByUser:      "Ručno",
	models.CategoryByLearning:  "Naučeno",
	models.CategoryByPriceList: "Cenovnik",
	models.CategoryByShop:      "Delatnost prodavca",
}

// items is the sheet of items.
func (b *builder) items(items []models.ListedItem) spreadsheet.Sheet {
	cols := []spreadsheet.Column{
		{Title: "Datum", Kind: spreadsheet.Date},
		{Title: "Vreme", Kind: spreadsheet.Time},
		{Title: "Prodavac", Width: 26},
		{Title: "PIB", Width: 11},
		{Title: "Lokacija", Width: 28},
		{Title: "Stavka", Width: 34},
		{Title: "Barkod", Width: 15},
		{Title: "Količina", Kind: spreadsheet.Number, Decimals: 3, Width: 9},
		{Title: "Jedinična cena", Kind: spreadsheet.Number, Decimals: 2},
		{Title: "Iznos", Kind: spreadsheet.Number, Decimals: 2},
		{Title: "Valuta", Width: 7},
		{Title: "Iznos u " + b.to, Kind: spreadsheet.Number, Decimals: 2},
	}
	if b.byMember {
		cols = append(cols, spreadsheet.Column{Title: "Deo u " + b.to, Kind: spreadsheet.Number, Decimals: 2})
	}
	cols = append(cols,
		spreadsheet.Column{Title: "Kategorija", Width: 28},
		spreadsheet.Column{Title: "Grupa", Width: 22},
	)
	if b.shared {
		cols = append(cols, spreadsheet.Column{Title: "Član", Width: 18}, spreadsheet.Column{Title: "Uneo/la", Width: 18})
	}
	cols = append(cols,
		spreadsheet.Column{Title: "Razvrstano", Width: 14},
		spreadsheet.Column{Title: "Broj računa", Width: 24},
	)

	sheet := spreadsheet.Sheet{Name: "Stavke", Columns: cols, Filter: true, FreezeHeader: true}
	for _, it := range items {
		at := it.IssuedAt.In(b.loc)
		amount := major(int64(it.Total), it.Currency)

		var quantity, unit any
		if it.Quantity > 0 {
			quantity = float64(it.Quantity) / 1000
			unit = math.Round(amount/(float64(it.Quantity)/1000)*10000) / 10000
		}

		name, category, group := it.Name, "", ""
		if it.Missing {
			// A receipt without items: its whole total, in its group.
			name, group = MissingItems, it.GroupName
		} else {
			category, group = b.categoryOf(it.Item)
		}

		row := []any{
			at, at, text(it.Merchant.Name), text(it.Merchant.TaxID), text(it.Merchant.Location),
			text(name), text(it.GTIN), quantity, unit, amount, it.Currency,
			b.convert(int64(it.Total), it.Currency, it.IssuedAt),
		}
		if b.byMember {
			part := it.Total
			if it.Portion != nil {
				part = *it.Portion
			}
			row = append(row, b.convert(int64(part), it.Currency, it.IssuedAt))
		}
		row = append(row, text(category), text(group))
		if b.shared {
			added := ""
			if it.AddedBy.Valid {
				added = b.member(it.AddedBy)
			}
			row = append(row, b.member(it.OwnerID), added)
		}
		row = append(row, text(sources[it.CategorySource]), text(it.InvoiceNumber))

		sheet.Rows = append(sheet.Rows, row)
	}

	return sheet
}

// categoryOf names the item's category and its group.
func (b *builder) categoryOf(it models.Item) (string, string) {
	if !it.CategoryID.Valid {
		return "", ""
	}

	c, ok := b.category[it.CategoryID]
	if !ok {
		return it.CategoryName, ""
	}

	return c.Name, b.group[c.GroupID].Name
}

// member names a member, or a former one.
func (b *builder) member(id pgtype.UUID) string {
	for _, m := range b.household.Members {
		if m.UserID == id {
			return m.DisplayName
		}
	}

	return "Bivši član"
}

// convert gives an amount spent at at in the export's currency (see
// services/rates.Converter), nil without a rate.
func (b *builder) convert(amount int64, from string, at time.Time) any {
	v, ok := b.conv.Convert(amount, from, ratesvc.Day(at))
	if !ok {
		b.failed = true
		return nil
	}

	return major(v, b.to)
}

// info is the sheet saying what the export holds.
func (b *builder) info(f models.ItemFilter, user models.User, count int, cats []models.Category, groups []models.CategoryGroup) spreadsheet.Sheet {
	var rows [][]any
	add := func(label, value string) { rows = append(rows, []any{label, value}) }

	add("Izvezeno", b.now.In(b.loc).Format("2.1.2006. u 15:04"))
	add("Izvezao/la", user.DisplayName)
	add("Domaćinstvo", b.household.Name)
	add("Stavki", fmt.Sprint(count))

	filters := b.filters(f, cats, groups)
	if len(filters) == 0 {
		add("Filteri", "nijedan, sve stavke")
	}
	for _, fl := range filters {
		add(fl[0], fl[1])
	}

	add("Preračunato u", b.to)
	first, last := b.conv.First, b.conv.Last
	switch {
	case last == nil && b.failed:
		add("Kursna lista", "nije dostupna; iznosi u drugim valutama nisu preračunati")
	case last == nil:
	default:
		kursevi := "Kursevi"
		if first.Date.Equal(last.Date) {
			add("Kursna lista", fmt.Sprintf("NBS br. %d od %s, srednji kurs", last.No, last.Date.Format("2.1.2006.")))
		} else {
			how := "u dinarima po srednjem kursu NBS na dan kupovine svake stavke"
			if b.to != models.DefaultCurrency {
				how += ", a u " + b.to + " po današnjem"
			}
			add("Kursna lista", fmt.Sprintf("%s; liste od %s do %s", how, first.Date.Format("2.1.2006."), last.Date.Format("2.1.2006.")))
			kursevi = fmt.Sprintf("Kursevi %s", last.Date.Format("2.1.2006."))
		}

		var used []string
		for _, cur := range slices.Sorted(maps.Keys(b.conv.Used)) {
			for _, c := range []string{cur, b.to} {
				if r, ok := last.Rates[c]; ok && c != models.DefaultCurrency {
					used = append(used, fmt.Sprintf("%d %s = %s RSD", r.Unit, c, strings.Replace(r.Middle.FloatString(4), ".", ",", 1)))
				}
			}
		}
		if len(used) > 0 {
			add(kursevi, strings.Join(slices.Compact(used), " · "))
		}
		if b.failed {
			add("Nepreračunato", "za neke stavke nije bilo kursa; ostale su bez iznosa u "+b.to)
		}
	}
	add("Napomena", "Datumi i vremena su po beogradskom vremenu. Iznosi su sa računa, bez zaokruživanja.")

	return spreadsheet.Sheet{
		Name:    "O izvozu",
		Columns: []spreadsheet.Column{{Title: "Šta", Width: 18}, {Title: "Vrednost", Width: 70}},
		Rows:    rows,
	}
}

// filters describes the filters in words, label and value.
func (b *builder) filters(f models.ItemFilter, cats []models.Category, groups []models.CategoryGroup) [][2]string {
	var out [][2]string
	add := func(label, value string) { out = append(out, [2]string{label, value}) }
	day := func(t time.Time) string { return t.In(b.loc).Format("2.1.2006.") }

	switch {
	case !f.From.IsZero() && !f.To.IsZero():
		add("Period", day(f.From)+" – "+day(f.To.Add(-time.Nanosecond)))
	case !f.From.IsZero():
		add("Period", "od "+day(f.From))
	case !f.To.IsZero():
		add("Period", "do "+day(f.To.Add(-time.Nanosecond)))
	}

	if f.Query != "" {
		add("Naziv sadrži", f.Query)
	}
	if f.Merchant != "" {
		add("Prodavac sadrži", f.Merchant)
	}
	if f.TaxID != "" {
		add("PIB", f.TaxID)
	}

	if len(f.CategoryIDs) > 0 || len(f.GroupIDs) > 0 || f.Uncategorized {
		add("Kategorije", b.categoryFilter(f, cats, groups))
	}

	if len(f.Sources) > 0 {
		var names []string
		for _, src := range f.Sources {
			names = append(names, sources[src])
		}
		add("Razvrstano", strings.Join(names, ", "))
	}

	if f.MinTotal != nil {
		add("Iznos od", f.MinTotal.String())
	}
	if f.MaxTotal != nil {
		add("Iznos do", f.MaxTotal.String())
	}
	if f.Currency != "" {
		add("Valuta", f.Currency)
	}
	if f.OwnerID.Valid {
		add("Član", b.member(f.OwnerID))
	}
	if f.Bookmarked {
		add("Obeleženi", "samo obeleženi troškovi")
	}

	return out
}

// categoryFilter names the categories asked for: a group when they are
// exactly its categories.
func (b *builder) categoryFilter(f models.ItemFilter, cats []models.Category, groups []models.CategoryGroup) string {
	var parts []string

	asked := map[pgtype.UUID]bool{}
	for _, id := range f.CategoryIDs {
		asked[id] = true
	}

	for _, g := range groups {
		var in []pgtype.UUID
		for _, c := range cats {
			if c.GroupID == g.ID {
				in = append(in, c.ID)
			}
		}

		if len(in) > 0 && len(in) == len(asked) && !slices.ContainsFunc(in, func(id pgtype.UUID) bool { return !asked[id] }) {
			parts = append(parts, "grupa "+g.Name)
			clear(asked)

			break
		}
	}

	for _, c := range cats {
		if asked[c.ID] {
			parts = append(parts, c.Name)
		}
	}

	for _, g := range groups {
		if slices.Contains(f.GroupIDs, g.ID) {
			parts = append(parts, "grupa "+g.Name)
		}
	}

	if f.Uncategorized {
		parts = append(parts, "bez kategorije")
	}

	return strings.Join(parts, ", ")
}

// major is an amount in minor units as a number in its currency.
func major(minor int64, currency string) float64 {
	return float64(minor) / math.Pow10(models.MinorUnits(currency))
}

// text is a cell: nil for an empty string, so the cell stays empty.
func text(s string) any {
	if s == "" {
		return nil
	}

	return s
}
