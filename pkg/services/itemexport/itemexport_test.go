package itemexport

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/xuri/excelize/v2"

	"sitnis/pkg/models"
	ratesvc "sitnis/pkg/services/rates"
	"sitnis/pkg/spreadsheet"
)

var (
	ana, marko = models.NewID(), models.NewID()
	household  = models.NewID()
	dairy      = models.NewID()
	groceries  = models.NewID()
	belgrade   = func() *time.Location { l, _ := time.LoadLocation("Europe/Belgrade"); return l }()
)

// fakeItems pages through stored items and records the filter it got.
type fakeItems struct {
	stored []models.ListedItem
	total  int // overrides the count when set
	got    models.ItemFilter
	pages  int
}

func (f *fakeItems) ListItems(_ context.Context, _ pgtype.UUID, fl models.ItemFilter, limit, offset int) ([]models.ListedItem, models.Totals, error) {
	f.got, f.pages = fl, f.pages+1
	end := min(offset+limit, len(f.stored))
	return f.stored[offset:end], models.Totals{Count: max(f.total, len(f.stored))}, nil
}

type fakeCats struct{}

func (fakeCats) List(context.Context, pgtype.UUID) ([]models.Category, error) {
	return []models.Category{{ID: dairy, Name: "Mleko i jaja", Code: 1, GroupID: groceries}}, nil
}

func (fakeCats) Groups(context.Context, pgtype.UUID) ([]models.CategoryGroup, error) {
	return []models.CategoryGroup{{ID: groceries, Name: "Namirnice", Code: 1}}, nil
}

type fakeHouseholds struct{ members []models.Member }

func (f fakeHouseholds) Get(context.Context, pgtype.UUID) (models.Household, error) {
	return models.Household{ID: household, Name: "Kod kuće", Members: f.members}, nil
}

type fakeUsers struct{}

func (fakeUsers) GetByID(_ context.Context, id pgtype.UUID) (models.User, error) {
	return models.User{ID: id, DisplayName: "Ana", Currency: "RSD"}, nil
}

type fakeRates struct{ none bool }

func (f fakeRates) On(context.Context, time.Time) (models.RateList, error) {
	if f.none {
		return models.RateList{}, ratesvc.ErrNoRates
	}
	return models.RateList{No: 230, Date: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), Rates: map[string]models.Rate{
		"EUR": {Unit: 1, Middle: big.NewRat(11720, 100)},
	}}, nil
}

func items() []models.ListedItem {
	at := time.Date(2026, 12, 5, 17, 30, 0, 0, time.UTC) // 18:30 in Belgrade
	return []models.ListedItem{
		{
			Item: models.Item{ID: models.NewID(), OwnerID: ana, CategoryID: dairy, Name: "MLEKO 2,8% 1L", Quantity: 2000, Total: 25998,
				GTIN: "08600000000017", CategorySource: models.CategoryByLearning},
			AddedBy:  ana,
			IssuedAt: at, Currency: "RSD", InvoiceNumber: "ABC-1", Merchant: models.Merchant{Name: "Maxi", TaxID: "100000001", Location: "Novi Sad"},
		},
		{
			Item:     models.Item{ID: models.NewID(), OwnerID: marko, Name: "Noćenje", Quantity: 1000, Total: 24100},
			AddedBy:  ana, // for Marko
			IssuedAt: at, Currency: "EUR", Merchant: models.Merchant{Name: "Hotel"},
		},
		{
			Item:     models.Item{ID: models.NewID(), OwnerID: ana, Total: 150000},
			IssuedAt: at, Currency: "RSD", Merchant: models.Merchant{Name: "Pijaca"}, Missing: true, GroupID: groceries, GroupName: "Namirnice",
		},
	}
}

func service(it *fakeItems, members []models.Member, r fakeRates) *Service {
	s := New(it, fakeCats{}, fakeHouseholds{members}, fakeUsers{}, r, belgrade)
	s.now = func() time.Time { return time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC) }
	return s
}

