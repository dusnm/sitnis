package budgets

import (
	"testing"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
)

func TestRequestValidate(t *testing.T) {
	id := dto.FormatID(models.NewID())
	ok := Request{Amount: 8000000, Currency: "RSD", StartDay: 15, Shares: []Share{{GroupID: id, Share: 10000}}}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid: %v", err)
	}

	for name, r := range map[string]Request{
		"no amount":    {Currency: "RSD"},
		"negative":     {Amount: -1, Currency: "RSD"},
		"too much":     {Amount: maxAmount + 1, Currency: "RSD"},
		"currency":     {Amount: 1, Currency: "JPY"},
		"start day 29": {Amount: 1, Currency: "RSD", StartDay: 29},
		"bad group ID": {Amount: 1, Currency: "RSD", Shares: []Share{{GroupID: "x", Share: 10000}}},
		"start day -1": {Amount: 1, Currency: "RSD", StartDay: -1},
	} {
		if r.Validate() == nil {
			t.Errorf("%s: valid", name)
		}
	}

	// Left out, the month starts on the 1st and the split stays.
	if m := (Request{Amount: 1, Currency: "RSD"}).Model(); m.StartDay != 1 || m.Shares != nil {
		t.Fatalf("Model = %+v", m)
	}
}
