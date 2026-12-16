package expenses

import (
	"context"
	"math/big"
	"slices"
	"testing"
	"time"

	"sitnis/pkg/models"
	ratesvc "sitnis/pkg/services/rates"
)

// lists: USD is 100 dinars until the 8th of December, 110 from then;
// EUR 117 throughout.
func listOn(_ context.Context, day time.Time) (models.RateList, error) {
	usd := int64(100)
	date := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if !day.Before(time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)) {
		usd, date = 110, time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	}
	return models.RateList{Date: date, Rates: map[string]models.Rate{
		"USD": {Unit: 1, Middle: big.NewRat(usd, 1)}, "EUR": {Unit: 1, Middle: big.NewRat(117, 1)},
	}}, nil
}

// A past USD expense keeps its dinar value once a newer list arrives:
// each day's sum converts at that day's list.
func TestConvertSum(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	part := models.Amount(400)
	sum := models.CurrencySum{Currency: "USD", Count: 2, Total: 2000, Portion: &part, Days: []models.DaySum{
		{Day: day(3), Total: 1000, Portion: &part}, // 10 USD at 100
		{Day: day(10), Total: 1000},                // 10 USD at 110
	}}

	today := day(16)
	got := ConvertSum(ratesvc.NewBook(context.Background(), listOn), today, sum, []string{"RSD", "USD", "EUR", "GBP"})
	if len(got) != 3 {
		t.Fatalf("converted %+v (GBP has no rate: left out)", got)
	}

	if rsd := got[0]; rsd.Currency != "RSD" || rsd.Total != 100000+110000 || rsd.Portion == nil || *rsd.Portion != 40000 {
		t.Fatalf("in RSD %+v", rsd)
	}

	if usd := got[1]; usd.Currency != "USD" || usd.Total != 2000 || *usd.Portion != 400 {
		t.Fatalf("in USD %+v", usd)
	}

	// In euros: the dinar values (2.100 and 400 RSD) at today's 117.
	if eur := got[2]; eur.Currency != "EUR" || eur.Total != 1795 || *eur.Portion != 342 || eur.Matched != nil {
		t.Fatalf("in EUR %+v", eur)
	}

	// Dinars shown in euros: at today's rate, whatever their day.
	rsd := models.CurrencySum{Currency: "RSD", Total: 117000, Days: []models.DaySum{{Day: day(3), Total: 117000}}}
	if got := ConvertSum(ratesvc.NewBook(context.Background(), listOn), today, rsd, []string{"EUR"}); len(got) != 1 || got[0].Total != 1000 {
		t.Fatalf("dinars in EUR %+v", got)
	}
}

func TestTargets(t *testing.T) {
	for _, c := range []struct {
		u    models.User
		want []string
	}{
		{models.User{Currency: "RSD"}, []string{"RSD"}},
		{models.User{Currency: "EUR", SecondaryCurrency: "RSD"}, []string{"RSD", "EUR"}},
		{models.User{Currency: "RSD", SecondaryCurrency: "USD"}, []string{"RSD", "USD"}},
		{models.User{Currency: "EUR", SecondaryCurrency: "USD"}, []string{"RSD", "EUR", "USD"}},
	} {
		if got := targets(c.u); !slices.Equal(got, c.want) {
			t.Errorf("targets(%+v) = %v, want %v", c.u, got, c.want)
		}
	}
}
