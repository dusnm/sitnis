package pdfreport

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"sitnis/pkg/models"
)

func TestNumber(t *testing.T) {
	cases := []struct {
		v        int64
		decimals int
		want     string
	}{
		{0, 2, "0,00"},
		{5, 2, "0,05"},
		{345600, 2, "3.456,00"},
		{-123456789, 2, "-1.234.567,89"},
		{100000, 0, "100.000"},
		{1500, 3, "1,500"},
	}

	for _, c := range cases {
		if got := Number(c.v, c.decimals); got != c.want {
			t.Errorf("Number(%d, %d) = %q, want %q", c.v, c.decimals, got, c.want)
		}
	}

	if got := Money(345600, "RSD"); got != "3.456,00 RSD" {
		t.Errorf("Money = %q", got)
	}

	if got := Money(1200, "JPY"); got != "1.200 JPY" {
		t.Errorf("Money JPY = %q", got)
	}
}

func TestQuantityPercentMonth(t *testing.T) {
	for q, want := range map[models.Quantity]string{1000: "1", 1500: "1,5", 250: "0,25", 12345: "12,345"} {
		if got := Quantity(q); got != want {
			t.Errorf("Quantity(%d) = %q, want %q", q, got, want)
		}
	}

	if got := Percent(0.1234, true); got != "+12,3 %" {
		t.Errorf("Percent = %q", got)
	}

	if got := Percent(-0.05, true); got != "-5,0 %" {
		t.Errorf("Percent = %q", got)
	}

	if got := MonthName(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)); got != "novembar 2026." {
		t.Errorf("MonthName = %q", got)
	}
}

// fixture is a month with enough receipts to span several pages.
func fixture() Data {
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	d := Data{
		Month: month, Title: "Domaćinstvo Đorđević", Currency: "RSD",
		Generated: time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC),
		Total:     4567890, PreviousTotal: 4012345, Count: 31,
		Groups: []CategoryLine{
			{"Namirnice", 2345600, 2100000}, {"Higijena i kućna hemija", 456700, 512000},
			{"Računi i komunalije", 890000, 880000}, {"Nekategorizovano", 12345, 0},
		},
		Categories: []CategoryLine{
			{"Hrana i piće", 2345600, 2100000}, {"Higijena i kozmetika", 456700, 512000},
			{"Režije", 890000, 880000}, {"Nekategorizovano", 12345, 0},
		},
		Merchants: []MerchantLine{{"Maxi", 1234500, 9}, {"Lidl Srbija KD", 987600, 6}, {"Elektroprivreda Srbije", 890000, 1}},
		Members:   []MemberLine{{"Milica Đorđević", 3000000}, {"Žarko Čolić", 1567890}},
		TopItems: []TopItem{
			{"Usisivač bez kese 2000 W", "Tehnomanija", month.AddDate(0, 0, 3), 1299900},
		},
		Unconverted: []CurrencyAmount{{"USD", 1250}},
		RatesNote:   "Iznosi u stranim valutama preračunati su po srednjem kursu NBS br. 230 od 30.11.2026.",
		Installments: []Installment{
			{DueOn: month.AddDate(0, 0, 14), Merchant: "Gigatron", N: 3, Count: 12, Amount: 500000, Fee: 5000, Currency: "RSD"},
			{DueOn: month.AddDate(0, 0, 19), Merchant: "Tehnomanija", N: 1, Count: 4, Amount: 2500000, Currency: "RSD"},
		},
	}

	for i := range 30 {
		e := Expense{
			IssuedAt: month.AddDate(0, 0, i), Merchant: "Maxi", Location: "Bulevar oslobođenja 12, Novi Sad",
			Member: "Žarko Čolić", Currency: "RSD",
		}

		for j := range 6 + i%5 {
			it := Item{
				Name:     fmt.Sprintf("Čokolada sa lešnikom i šumskim voćem %d/kom veoma dugačak naziv artikla", j),
				Category: "Hrana i piće", Quantity: models.Quantity(1000 + 250*j), Total: int64(15999 + 1000*j),
			}
			if j == 2 {
				it.Category = ""
			}
			e.Items = append(e.Items, it)
			e.Total += it.Total
		}

		if i == 4 {
			e.Total += 5000 // Items short of the total.
		}

		if i == 7 {
			e.AddedBy = "Milica Đorđević" // For Žarko.
		}

		d.Expenses = append(d.Expenses, e)
	}

	d.Expenses = append(d.Expenses, Expense{
		IssuedAt: month.AddDate(0, 0, 29), Merchant: "Hotel na Zlatiboru", Total: 12000, Currency: "EUR",
		Converted: 1406120, HasConverted: true,
	}, Expense{
		IssuedAt: month.AddDate(0, 0, 29), Merchant: "Pijaca Zeleni venac", Total: 235000, Currency: "RSD", Group: "Namirnice",
	}, Expense{
		IssuedAt: month.AddDate(0, 0, 19), Merchant: "Tehnomanija", Total: 10000000, Currency: "RSD", Planned: true, ThisMonth: 2500000,
	})

	return d
}

