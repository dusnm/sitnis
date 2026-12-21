package pdfreport

import (
	"bytes"
	"strings"
	"testing"
)

func TestReceipt(t *testing.T) {
	journal := "============ ФИСКАЛНИ РАЧУН ============\r\nХлеб ЂЋ\r\n======== КРАЈ ФИСКАЛНОГ РАЧУНА =========\r\n"

	var buf bytes.Buffer
	if err := Receipt(&buf, journal, "https://suf.purs.gov.rs/v/?vl=A1o4", "Fiskalni račun"); err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) || buf.Len() < 1000 || !bytes.Contains(buf.Bytes(), []byte("/Count 1")) {
		t.Fatalf("not a PDF: %d bytes", buf.Len())
	}

	// A long receipt goes on over more A4 pages.
	long := strings.Repeat("Stavka\n", 150) + "======== КРАЈ ФИСКАЛНОГ РАЧУНА ========="
	buf.Reset()
	if err := Receipt(&buf, long, "https://suf.purs.gov.rs/v/?vl=A1o4", ""); err != nil {
		t.Fatal(err)
	}

	// 150 lines and the code: 665 mm of roll, 273 mm to a page.
	if !bytes.Contains(buf.Bytes(), []byte("/Count 3")) {
		t.Fatal("a long receipt isn't on three pages")
	}

	// Without a closing line, the code goes last.
	buf.Reset()
	if err := Receipt(&buf, "a\nb", "https://suf.purs.gov.rs/v/?vl=A1o4", ""); err != nil {
		t.Fatal(err)
	}
}
