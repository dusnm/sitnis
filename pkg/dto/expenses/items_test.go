package expenses_test

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/dusnm/sienna"

	"sitnis/pkg/dto/expenses"
	"sitnis/pkg/models"
)

func TestParseItemQuery(t *testing.T) {
	a, b, e := models.NewID(), models.NewID(), models.NewID()
	q := url.Values{
		"category_id":     {a.String(), b.String()},
		"uncategorized":   {"true"},
		"category_source": {"shop", "price_list"},
		"min_total":       {"-500"},
		"max_total":       {"100000"},
		"from":            {"2026-11-01T00:00:00+01:00"},
		"to":              {"2026-12-01T00:00:00+01:00"},
		"q":               {" jogurt "},
		"merchant":        {"dm"},
		"tax_id":          {"100049486"},
		"expense_id":      {e.String()},
		"currency":        {"rsd"},
		"sort":            {"total_desc"},
	}

	f, err := expenses.ParseItemQuery(q)
	if err != nil {
		t.Fatal(err)
	}

	if len(f.CategoryIDs) != 2 || f.CategoryIDs[1] != b || !f.Uncategorized || len(f.Sources) != 2 || f.Sources[0] != models.CategoryByShop ||
		*f.MinTotal != -500 || *f.MaxTotal != 100000 || !f.From.Equal(time.Date(2026, 10, 31, 23, 0, 0, 0, time.UTC)) ||
		f.Query != "jogurt" || f.Merchant != "dm" || f.TaxID != "100049486" || f.ExpenseID != e || f.Currency != "RSD" ||
		f.Sort != models.ItemsTotalDesc {
		t.Fatalf("filter %+v", f)
	}

	// Nothing given: no filters, newest first.
	if f, err := expenses.ParseItemQuery(url.Values{}); err != nil || f.Sort != models.ItemsNewest || f.MinTotal != nil || len(f.CategoryIDs) != 0 {
		t.Fatalf("empty: %+v, %v", f, err)
	}
}

func TestParseItemQueryRefuses(t *testing.T) {
	for param, q := range map[string]url.Values{
		"category_id":     {"category_id": {"food"}},
		"uncategorized":   {"uncategorized": {"maybe"}},
		"category_source": {"category_source": {"bot"}},
		"min_total":       {"min_total": {"12.50"}},
		"max_total":       {"min_total": {"500"}, "max_total": {"100"}},
		"from":            {"from": {"yesterday"}},
		"to":              {"from": {"2026-12-01T00:00:00Z"}, "to": {"2026-11-01T00:00:00Z"}},
		"expense_id":      {"expense_id": {"x"}},
		"currency":        {"currency": {"DINAR"}},
		"sort":            {"sort": {"price"}},
	} {
		_, err := expenses.ParseItemQuery(q)

		var v *sienna.ValidationError
		if !errors.As(err, &v) {
			t.Errorf("%s: %v, want a validation error", param, err)
			continue
		}

		named := false
		for _, f := range v.Fields {
			named = named || f.Parameter == param
		}

		if !named {
			t.Errorf("%s: fields %+v don't name it", param, v.Fields)
		}
	}
}