// cell reads a cell of a row read back; trailing empty cells aren't read.
func cell(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

func rows(t *testing.T, data []byte, sheet string) [][]string {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := f.GetRows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestExport(t *testing.T) {
	it := &fakeItems{stored: items()}
	members := []models.Member{{UserID: ana, DisplayName: "Ana"}, {UserID: marko, DisplayName: "Marko"}}
	f := models.ItemFilter{
		From: time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC),
		CategoryIDs: []pgtype.UUID{dairy}, Merchant: "maxi",
	}

	file, err := service(it, members, fakeRates{}).Export(context.Background(), models.Scope{UserID: ana, HouseholdID: household}, f, spreadsheet.XLSX, "")
	if err != nil {
		t.Fatal(err)
	}

	if file.Name != "sitnis-stavke-2026-12-07.xlsx" || file.Rows != 3 || !strings.Contains(file.ContentType, "spreadsheetml") {
		t.Fatalf("file %s, %d rows, %s", file.Name, file.Rows, file.ContentType)
	}
	if it.got.Merchant != "maxi" {
		t.Fatal("the filter wasn't passed on")
	}

	r := rows(t, file.Data, "Stavke")
	if strings.Join(r[0], "|") != "Datum|Vreme|Prodavac|PIB|Lokacija|Stavka|Barkod|Količina|Jedinična cena|Iznos|Valuta|Iznos u RSD|Kategorija|Grupa|Član|Uneo/la|Razvrstano|Broj računa" {
		t.Fatalf("header %v", r[0])
	}

	// Belgrade time; the item's category and group; who; how; the receipt.
	want := []string{"5.12.2026.", "18:30", "Maxi", "100000001", "Novi Sad", "MLEKO 2,8% 1L", "08600000000017", "2.000", "129.99", "259.98", "RSD", "259.98",
		"Mleko i jaja", "Namirnice", "Ana", "Ana", "Naučeno", "ABC-1"}
	if strings.Join(r[1], "|") != strings.Join(want, "|") {
		t.Fatalf("row\n got %v\nwant %v", r[1], want)
	}

	// 241 EUR at 117.20: 28245.20 RSD; uncategorized, entered by hand,
	// by Ana for Marko.
	if cell(r[2], 9) != "241.00" || cell(r[2], 10) != "EUR" || cell(r[2], 11) != "28,245.20" || cell(r[2], 12) != "" ||
		cell(r[2], 14) != "Marko" || cell(r[2], 15) != "Ana" || cell(r[2], 17) != "" {
		t.Fatalf("EUR row %v", r[2])
	}

	// A receipt without items: one row, in its group, without a quantity.
	if cell(r[3], 5) != MissingItems || cell(r[3], 7) != "" || cell(r[3], 8) != "" || cell(r[3], 9) != "1,500.00" ||
		cell(r[3], 12) != "" || cell(r[3], 13) != "Namirnice" {
		t.Fatalf("missing items row %v", r[3])
	}

	info := map[string]string{}
	for _, row := range rows(t, file.Data, "O izvozu")[1:] {
		info[row[0]] = row[1]
	}
	for k, v := range map[string]string{
		"Izvezeno": "7.12.2026. u 10:00", "Domaćinstvo": "Kod kuće", "Stavki": "3", "Period": "1.12.2026. – 31.12.2026.",
		"Prodavac sadrži": "maxi", "Kategorije": "grupa Namirnice", "Preračunato u": "RSD",
		"Kursna lista": "NBS br. 230 od 4.12.2026., srednji kurs", "Kursevi": "1 EUR = 117,2000 RSD",
	} {
		if info[k] != v {
			t.Errorf("O izvozu %q = %q, want %q", k, info[k], v)
		}
	}
}

func TestExportOptions(t *testing.T) {
	ctx, sc := context.Background(), models.Scope{UserID: ana, HouseholdID: household}

	// Alone in the household: no member column. Without rates, other
	// currencies aren't converted, and the info sheet says so.
	file, err := service(&fakeItems{stored: items()}, []models.Member{{UserID: ana}}, fakeRates{none: true}).Export(ctx, sc, models.ItemFilter{}, spreadsheet.XLSX, "")
	if err != nil {
		t.Fatal(err)
	}
	r := rows(t, file.Data, "Stavke")
	if strings.Contains(strings.Join(r[0], "|"), "Član") || cell(r[2], 11) != "" {
		t.Fatalf("header %v, EUR row %v", r[0], r[2])
	}
	info := strings.Join(func() []string {
		var out []string
		for _, row := range rows(t, file.Data, "O izvozu") {
			out = append(out, strings.Join(row, "="))
		}
		return out
	}(), "\n")
	if !strings.Contains(info, "Filteri=nijedan, sve stavke") || !strings.Contains(info, "Kursna lista=nije dostupna") {
		t.Fatalf("info:\n%s", info)
	}

	// Converted to EUR on request; ODS as well.
	file, err = service(&fakeItems{stored: items()}, nil, fakeRates{}).Export(ctx, sc, models.ItemFilter{}, spreadsheet.ODS, "EUR")
	if err != nil || file.Name != "sitnis-stavke-2026-12-07.ods" || !bytes.Contains(file.Data, []byte("mimetype")) {
		t.Fatalf("ods %s, %v", file.Name, err)
	}

	// Pages of a thousand, and a cap.
	many := &fakeItems{}
	for range 2500 {
		many.stored = append(many.stored, items()[0])
	}
	if file, err := service(many, nil, fakeRates{}).Export(ctx, sc, models.ItemFilter{}, spreadsheet.XLSX, ""); err != nil || file.Rows != 2500 || many.pages != 3 {
		t.Fatalf("%d rows over %d pages, %v", file.Rows, many.pages, err)
	}
	if _, err := service(&fakeItems{stored: items(), total: MaxRows + 1}, nil, fakeRates{}).Export(ctx, sc, models.ItemFilter{}, spreadsheet.XLSX, ""); !errors.Is(err, ErrTooMany) {
		t.Fatalf("over the cap: %v", err)
	}
}
