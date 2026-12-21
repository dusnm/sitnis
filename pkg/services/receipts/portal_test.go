package receipts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"testing"

	"sitnis/pkg/models"
	"sitnis/pkg/services/httpclient"
)

// fakeClient answers GetJSON with a canned body or error.
type fakeClient struct {
	body string
	err  error
	urls []string
}

func (f *fakeClient) DoJSON(ctx context.Context, req httpclient.Request, out any) error {
	return f.GetJSON(ctx, req.URL, req.Header, out)
}

func (f *fakeClient) GetJSON(_ context.Context, url string, _ http.Header, out any) error {
	f.urls = append(f.urls, url)
	if f.err != nil {
		return f.err
	}

	return json.Unmarshal([]byte(f.body), out)
}

func (f *fakeClient) Close() {}

// forgettingClient is a fakeClient that records Forget calls, as a cache.
type forgettingClient struct {
	fakeClient
	forgot []string
}

func (f *forgettingClient) Forget(url string, _ http.Header) { f.forgot = append(f.forgot, url) }

const link = "https://suf.purs.gov.rs/v/?vl=A1o4WENFV0JCWjhY"

// A synthetic receipt in the portal's shape: a sale with a fractional
// quantity, a discount line and a leading space in a name.
const portalJSON = `{
  "isValid": true,
  "invoiceRequest": {
    "taxId": "100000001", "businessName": "PRODAVNICA D.O.O. ", "locationName": "1000001-Radnja Centar",
    "cashier": "Test Kasir", "transactionType": 0,
    "items": [
      {"name": " Hleb Sava 500g KOM", "quantity": 1.0, "unitPrice": 89.99, "totalPrice": 89.99, "gtin": ""},
      {"name": "Banane KG", "quantity": 1.234, "unitPrice": 189.0, "totalPrice": 233.23, "gtin": ""},
      {"name": "Popust", "quantity": 1.0, "unitPrice": -10.0, "totalPrice": -10.0, "gtin": ""}
    ]
  },
  "invoiceResult": {"totalAmount": 313.22, "invoiceNumber": "TEST0001-TEST0001-42", "sdcTime": "2026-11-25T18:30:52Z"},
  "journal": "=== ФИСКАЛНИ РАЧУН ===\r\nHleb\r\n=== КРАЈ ФИСКАЛНОГ РАЧУНА ===\r\n"
}`

func TestFetchParsesReceipt(t *testing.T) {
	client := &fakeClient{body: portalJSON}
	rc, err := NewPortal(client).Fetch(t.Context(), link)
	if err != nil {
		t.Fatal(err)
	}

	if rc.InvoiceNumber != "TEST0001-TEST0001-42" || rc.Total != 31322 || rc.TaxID != "100000001" ||
		rc.Merchant != "PRODAVNICA D.O.O." || rc.Location != "1000001-Radnja Centar" || rc.IssuedAt.Unix() != 1795631452 {
		t.Fatalf("receipt %+v", rc)
	}

	want := []models.Item{
		{Name: " Hleb Sava 500g KOM", Quantity: 1000, Total: 8999},
		{Name: "Banane KG", Quantity: 1234, Total: 23323},
		{Name: "Popust", Quantity: 1000, Total: -1000},
	}
	if len(rc.Items) != len(want) {
		t.Fatalf("%d items", len(rc.Items))
	}

	for i, it := range rc.Items {
		if it.Name != want[i].Name || it.Quantity != want[i].Quantity || it.Total != want[i].Total {
			t.Errorf("item %d = %+v, want %+v", i, it, want[i])
		}
	}

	if len(client.urls) != 1 || client.urls[0] != link {
		t.Fatalf("requested %v", client.urls)
	}

	if want := "=== ФИСКАЛНИ РАЧУН ===\nHleb\n=== КРАЈ ФИСКАЛНОГ РАЧУНА ==="; rc.Journal != want {
		t.Fatalf("journal %q", rc.Journal)
	}
}

// Real receipts' portal answers, anonymised: cash (1), card (2) and
// transfer (4), and a till that prints cash 0,00 next to the card.
func TestFetchReadsPayments(t *testing.T) {
	for file, want := range map[string]struct {
		methods []string
		total   models.Amount
	}{
		"portal-sale-card.json":                     {[]string{models.PaymentCard}, 80886},
		"portal-sale-cash.json":                     {[]string{models.PaymentCash}, 140000},
		"portal-sale-cash-zero-plus-card.json":      {[]string{models.PaymentCard}, 539730},
		"portal-sale-wire-transfer-no-cashier.json": {[]string{models.PaymentTransfer}, 277000},
	} {
		body, err := os.ReadFile("testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}

		rc, err := NewPortal(&fakeClient{body: string(body)}).Fetch(t.Context(), link)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}

		if !slices.Equal(rc.PaymentMethods, want.methods) || rc.Total != want.total || len(rc.Items) == 0 {
			t.Errorf("%s: paid by %v, total %d, %d items", file, rc.PaymentMethods, rc.Total, len(rc.Items))
		}
	}
}

