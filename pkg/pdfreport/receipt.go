package pdfreport

import (
	_ "embed"
	"fmt"
	"io"
	"strings"

	"github.com/signintech/gopdf"
	"rsc.io/qr"
)

// IBM Plex Mono, for receipts, as the web app prints them: 40 columns,
// as a till prints them, with every Serbian letter (SIL Open Font License,
// fonts/OFL-IBMPlexMono.txt). Its Latin and Cyrillic subsets the web app
// ships (@fontsource/ibm-plex-mono) merged into one TrueType font.
//
//go:embed fonts/IBMPlexMono-Regular.ttf
var fontMono []byte

// A receipt's copy is laid out as the web app prints it, at its real
// size: an 80 mm till roll (72 mm of text between 4 mm of padding)
// outlined in black, on A4 paper, 8 mm (about 30 px) from its top left
// corner. A receipt longer than a page goes on over the next ones, each
// piece outlined; the QR code is never split. Lengths are in mm.
const (
	a4W, a4H  = 210.0, 297.0
	rcMargin  = 8.0
	rcPad     = 4.0
	rcText    = 72.0
	rcFont    = 3.0 // mm; 40 columns of 0.6 em fill rcText
	rcLine    = rcFont * 1.3
	rcQRSpace = 4.0 // above and below the QR code: its quiet zone
	rcBorder  = 0.25
	mmToPt    = 72 / 25.4
	rcEnd     = "КРАЈ ФИСКАЛНОГ РАЧУНА"
)

// Receipt writes a fiscal receipt's copy as a PDF to w: its journal as the
// till printed it, with a QR code holding link where a till prints it,
// just above the closing "КРАЈ ФИСКАЛНОГ РАЧУНА" line (or last, without
// one). The QR code is as wide as the text, at the lowest error
// correction, so its modules are as large as they can be.
func Receipt(w io.Writer, journal, link, title string) error {
	code, err := qr.Encode(link, qr.L)
	if err != nil {
		return fmt.Errorf("qr code: %w", err)
	}

	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(journal, "\r\n", "\n"), "\n"), "\n")
	end := len(lines)
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], rcEnd) {
			end = i
			break
		}
	}

	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: a4W, H: a4H}, Unit: gopdf.UnitMM})
	pdf.SetCompressLevel(9)
	pdf.SetInfo(gopdf.PdfInfo{Title: title, Creator: "Sitniš", Producer: "Sitniš"})

	if err := pdf.AddTTFFontData("mono", fontMono); err != nil {
		return fmt.Errorf("font: %w", err)
	}

	// The receipt's pieces, top to bottom: its lines, the QR code among them.
	type block struct {
		h    float64
		draw func(x, y float64) error
	}

	line := func(l string) block {
		return block{rcLine, func(x, y float64) error {
			pdf.SetXY(x, y)
			return pdf.Cell(&gopdf.Rect{W: rcText, H: rcLine}, l)
		}}
	}

	blocks := make([]block, 0, len(lines)+1)
	for _, l := range lines[:end] {
		blocks = append(blocks, line(l))
	}

	blocks = append(blocks, block{rcText + 2*rcQRSpace, func(x, y float64) error {
		drawQR(pdf, code, x, y+rcQRSpace)
		return nil
	}})
	for _, l := range lines[end:] {
		blocks = append(blocks, line(l))
	}

	// Laid out page by page, each page's piece of the roll outlined.
	x := rcMargin + rcPad
	room := a4H - 2*rcMargin - 2*rcPad
	for start := 0; start < len(blocks); {
		pdf.AddPage()
		if err := pdf.SetFont("mono", "", rcFont*mmToPt); err != nil {
			return fmt.Errorf("font: %w", err)
		}

		y, used := rcMargin+rcPad, 0.0
		i := start
		for ; i < len(blocks) && (i == start || used+blocks[i].h <= room); i++ {
			if err := blocks[i].draw(x, y+used); err != nil {
				return err
			}

			used += blocks[i].h
		}

		// A piece the next page goes on from runs to the page's margin,
		// as the web app prints it.
		if i < len(blocks) {
			used = room
		}

		pdf.SetLineWidth(rcBorder)
		pdf.SetStrokeColor(0, 0, 0)
		pdf.RectFromUpperLeftWithStyle(rcMargin, rcMargin, rcText+2*rcPad, used+2*rcPad, "D")
		start = i
	}

	return pdf.Write(w)
}

// drawQR draws the code's dark modules rcText wide from (x, y), a row's
// runs as one rectangle each.
func drawQR(pdf *gopdf.GoPdf, code *qr.Code, x, y float64) {
	m := rcText / float64(code.Size)
	pdf.SetFillColor(0, 0, 0)
	for row := 0; row < code.Size; row++ {
		for col := 0; col < code.Size; {
			if !code.Black(col, row) {
				col++
				continue
			}

			start := col
			for col < code.Size && code.Black(col, row) {
				col++
			}

			pdf.RectFromUpperLeftWithStyle(x+float64(start)*m, y+float64(row)*m, float64(col-start)*m, m, "F")
		}
	}
}
