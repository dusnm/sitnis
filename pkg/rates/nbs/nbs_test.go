package nbs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	"sitnis/pkg/pricelists/fetch"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}

	return b
}

func TestParse(t *testing.T) {
	list, err := Parse(fixture(t, "srednji-kurs.xml"))
	if err != nil {
		t.Fatal(err)
	}

	if list.No != 230 || !list.Date.Equal(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)) || len(list.Rates) != 35 {
		t.Fatalf("list %d %v, %d rates", list.No, list.Date, len(list.Rates))
	}

	eur := list.Rates["EUR"]
	if eur.Unit != 1 || eur.Middle.Cmp(big.NewRat(11765, 100)) != 0 {
		t.Fatalf("EUR %d %v", eur.Unit, eur.Middle)
	}

	if list.Rates["HUF"].Unit != 100 || list.Rates["JPY"].Unit != 100 {
		t.Fatal("HUF and JPY are per 100")
	}
}

func TestParseRefuses(t *testing.T) {
	good := string(fixture(t, "srednji-kurs.xml"))
	for name, data := range map[string]string{
		"html":       "<!DOCTYPE html><html><body>Greška</body></html>",
		"other list": strings.Replace(good, "<Type>srednjiKurs</Type>", "<Type>devize</Type>", 1),
		"no euro":    strings.Replace(good, "<Currency>EUR</Currency>", "<Currency>EUX</Currency>", 1),
		"bad rate":   strings.Replace(good, "<Middle_Rate>117.6500</Middle_Rate>", "<Middle_Rate>1e9</Middle_Rate>", 1),
		"zero rate":  strings.Replace(good, "<Middle_Rate>117.6500</Middle_Rate>", "<Middle_Rate>0</Middle_Rate>", 1),
		"bad unit":   strings.Replace(good, "<Unit>100</Unit>", "<Unit>7</Unit>", 1),
		"bad code":   strings.Replace(good, "<Currency>AUD</Currency>", "<Currency>aud</Currency>", 1),
		"dinar":      strings.Replace(good, "<Currency>AUD</Currency>", "<Currency>RSD</Currency>", 1),
		"duplicate":  strings.Replace(good, "<Currency>AUD</Currency>", "<Currency>EUR</Currency>", 1),
		"bad date":   strings.Replace(good, "<Date>02.12.2026</Date>", "<Date>2026-12-02</Date>", 1),
		"truncated":  good[:len(good)/2],
		"empty":      "",
	} {
		if _, err := Parse([]byte(data)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestXMLLink(t *testing.T) {
	link, err := XMLLink(fixture(t, "list.html"))
	if err != nil {
		t.Fatal(err)
	}

	want := Origin + "/ExchangeRateWebApp/ExchangeRate/Download?ExchangeRateListID=e4e02747-9aaa-4bc1-9c79-23b1f210a3fa&ExchangeRateListTypeName=srednjiKurs&Format=xml"
	if link != want {
		t.Fatalf("link %s", link)
	}

	// &amp; as HTML should write it works too; nothing but the ID is taken
	// from the page.
	amp := []byte(`<a href="/ExchangeRateWebApp/ExchangeRate/Download?ExchangeRateListID=E4E02747-9AAA-4BC1-9C79-23B1F210A3FA&amp;ExchangeRateListTypeName=srednjiKurs&amp;Format=xml">XML</a>`)
	if l, err := XMLLink(amp); err != nil || l != want {
		t.Fatalf("&amp;: %s %v", l, err)
	}

	for name, page := range map[string]string{
		"none":       "<html>no list today</html>",
		"other host": `<a href="https://evil.example/ExchangeRateWebApp/ExchangeRate/Download?ExchangeRateListID=e4e02747-9aaa-4bc1-9c79-23b1f210a3fa&ExchangeRateListTypeName=srednjiKurs&Format=xml">`,
		"devize":     `<a href="/ExchangeRateWebApp/ExchangeRate/Download?ExchangeRateListID=e4e02747-9aaa-4bc1-9c79-23b1f210a3fa&ExchangeRateListTypeName=devize&Format=xml">`,
	} {
		if _, err := XMLLink([]byte(page)); !errors.Is(err, ErrNoList) {
			t.Errorf("%s: %v", name, err)
		}
	}

	two := string(amp) + strings.Replace(string(amp), "E4E02747", "A4E02747", 1)
	if _, err := XMLLink([]byte(two)); !errors.Is(err, ErrInvalid) {
		t.Errorf("two lists: %v", err)
	}
}

type fakeDL map[string][]byte

func (f fakeDL) Download(_ context.Context, u string, _ fetch.Validators) (io.ReadCloser, fetch.Validators, bool, error) {
	b, ok := f[u]
	if !ok {
		return nil, fetch.Validators{}, false, errors.New("not found: " + u)
	}

	return io.NopCloser(bytes.NewReader(b)), fetch.Validators{}, true, nil
}

func TestFetch(t *testing.T) {
	day := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	link, _ := XMLLink(fixture(t, "list.html"))
	c := New(fakeDL{PageURL(day): fixture(t, "list.html"), link: fixture(t, "srednji-kurs.xml")})

	list, err := c.Fetch(context.Background(), day)
	if err != nil || list.No != 230 {
		t.Fatalf("Fetch: %d %v", list.No, err)
	}

	if !strings.Contains(PageURL(day), "Date=02.12.2026.") || !strings.Contains(PageURL(day), "ExchangeRateListTypeID=3") {
		t.Fatalf("page URL %s", PageURL(day))
	}
}