// The other codes follow the ESIR specification; each method is listed
// once, in the receipt's order, and an unknown code is other.
func TestFetchMapsPaymentCodes(t *testing.T) {
	body := `{"isValid": true, "invoiceRequest": {"businessName": "P", "transactionType": 0,
		"payments": [{"paymentType": 3, "amount": 10}, {"paymentType": 6, "amount": 5.5}, {"paymentType": 5, "amount": 1},
			{"paymentType": 3, "amount": 2}, {"paymentType": 0, "amount": 1}, {"paymentType": 9, "amount": 1},
			{"paymentType": 2, "amount": 0.0}],
		"items": [{"name": "Hleb", "quantity": 1, "totalPrice": 20.5}]},
		"invoiceResult": {"totalAmount": 20.5, "invoiceNumber": "R-1", "sdcTime": "2026-11-25T18:30:52Z"}}`

	rc, err := NewPortal(&fakeClient{body: body}).Fetch(t.Context(), link)
	want := []string{models.PaymentCheque, models.PaymentInstant, models.PaymentVoucher, models.PaymentOther}
	if err != nil || !slices.Equal(rc.PaymentMethods, want) {
		t.Fatalf("paid by %v, %v; want %v", rc.PaymentMethods, err, want)
	}

	// A receipt without payments: none known.
	rc, err = NewPortal(&fakeClient{body: portalJSON}).Fetch(t.Context(), link)
	if err != nil || rc.PaymentMethods != nil {
		t.Fatalf("paid by %v, %v", rc.PaymentMethods, err)
	}
}

func TestFetchRefundIsNegative(t *testing.T) {
	body := `{"isValid": true, "invoiceRequest": {"businessName": "P", "transactionType": 1,
		"items": [{"name": "Hleb", "quantity": 1, "totalPrice": 89.99}]},
		"invoiceResult": {"totalAmount": 89.99, "invoiceNumber": "R-1", "sdcTime": "2026-11-25T18:30:52Z"}}`

	rc, err := NewPortal(&fakeClient{body: body}).Fetch(t.Context(), link)
	if err != nil || rc.Total != -8999 || rc.Items[0].Total != -8999 {
		t.Fatalf("refund = %+v, %v", rc, err)
	}
}