func TestRender(t *testing.T) {
	var buf bytes.Buffer
	if err := Render(&buf, fixture()); err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
		t.Fatal("not a PDF")
	}

	if out := os.Getenv("PDFREPORT_OUT"); out != "" {
		if err := os.WriteFile(out, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	pdftotext, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not installed; the text isn't checked")
	}

	cmd := exec.Command(pdftotext, "-layout", "-", "-")
	cmd.Stdin = bytes.NewReader(buf.Bytes())
	text, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}

	s := string(text)
	pages := strings.Count(s, "\f")
	for _, want := range []string{
		"Novembar 2026.", "Domaćinstvo Đorđević", "45.678,90 RSD", "+13,8 %",
		"Hrana i piće", "Član: Žarko Čolić", "Član: Žarko Čolić · uneo/la Milica Đorđević", "Troškovi po računima", "Nekategorizovano",
		"Ostatak bez stavki", "120,00 EUR (14.061,20 RSD)", "(nastavak)",
		fmt.Sprintf("strana 1 od %d", pages), fmt.Sprintf("strana %d od %d", pages, pages),
		"Bez kursa, nije u zbiru: 12,50 USD.",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("the PDF's text has no %q", want)
		}
	}

	// Receipts without items: one line, in the group or uncategorized.
	words := strings.Join(strings.Fields(s), " ")
	for _, want := range []string{"Stavke nedostaju Namirnice 2.350,00", "Stavke nedostaju Nekategorizovano 120,00",
		"Rate i čekovi ovog meseca", "Gigatron 3/12 + 50,00 RSD 5.000,00 RSD", "Tehnomanija 1/4 25.000,00 RSD",
		"Na rate, ovog meseca 25.000,00 RSD"} {
		if !strings.Contains(words, want) {
			t.Errorf("the PDF's text has no %q", want)
		}
	}

	// Groups on the first page; categories after the other summaries.
	first, _, _ := strings.Cut(s, "\f")
	if !strings.Contains(first, "Po grupama") || !strings.Contains(first, "Računi i komunalije") {
		t.Error("the first page has no groups")
	}
	if g, c, m := strings.Index(s, "Po grupama"), strings.Index(s, "Po kategorijama"), strings.Index(s, "Najskuplje stavke"); g < 0 || c < m || m < g {
		t.Errorf("sections at %d (groups), %d (top items), %d (categories)", g, m, c)
	}

	if pages < 4 {
		t.Errorf("%d pages, want several", pages)
	}
}

func TestRenderEmpty(t *testing.T) {
	var buf bytes.Buffer
	d := Data{Month: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), Title: "Lični troškovi · Ana", Own: true, Currency: "RSD"}
	if err := Render(&buf, d); err != nil {
		t.Fatal(err)
	}
}
