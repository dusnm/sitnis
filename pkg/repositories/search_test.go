package repositories_test

import (
	"context"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories/expenses"
	ratesrepo "sitnis/pkg/repositories/rates"
)

func TestSearch(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		u, stranger := newUser(t, ctx, tx, "search"), newUser(t, ctx, tx, "search-other")
		day := func(d int) time.Time { return time.Date(2026, 11, d, 10, 0, 0, 0, time.UTC) }

		var group, category pgtype.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO category_groups (household_id, name) VALUES ($1, 'Đački pribor') RETURNING id`, u.ID).Scan(&group); err != nil {
			t.Fatal(err)
		}

		if err := tx.QueryRow(ctx, `INSERT INTO categories (household_id, name, group_id) VALUES ($1, 'Čokolade', $2) RETURNING id`, u.ID, group).Scan(&category); err != nil {
			t.Fatal(err)
		}

		insert := func(owner models.User, merchant string, d int, names ...string) {
			t.Helper()
			e := models.Expense{ID: models.NewID(), IssuedAt: day(d), Currency: "RSD", Merchant: merchant}
			for _, n := range names {
				e.Items = append(e.Items, models.Item{Name: n, Quantity: 1000, Total: 100})
				e.Total += 100
			}

			if err := repo.Insert(ctx, sc(owner), e); err != nil {
				t.Fatal(err)
			}
		}

		insert(u, "MAXI DOO", 1, "ČOKOLADA MILKA 100G", "MLEKO 2,8%")
		insert(u, "MAXI DOO", 3, "ČOKOLADA MILKA 100G")
		insert(u, "Maxim pekara", 5, "Kifla")
		insert(u, "DJAK DOO", 2, "Sveska")
		insert(stranger, "MAXI DOO", 9, "ČOKOLADA STRANGER")

		names := func(list []models.SearchName) []string {
			out := []string{}
			for _, n := range list {
				out = append(out, n.Name)
			}

			return out
		}

		res, err := repo.Search(ctx, u.ID, models.SearchFilter{Text: "maxi"}, 5)
		if err != nil {
			t.Fatal(err)
		}

		// The most used first; another household's expenses don't count.
		if got := names(res.Merchants); len(got) != 2 || got[0] != "MAXI DOO" || got[1] != "Maxim pekara" {
			t.Fatalf("merchants = %v", got)
		}

		if m := res.Merchants[0]; m.Count != 2 || !m.LastAt.Equal(day(3)) {
			t.Fatalf("MAXI DOO = %+v", m)
		}

		// Without diacritics: c finds Č, in items and categories.
		res, err = repo.Search(ctx, u.ID, models.SearchFilter{Text: "cokolad"}, 5)
		if err != nil {
			t.Fatal(err)
		}

		if got := names(res.Items); len(got) != 1 || got[0] != "ČOKOLADA MILKA 100G" || res.Items[0].Count != 2 {
			t.Fatalf("items = %+v", res.Items)
		}

		if len(res.Categories) != 1 || res.Categories[0].ID != category || res.Categories[0].GroupID != group || res.Categories[0].GroupName != "Đački pribor" {
			t.Fatalf("categories = %+v", res.Categories)
		}

		// dj finds Đ, and a typed Đ finds DJ.
		res, err = repo.Search(ctx, u.ID, models.SearchFilter{Text: "djack"}, 5)
		if err != nil || len(res.Groups) != 1 || res.Groups[0].ID != group {
			t.Fatalf("groups = %+v, %v", res.Groups, err)
		}

		res, err = repo.Search(ctx, u.ID, models.SearchFilter{Text: "Đak"}, 5)
		if err != nil || len(names(res.Merchants)) != 1 || res.Merchants[0].Name != "DJAK DOO" {
			t.Fatalf("Đak merchants = %+v, %v", res.Merchants, err)
		}

		// % is a letter, not a wildcard; the limit holds.
		res, err = repo.Search(ctx, u.ID, models.SearchFilter{Text: "8%"}, 5)
		if err != nil || len(res.Items) != 1 || res.Items[0].Name != "MLEKO 2,8%" {
			t.Fatalf("8%% items = %+v, %v", res.Items, err)
		}

		res, err = repo.Search(ctx, u.ID, models.SearchFilter{Text: "a"}, 1)
		if err != nil || len(res.Merchants) != 1 || len(res.Items) != 1 {
			t.Fatalf("limit 1 = %+v, %v", res, err)
		}

		// Nothing found is empty lists, not nil.
		res, err = repo.Search(ctx, u.ID, models.SearchFilter{Text: "zzzz"}, 5)
		if err != nil || res.Merchants == nil || res.Items == nil || res.Categories == nil || res.Groups == nil {
			t.Fatalf("nothing = %+v, %v", res, err)
		}
	})
}

func TestSearchAmounts(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		u, stranger := newUser(t, ctx, tx, "search-amt"), newUser(t, ctx, tx, "search-amt-other")
		day := func(d int) time.Time { return time.Date(2026, 11, d, 10, 0, 0, 0, time.UTC) }

		insert := func(owner models.User, merchant, currency string, d int, items ...int64) pgtype.UUID {
			t.Helper()
			e := models.Expense{ID: models.NewID(), IssuedAt: day(d), Currency: currency, Merchant: merchant}
			for i, v := range items {
				e.Items = append(e.Items, models.Item{Name: []string{"Kafa", "Hleb", "Sir"}[i], Quantity: 1000, Total: models.Amount(v)})
				e.Total += models.Amount(v)
			}

			if err := repo.Insert(ctx, sc(owner), e); err != nil {
				t.Fatal(err)
			}

			return e.ID
		}

		big := insert(u, "MAXI DOO", "RSD", 1, 250000, 100000) // 3.500 RSD; Kafa 2.500
		small := insert(u, "LIDL", "RSD", 2, 80000)            // 800 RSD
		euro := insert(u, "Café Wien", "EUR", 3, 3200)         // 32 EUR
		insert(stranger, "MAXI DOO", "RSD", 4, 900000)

		v := func(x int64) *int64 { return &x }
		ids := func(res models.SearchResults) []pgtype.UUID {
			out := []pgtype.UUID{}
			for _, e := range res.Expenses {
				out = append(out, e.ID)
			}
			return out
		}

		// Over 3.000 dinars, or over 25,60 euros: newest first.
		over := models.SearchFilter{Priced: true, Amounts: []models.AmountRange{{Currency: "RSD", Min: v(300001)}, {Currency: "EUR", Min: v(2561)}}}
		res, err := repo.Search(ctx, u.ID, over, 5)
		if err != nil {
			t.Fatal(err)
		}
		if got := ids(res); len(got) != 2 || got[0] != euro || got[1] != big {
			t.Fatalf("over 3000 = %+v", res.Expenses)
		}
		if res.Expenses[1].Total != 350000 || res.Expenses[0].Currency != "EUR" {
			t.Fatalf("expense fields = %+v", res.Expenses)
		}
		// Items over 3.000 dinars: Kafa (32 €) only; MAXI's lines are 2.500 and 1.000.
		if len(res.Items) != 1 || res.Items[0].Name != "Kafa" || res.Items[0].Count != 1 {
			t.Fatalf("items over 3000 = %+v", res.Items)
		}
		// Without words, no categories or groups.
		if len(res.Merchants) != 2 || len(res.Categories) != 0 || len(res.Groups) != 0 {
			t.Fatalf("merchants over 3000 = %+v", res)
		}

		// Up to 1.000 dinars, with words: a receipt whose item matches.
		under := models.SearchFilter{Text: "hleb", Priced: true, Amounts: []models.AmountRange{{Currency: "RSD", Max: v(100000)}}}
		res, err = repo.Search(ctx, u.ID, under, 5)
		if err != nil || len(res.Expenses) != 0 || len(res.Items) != 1 || res.Items[0].Name != "Hleb" {
			t.Fatalf("hleb ≤1000 = %+v, %v", res, err)
		}
		under.Text = "lidl"
		res, err = repo.Search(ctx, u.ID, under, 5)
		if got := ids(res); err != nil || len(got) != 1 || got[0] != small {
			t.Fatalf("lidl ≤1000 = %+v, %v", res.Expenses, err)
		}

		// An amount no currency could hold finds nothing.
		res, err = repo.Search(ctx, u.ID, models.SearchFilter{Priced: true}, 5)
		if err != nil || len(res.Expenses) != 0 || len(res.Merchants) != 0 || len(res.Items) != 0 {
			t.Fatalf("no ranges = %+v, %v", res, err)
		}

		cur, err := repo.Currencies(ctx, u.ID)
		if err != nil || len(cur) != 2 || cur[0] != "EUR" || cur[1] != "RSD" {
			t.Fatalf("currencies = %v, %v", cur, err)
		}
	})
}

// A receipt in another currency converts at the NBS list of its own day:
// a newer list doesn't change what it matches.
func TestSearchConverted(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		rates := ratesrepo.New(tx)
		u := newUser(t, ctx, tx, "search-conv")
		day := func(d int) time.Time { return time.Date(2099, 1, d, 10, 0, 0, 0, time.UTC) }

		list := func(d int, usd, eur int64) {
			t.Helper()
			l := models.RateList{No: d, Date: time.Date(2099, 1, d, 0, 0, 0, 0, time.UTC), Rates: map[string]models.Rate{
				"USD": {Unit: 1, Middle: big.NewRat(usd, 1)}, "EUR": {Unit: 1, Middle: big.NewRat(eur, 1)},
			}}
			if err := rates.Save(ctx, l, time.Time{}, false); err != nil {
				t.Fatal(err)
			}
		}
		list(5, 100, 117)
		list(8, 110, 118)

		insert := func(d int) pgtype.UUID {
			t.Helper()
			e := models.Expense{ID: models.NewID(), IssuedAt: day(d), Currency: "USD", Merchant: "Shop", Total: 1000,
				Items: []models.Item{{Name: "Kafa", Quantity: 1000, Total: 1000}}}
			if err := repo.Insert(ctx, sc(u), e); err != nil {
				t.Fatal(err)
			}
			return e.ID
		}
		older := insert(6) // 10 USD at 100: 1.000 RSD
		newer := insert(9) // 10 USD at 110: 1.100 RSD

		found := func(r models.ConvertedRange) []pgtype.UUID {
			t.Helper()
			res, err := repo.Search(ctx, u.ID, models.SearchFilter{Priced: true, Converted: []models.ConvertedRange{r}}, 5)
			if err != nil {
				t.Fatal(err)
			}
			out := []pgtype.UUID{}
			for _, e := range res.Expenses {
				out = append(out, e.ID)
			}
			return out
		}
		rat := func(n, d int64) *big.Rat { return big.NewRat(n, d) }

		// Bounds in dinars; each receipt at its own day's list.
		for _, c := range []struct {
			name string
			r    models.ConvertedRange
			want []pgtype.UUID
		}{
			{"rounds to 1.000 dinars", models.ConvertedRange{Currency: "USD", Lo: rat(1999, 2), Hi: rat(2001, 2), HiOpen: true}, []pgtype.UUID{older}},
			{"rounds to 1.100 dinars", models.ConvertedRange{Currency: "USD", Lo: rat(2199, 2), Hi: rat(2201, 2), HiOpen: true}, []pgtype.UUID{newer}},
			{"over 1.000 dinars", models.ConvertedRange{Currency: "USD", Lo: rat(1000, 1), LoOpen: true}, []pgtype.UUID{newer}},
			{"1.000 dinars and over", models.ConvertedRange{Currency: "USD", Lo: rat(1000, 1)}, []pgtype.UUID{newer, older}},
			{"1.000,01 dinars and over", models.ConvertedRange{Currency: "USD", Lo: rat(100001, 100)}, []pgtype.UUID{newer}},
			{"under 1.100 dinars", models.ConvertedRange{Currency: "USD", Hi: rat(1100, 1), HiOpen: true}, []pgtype.UUID{older}},
			{"in euros' currency: none", models.ConvertedRange{Currency: "EUR", Lo: rat(0, 1)}, []pgtype.UUID{}},
		} {
			if got := found(c.r); !slices.Equal(got, c.want) {
				t.Errorf("%s: found %v, want %v", c.name, got, c.want)
			}
		}
	})
}

// Names match the Serbian way: in either script, without diacritics, in
// any form of their words and any order, and still by parts of words.
func TestSerbianMatching(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		repo := expenses.New(tx)
		u := newUser(t, ctx, tx, "serbian")
		day := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

		insert := func(merchant string, names ...string) {
			t.Helper()
			e := models.Expense{ID: models.NewID(), IssuedAt: day, Currency: "RSD", Merchant: merchant}
			for _, n := range names {
				e.Items = append(e.Items, models.Item{Name: n, Quantity: 1000, Total: 100})
				e.Total += 100
			}

			if err := repo.Insert(ctx, sc(u), e); err != nil {
				t.Fatal(err)
			}
		}

		insert("АПОТЕКА БЕОГРАД", "ЈАЈА 10/1", "Џем од шљива")
		insert("LIDL SRBIJA KD", "Mlevena kafa 200g", "COKOL.MLECNA 100G", "Skyr jogurt natur/KOM/0144376")
		insert("Pekara Đurđa", "Kifla sa sirom")

		items := func(q string) []string {
			t.Helper()
			res, err := repo.Search(ctx, u.ID, models.SearchFilter{Text: q}, 10)
			if err != nil {
				t.Fatal(err)
			}

			out := []string{}
			for _, n := range res.Items {
				out = append(out, n.Name)
			}

			slices.Sort(out)

			return out
		}

		for q, want := range map[string][]string{
			"jaje":        {"ЈАЈА 10/1"},                     // Cyrillic, another form
			"jaja":        {"ЈАЈА 10/1"},                     // Latin for Cyrillic
			"džem šljive": {"Џем од шљива"},                  // both words, another form
			"dzem":        {"Џем од шљива"},                  // without diacritics
			"kafe mlev":   {"Mlevena kafa 200g"},             // another order, a word begun
			"mlecne":      {"COKOL.MLECNA 100G"},             // glued by a dot
			"natur":       {"Skyr jogurt natur/KOM/0144376"}, // glued by slashes
			"gurt":        {"Skyr jogurt natur/KOM/0144376"}, // a part of a word
			"kafa sir":    {},                                // every word, not any
			"sir":         {"Kifla sa sirom"},                // sirom is a form of sir
			"ki":          {"Kifla sa sirom"},                // two letters: a word's start
			"fl":          {},                                // but not inside a word
		} {
			if got := items(q); !slices.Equal(got, want) {
				t.Errorf("items %q = %v, want %v", q, got, want)
			}
		}

		res, err := repo.Search(ctx, u.ID, models.SearchFilter{Text: "apoteke"}, 10)
		if err != nil || len(res.Merchants) != 1 || res.Merchants[0].Name != "АПОТЕКА БЕОГРАД" {
			t.Fatalf("apoteke merchants = %+v, %v", res.Merchants, err)
		}

		res, err = repo.Search(ctx, u.ID, models.SearchFilter{Text: "djurdja"}, 10)
		if err != nil || len(res.Merchants) != 1 || res.Merchants[0].Name != "Pekara Đurđa" {
			t.Fatalf("djurdja merchants = %+v, %v", res.Merchants, err)
		}

		// The lists' filters match the same way.
		listed, _, err := repo.ListItems(ctx, u.ID, models.ItemFilter{Query: "jaje"}, 10, 0)
		if err != nil || len(listed) != 1 || listed[0].Name != "ЈАЈА 10/1" {
			t.Fatalf("items jaje = %+v, %v", listed, err)
		}

		list, _, err := repo.List(ctx, u.ID, models.ExpenseFilter{Merchant: "apoteka beograd"})
		if err != nil || len(list) != 1 || list[0].Merchant != "АПОТЕКА БЕОГРАД" {
			t.Fatalf("expenses apoteka = %+v, %v", list, err)
		}

		list, _, err = repo.List(ctx, u.ID, models.ExpenseFilter{Query: "kafe"})
		if err != nil || len(list) != 1 || list[0].Merchant != "LIDL SRBIJA KD" {
			t.Fatalf("expenses kafe = %+v, %v", list, err)
		}
	})
}

// sitnis_fold, in the database, folds as foldText does in Go: what was
// typed and the names it is looked for in must come out the same.
func TestFoldMatchesGo(t *testing.T) {
	withTx(t, func(ctx context.Context, tx pgx.Tx) {
		for in, want := range map[string]string{
			"ЧОКОЛАДА Млечна":  "COKOLADA Mlecna",
			"Љубав Њива Џем":   "Ljubav Njiva Dzem",
			"ЂАК ћевап":        "DjAK cevap",
			"Đak đon ČĆŽŠčćžš": "Djak djon CCZScczs",
			"Milka 100g 2,8%":  "Milka 100g 2,8%",
		} {
			var got string
			if err := tx.QueryRow(ctx, `SELECT sitnis_fold($1)`, in).Scan(&got); err != nil {
				t.Fatal(err)
			}

			if got != want {
				t.Errorf("sitnis_fold(%q) = %q, want %q", in, got, want)
			}
		}
	})
}