func TestFetchRejectsBadData(t *testing.T) {
	for name, body := range map[string]string{
		"marked invalid": `{"isValid": false}`,
		"no merchant":    `{"isValid": true, "invoiceResult": {"totalAmount": 1, "invoiceNumber": "X", "sdcTime": "2026-11-25T18:30:52Z"}}`,
		"zero quantity":  `{"isValid": true, "invoiceRequest": {"businessName": "P", "items": [{"name": "x", "quantity": 0, "totalPrice": 1}]}, "invoiceResult": {"totalAmount": 1, "invoiceNumber": "X", "sdcTime": "2026-11-25T18:30:52Z"}}`,
		"nameless item":  `{"isValid": true, "invoiceRequest": {"businessName": "P", "items": [{"name": "  ", "quantity": 1, "totalPrice": 1}]}, "invoiceResult": {"totalAmount": 1, "invoiceNumber": "X", "sdcTime": "2026-11-25T18:30:52Z"}}`,
	} {
		if _, err := NewPortal(&fakeClient{body: body}).Fetch(t.Context(), link); !errors.Is(err, ErrInvalidReceipt) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFetchClassifiesErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want error
	}{
		{"unreachable", fmt.Errorf("%w: dial tcp", httpclient.ErrUnavailable), ErrPortalUnavailable},
		{"timeout", context.DeadlineExceeded, ErrPortalUnavailable},
		{"503", &httpclient.StatusError{StatusCode: 503}, ErrPortalUnavailable},
		{"429", &httpclient.StatusError{StatusCode: 429}, ErrPortalUnavailable},
		{"404", &httpclient.StatusError{StatusCode: 404}, ErrReceiptNotFound},
		{"400", &httpclient.StatusError{StatusCode: 400}, ErrInvalidReceipt},
		{"not JSON", httpclient.ErrUnexpectedContentType, ErrInvalidReceipt},
	}

	for _, c := range cases {
		if _, err := NewPortal(&fakeClient{err: c.err}).Fetch(t.Context(), link); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

// Only portal verification links are ever requested, whatever a user
// stored (SSRF).
func TestCheckLinkRefusesOtherURLs(t *testing.T) {
	client := &fakeClient{body: portalJSON}
	p := NewPortal(client)

	for _, bad := range []string{
		"http://suf.purs.gov.rs/v/?vl=abc",           // not https
		"https://evil.example.com/v/?vl=abc",         // other host
		"https://suf.purs.gov.rs.evil.com/v/?vl=abc", // lookalike host
		"https://suf.purs.gov.rs:8443/v/?vl=abc",     // other port
		"https://user@suf.purs.gov.rs/v/?vl=abc",     // credentials
		"https://suf.purs.gov.rs/admin/?vl=abc",      // other path
		"https://suf.purs.gov.rs/v/",                 // no vl
		"https://169.254.169.254/v/?vl=abc",          // metadata endpoint
		"not a url",
	} {
		if _, err := p.Fetch(t.Context(), bad); !errors.Is(err, ErrInvalidQR) {
			t.Errorf("%q: %v", bad, err)
		}
	}

	if len(client.urls) != 0 {
		t.Fatalf("requested %v", client.urls)
	}
}

func TestMinorUnits(t *testing.T) {
	cases := []struct {
		in    string
		scale int
		want  int64
	}{
		{"450.0", 2, 45000},
		{"450", 2, 45000},
		{"1.15", 2, 115}, // 1.15 is 1.149999… as a float64
		{"0.1", 2, 10},
		{"89.99", 2, 8999},
		{"0.005", 2, 1},
		{"-1.005", 2, -101},
		{"1.234", 3, 1234},
		{"2", 3, 2000},
		{"1e2", 2, 10000},
	}

	for _, c := range cases {
		got, err := minorUnits(json.Number(c.in), c.scale)
		if err != nil || got != c.want {
			t.Errorf("minorUnits(%s, %d) = %d, %v; want %d", c.in, c.scale, got, err, c.want)
		}
	}

	for _, bad := range []string{"", "abc", "1e30"} {
		if _, err := minorUnits(json.Number(bad), 2); err == nil {
			t.Errorf("minorUnits(%q) accepted", bad)
		}
	}
}

// Barcodes come as strings or numbers; invalid and store-internal ones
// are dropped.
func TestFetchParsesGTIN(t *testing.T) {
	body := `{"isValid": true, "invoiceRequest": {"businessName": "P", "transactionType": 0, "items": [
		{"name": "Pivo", "quantity": 1, "totalPrice": 1, "gtin": "8600498000012"},
		{"name": "Sok", "quantity": 1, "totalPrice": 1, "gtin": 8600947909156},
		{"name": "Banane", "quantity": 1, "totalPrice": 1, "gtin": "2250100000000"},
		{"name": "Hleb", "quantity": 1, "totalPrice": 1, "gtin": "4810099042040"},
		{"name": "Kafa", "quantity": 1, "totalPrice": 1, "gtin": ""},
		{"name": "Voda", "quantity": 1, "totalPrice": 1, "gtin": null},
		{"name": "Čaj", "quantity": 1, "totalPrice": 1}]},
		"invoiceResult": {"totalAmount": 7, "invoiceNumber": "R-1", "sdcTime": "2026-11-25T18:30:52Z"}}`

	rc, err := NewPortal(&fakeClient{body: body}).Fetch(t.Context(), link)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"08600498000012", "08600947909156", "", "", "", "", ""}
	for i, w := range want {
		if rc.Items[i].GTIN != w {
			t.Errorf("item %d (%s) GTIN %q, want %q", i, rc.Items[i].Name, rc.Items[i].GTIN, w)
		}
	}
}

func TestFetchForgetsAnswersThatArentFinal(t *testing.T) {
	// Complete: kept in the cache.
	client := &forgettingClient{fakeClient: fakeClient{body: portalJSON}}
	if _, err := NewPortal(client).Fetch(t.Context(), link); err != nil || len(client.forgot) != 0 {
		t.Fatalf("complete receipt: %v, forgot %v", err, client.forgot)
	}

	// On the portal without its items yet.
	var r map[string]any
	if err := json.Unmarshal([]byte(portalJSON), &r); err != nil {
		t.Fatal(err)
	}
	r["invoiceRequest"].(map[string]any)["items"] = []any{}
	body, _ := json.Marshal(r)

	client = &forgettingClient{fakeClient: fakeClient{body: string(body)}}
	rc, err := NewPortal(client).Fetch(t.Context(), link)
	if err != nil || len(rc.Items) != 0 || rc.Merchant == "" || len(client.forgot) != 1 {
		t.Fatalf("no items: %v, %+v, forgot %v", err, rc, client.forgot)
	}

	// Not on the portal yet.
	client = &forgettingClient{fakeClient: fakeClient{err: &httpclient.StatusError{StatusCode: http.StatusNotFound}}}
	if _, err := NewPortal(client).Fetch(t.Context(), link); !errors.Is(err, ErrReceiptNotFound) || len(client.forgot) != 1 {
		t.Fatalf("not found: %v, forgot %v", err, client.forgot)
	}
}

// A till voiding a line on the receipt itself lists it again with a
// negative quantity; from a NIS receipt, where the line comes before the
// one it takes back.
func TestFetchCancelsVoidedLines(t *testing.T) {
	body := `{"isValid": true, "invoiceRequest": {"businessName": "NIS A.D. NOVI SAD", "transactionType": 0, "items": [
		{"name": " Kikiriki kuglice obložene paprikom 95g KOM", "quantity": 1.0000, "unitPrice": 179.9900, "totalPrice": 179.9900},
		{"name": " Sok gazitani COCA-COLA ZERO pet 0.5l KOM", "quantity": -1.0000, "unitPrice": 129.9900, "totalPrice": -129.9900},
		{"name": " Sok gazitani COCA-COLA ZERO pet 0.5l KOM", "quantity": 1.0000, "unitPrice": 129.9900, "totalPrice": 129.9900},
		{"name": " 1226F CC original/zero/lime 0.5l 2 za 200 B,C KOM", "quantity": 1.0000, "unitPrice": 200.0000, "totalPrice": 200.0000}]},
		"invoiceResult": {"totalAmount": 379.99, "invoiceNumber": "N-1", "sdcTime": "2026-12-18T10:05:00Z"}}`

	rc, err := NewPortal(&fakeClient{body: body}).Fetch(t.Context(), link)
	if err != nil {
		t.Fatal(err)
	}

	var sum models.Amount
	for _, it := range rc.Items {
		sum += it.Total
	}

	if len(rc.Items) != 2 || rc.Items[0].Total != 17999 || rc.Items[1].Total != 20000 || sum != rc.Total {
		t.Fatalf("items = %+v, total %d", rc.Items, rc.Total)
	}
}

func TestCancelVoids(t *testing.T) {
	for name, c := range map[string]struct {
		in, want []line
	}{
		"part of a line": {
			in:   []line{{name: "Jaja", unit: 2000, qty: 3000, total: 6000}, {name: "Jaja", unit: 2000, qty: -1000, total: -2000}},
			want: []line{{name: "Jaja", unit: 2000, qty: 2000, total: 4000}},
		},
		"across two lines": {
			in: []line{
				{name: "Mleko", unit: 150, qty: 1000, total: 150}, {name: "Mleko", unit: 150, qty: 1000, total: 150},
				{name: "Mleko", unit: 150, qty: -2000, total: -300},
			},
			want: []line{},
		},
		"another price matches nothing": {
			in:   []line{{name: "Hleb", unit: 9000, qty: 1000, total: 9000}, {name: "Hleb", unit: 8000, qty: -1000, total: -8000}},
			want: []line{{name: "Hleb", unit: 9000, qty: 1000, total: 9000}, {name: "Hleb", unit: 8000, qty: 1000, total: -8000}},
		},
		"more voided than sold": {
			in:   []line{{name: "Sok", unit: 100, qty: 1000, total: 100}, {name: "Sok", unit: 100, qty: -3000, total: -300}},
			want: []line{{name: "Sok", unit: 100, qty: 2000, total: -200}},
		},
	} {
		if got := cancelVoids(c.in); !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestFetchVoidedLineOnARefund(t *testing.T) {
	body := `{"isValid": true, "invoiceRequest": {"businessName": "P", "transactionType": 1, "items": [
		{"name": "Hleb", "quantity": 2, "unitPrice": 89.99, "totalPrice": 179.98},
		{"name": "Hleb", "quantity": -1, "unitPrice": 89.99, "totalPrice": -89.99}]},
		"invoiceResult": {"totalAmount": 89.99, "invoiceNumber": "R-2", "sdcTime": "2026-11-25T18:30:52Z"}}`

	rc, err := NewPortal(&fakeClient{body: body}).Fetch(t.Context(), link)
	if err != nil || len(rc.Items) != 1 || rc.Items[0].Quantity != 1000 || rc.Items[0].Total != -8999 || rc.Total != -8999 {
		t.Fatalf("refund = %+v, %v", rc, err)
	}
}
