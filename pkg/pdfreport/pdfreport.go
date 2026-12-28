// Package pdfreport renders a month's expenses as a PDF: a summary page
// (totals, categories, shops, members, the largest items), then every
// expense in date order with its items. It only lays out what it is
// given, in Serbian; package services/monthlyreports gathers the data.
// Receipt renders a fiscal receipt's copy.
//
// The text is set in Noto Sans, receipts in IBM Plex Mono (SIL Open Font
// License, fonts/OFL.txt and fonts/OFL-IBMPlexMono.txt),
// embedded and subset into each file, so every Serbian letter prints the
// same everywhere.
package pdfreport

import (
	_ "embed"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/signintech/gopdf"

	"sitnis/pkg/models"
)

var (
	//go:embed fonts/NotoSans-Regular.ttf
	fontRegular []byte
	//go:embed fonts/NotoSans-Bold.ttf
	fontBold []byte
)

// Data is one month's report, with every amount already in Currency
// unless a line says otherwise.
type Data struct {
	// Month is the month's first day.
	Month time.Time
	// Title names whose expenses these are: the household's name, or the
	// user's for a report of their own expenses.
	Title string
	// Own is set when the report covers only the user's own expenses.
	Own      bool
	Currency string
	// Generated is when the report was made.
	Generated time.Time

	Total, PreviousTotal int64
	Count                int
	// Groups is spending by category group, on the first page; Categories
	// the same spending by category, after the other summaries.
	Groups     []CategoryLine
	Categories []CategoryLine
	Merchants  []MerchantLine
	// Members is set for a household report of a household with more
	// than one member.
	Members  []MemberLine
	TopItems []TopItem
	// Unconverted is spending in currencies without an exchange rate,
	// left out of the totals.
	Unconverted []CurrencyAmount
	// RatesNote names the exchange rate list conversions used; empty when
	// nothing was converted.
	RatesNote string
	// Installments are the payment plans' installments due this month,
	// by date; they're in the totals, which count spending when paid.
	Installments []Installment

	// Expenses are the month's expenses, oldest first.
	Expenses []Expense
}

// CategoryLine is spending in one category or group, this month and
// the one before.
type CategoryLine struct {
	Name            string
	Total, Previous int64
}

// MerchantLine is spending at one shop.
type MerchantLine struct {
	Name  string
	Total int64
	Count int
}

// MemberLine is spending by the expenses one member added.
type MemberLine struct {
	Name  string
	Total int64
}

// TopItem is one of the month's most expensive item lines.
type TopItem struct {
	Name, Merchant string
	IssuedAt       time.Time
	Total          int64
}

// Installment is one installment of a payment plan (card installments,
// a cheque, a deferred payment), in its own Currency: Amount of the
// expense's total and Fee of the plan's fee, the report's member's part
// in a personal report.
type Installment struct {
	DueOn    time.Time
	Merchant string
	// N is the installment's number, of Count.
	N, Count    int
	Amount, Fee int64
	Currency    string
}

// CurrencyAmount is an amount in a currency of its own.
type CurrencyAmount struct {
	Currency string
	Amount   int64
}

// Expense is one expense and its items, in its own Currency.
type Expense struct {
	IssuedAt           time.Time
	Merchant, Location string
	// Member is whose it is, and AddedBy who entered it when that was
	// another member; set in a household report of a household with more
	// than one member.
	Member, AddedBy string
	Total           int64
	Currency        string
	// Part is the report's member's part of a bill split among members,
	// in Currency; set in a personal report when it differs from Total.
	Part    int64
	HasPart bool
	// Outside is what people outside the household had of the bill and
	// paid back, in Currency: only Total - Outside of it counts.
	Outside int64
	// Planned is set for an expense paid in installments; ThisMonth is
	// what of it (the member's part, and fees included) falls due this
	// month, in Currency.
	Planned   bool
	ThisMonth int64
	// Converted is Total in the report's currency; Converted is only
	// meaningful when HasConverted is set and Currency differs.
	Converted    int64
	HasConverted bool
	Items        []Item
	// Group is the category group a receipt without items counts toward;
	// empty for none.
	Group string
}

// Item is one line of an expense, in the expense's currency.
type Item struct {
	Name, Category string
	Quantity       models.Quantity
	Total          int64
}

// MissingItems names the line of a receipt without items, as Stavke
// and the export do.
const MissingItems = "Stavke nedostaju"

// The page: A4 in points, with these margins.
const (
	pageW, pageH = 595.28, 841.89
	marginX      = 42.0
	marginTop    = 46.0
	// contentBottom is where content stops, above the footer.
	contentBottom = pageH - 58.0
	contentW      = pageW - 2*marginX
)

type rgb struct{ r, g, b uint8 }

// The website's palette: coral accent, near-black ink, muted gray-green.
var (
	accent    = rgb{0xc2, 0x41, 0x4a}
	accentBg  = rgb{0xfb, 0xec, 0xed}
	ink       = rgb{0x1c, 0x21, 0x1e}
	muted     = rgb{0x66, 0x70, 0x6a}
	rule      = rgb{0xdd, 0xe1, 0xde}
	panel     = rgb{0xf3, 0xf5, 0xf3}
	barTrack  = rgb{0xec, 0xee, 0xec}
	positiveC = rgb{0x2e, 0x7d, 0x4f}
)

const family = "Noto Sans"

type doc struct {
	pdf *gopdf.GoPdf
	d   Data
	y   float64
	// header redraws a table's column heads after a page break; nil
	// outside a table.
	header func()
}

// Render writes the report as a PDF to w.
func Render(w io.Writer, d Data) error {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: pageW, H: pageH}, Unit: gopdf.UnitPT})
	pdf.SetCompressLevel(9)
	pdf.SetInfo(gopdf.PdfInfo{
		Title:        "Sitniš: mesečni izveštaj za " + MonthName(d.Month),
		Subject:      d.Title,
		Creator:      "Sitniš",
		Producer:     "Sitniš",
		CreationDate: d.Generated,
	})

	if err := pdf.AddTTFFontDataWithOption(family, fontRegular, gopdf.TtfOption{Style: gopdf.Regular}); err != nil {
		return fmt.Errorf("font: %w", err)
	}

	if err := pdf.AddTTFFontDataWithOption(family, fontBold, gopdf.TtfOption{Style: gopdf.Bold}); err != nil {
		return fmt.Errorf("font: %w", err)
	}

	o := &doc{pdf: pdf, d: d}
	o.newPage()
	o.summary()
	o.expenses()
	o.footers()

	return pdf.Write(w)
}

// Fonts and colors.

func (o *doc) font(bold bool, size float64) {
	style := ""
	if bold {
		style = "B"
	}

	// Both styles are registered above, so this can't fail.
	_ = o.pdf.SetFont(family, style, size)
}

func (o *doc) color(c rgb) { o.pdf.SetTextColor(c.r, c.g, c.b) }

func (o *doc) fill(c rgb) {
	o.pdf.SetFillColor(c.r, c.g, c.b)
	o.pdf.SetStrokeColor(c.r, c.g, c.b)
}

func (o *doc) width(s string) float64 {
	w, err := o.pdf.MeasureTextWidth(s)
	if err != nil {
		return 0
	}

	return w
}

// text writes s with its top-left at (x, y).
func (o *doc) text(x, y float64, s string) {
	o.pdf.SetXY(x, y)
	_ = o.pdf.Cell(nil, s)
}

// right writes s ending at x.
func (o *doc) right(x, y float64, s string) {
	o.text(x-o.width(s), y, s)
}

// fit shortens s with "…" until it fits in w.
func (o *doc) fit(s string, w float64) string {
	if o.width(s) <= w {
		return s
	}

	r := []rune(s)
	for len(r) > 0 && o.width(string(r)+"…") > w {
		r = r[:len(r)-1]
	}

	return string(r) + "…"
}

// wrap splits s into lines no wider than w (at most max lines; the last
// is shortened).
func (o *doc) wrap(s string, w float64, max int) []string {
	lines, err := o.pdf.SplitTextWithWordWrap(s, w)
	if err != nil || len(lines) == 0 {
		return []string{o.fit(s, w)}
	}

	if len(lines) > max {
		lines = lines[:max]
		lines[max-1] = o.fit(lines[max-1]+" …", w)
	}

	return lines
}

func (o *doc) rect(x, y, w, h float64, c rgb) {
	o.fill(c)
	o.pdf.RectFromUpperLeftWithStyle(x, y, w, h, "F")
}

func (o *doc) hline(y float64, c rgb) {
	o.pdf.SetStrokeColor(c.r, c.g, c.b)
	o.pdf.SetLineWidth(0.6)
	o.pdf.Line(marginX, y, pageW-marginX, y)
}

// Pages.

func (o *doc) newPage() {
	o.pdf.AddPage()
	o.y = marginTop

	// The running head: the wordmark and what this is.
	o.font(true, 9)
	o.color(accent)
	o.text(marginX, 24, "Sitniš")
	o.font(false, 9)
	o.color(muted)
	o.right(pageW-marginX, 24, "Mesečni izveštaj · "+MonthName(o.d.Month))
}

// need starts a new page unless h more points fit on this one, then
// redraws the current table's head.
func (o *doc) need(h float64) {
	if o.y+h <= contentBottom {
		return
	}

	o.newPage()
	if o.header != nil {
		o.header()
	}
}

// footers numbers the pages once all exist.
func (o *doc) footers() {
	n := o.pdf.GetNumberOfPages()
	for i := 1; i <= n; i++ {
		if err := o.pdf.SetPage(i); err != nil {
			return
		}

		o.font(false, 8)
		o.color(muted)
		o.text(marginX, pageH-34, fmt.Sprintf("%s · napravljeno %s", o.d.Title, Date(o.d.Generated)))
		o.right(pageW-marginX, pageH-34, fmt.Sprintf("strana %d od %d", i, n))
	}
}

func (o *doc) heading(s string) {
	o.need(60)
	o.y += 14
	o.font(true, 13)
	o.color(ink)
	o.text(marginX, o.y, s)
	o.y += 22
}

func (o *doc) note(s string) {
	o.font(false, 8.5)
	o.color(muted)
	for _, line := range o.wrap(s, contentW, 4) {
		o.need(12)
		o.text(marginX, o.y, line)
		o.y += 12
	}
}

// The summary.

func (o *doc) summary() {
	d := o.d

	o.font(true, 26)
	o.color(ink)
	o.text(marginX, o.y, capitalize(MonthName(d.Month)))
	o.y += 36

	o.font(false, 11)
	o.color(muted)
	o.text(marginX, o.y, d.Title)
	o.y += 26

	// Three figures: the total, the change from last month, the count.
	const gap = 10.0
	boxW := (contentW - 2*gap) / 3
	const boxH = 62.0

	change, changeColor := "nema poređenja", muted
	if d.PreviousTotal > 0 {
		ratio := float64(d.Total-d.PreviousTotal) / float64(d.PreviousTotal)
		change = Percent(ratio, true)
		switch {
		case d.Total > d.PreviousTotal:
			changeColor = accent
		case d.Total < d.PreviousTotal:
			changeColor = positiveC
		}
	}

	boxes := []struct {
		label, value, sub string
		bg, subColor      rgb
	}{
		{"Ukupno", Money(d.Total, d.Currency), "", accentBg, muted},
		{"Prošli mesec", Money(d.PreviousTotal, d.Currency), change, panel, changeColor},
		{"Troškova", fmt.Sprint(d.Count), "", panel, muted},
	}

	for i, b := range boxes {
		x := marginX + float64(i)*(boxW+gap)
		o.rect(x, o.y, boxW, boxH, b.bg)
		o.font(false, 8.5)
		o.color(muted)
		o.text(x+12, o.y+10, b.label)
		o.font(true, 15)
		o.color(ink)
		if i == 0 {
			o.color(accent)
		}
		o.text(x+12, o.y+24, o.fit(b.value, boxW-24))
		if b.sub != "" {
			o.font(true, 8.5)
			o.color(b.subColor)
			o.right(x+boxW-12, o.y+10, b.sub)
		}
	}

	o.y += boxH + 8

	for _, u := range d.Unconverted {
		o.note(fmt.Sprintf("Bez kursa, nije u zbiru: %s.", Money(u.Amount, u.Currency)))
	}

	if d.RatesNote != "" {
		o.note(d.RatesNote)
	}

	o.shares("Po grupama", "Grupa", d.Groups)
	o.merchants()
	o.members()
	o.topItems()
	o.shares("Po kategorijama", "Kategorija", d.Categories)
	o.installments()
}

// shares lists spending by group or category: a bar of each one's share
// of the largest, its share of the total, and both months' amounts.
func (o *doc) shares(title, column string, lines []CategoryLine) {
	d := o.d
	if len(lines) == 0 {
		return
	}

	o.heading(title)

	const (
		nameW  = 140.0
		barX   = marginX + nameW + 8
		barW   = 120.0
		shareR = barX + barW + 44
		totalR = pageW - marginX
		prevR  = totalR - 95
	)

	head := func() {
		o.font(false, 8)
		o.color(muted)
		o.text(marginX, o.y, column)
		o.right(shareR, o.y, "Udeo")
		o.right(prevR, o.y, "Prošli mesec")
		o.right(totalR, o.y, "Ovaj mesec")
		o.y += 13
		o.hline(o.y, rule)
		o.y += 5
	}

	o.header = head
	head()

	var top int64
	for _, c := range lines {
		top = max(top, c.Total)
	}

	for _, c := range lines {
		o.need(18)
		o.font(false, 9.5)
		o.color(ink)
		o.text(marginX, o.y+2, o.fit(c.Name, nameW))

		o.rect(barX, o.y+5, barW, 6, barTrack)
		if top > 0 && c.Total > 0 {
			o.rect(barX, o.y+5, barW*float64(c.Total)/float64(top), 6, accent)
		}

		o.font(false, 8.5)
		o.color(muted)
		if d.Total > 0 {
			o.right(shareR, o.y+2, Percent(float64(c.Total)/float64(d.Total), false))
		}
		o.right(prevR, o.y+2, Money(c.Previous, d.Currency))

		o.font(true, 9.5)
		o.color(ink)
		o.right(totalR, o.y+2, Money(c.Total, d.Currency))
		o.y += 18
	}

	o.header = nil
}

func (o *doc) merchants() {
	d := o.d
	if len(d.Merchants) == 0 {
		return
	}

	o.heading("Prodavnice")

	const countR = pageW - marginX - 110

	head := func() {
		o.font(false, 8)
		o.color(muted)
		o.text(marginX, o.y, "Prodavnica")
		o.right(countR, o.y, "Računa")
		o.right(pageW-marginX, o.y, "Iznos")
		o.y += 13
		o.hline(o.y, rule)
		o.y += 5
	}

	o.header = head
	head()

	for _, m := range d.Merchants {
		o.need(17)
		o.font(false, 9.5)
		o.color(ink)
		o.text(marginX, o.y+2, o.fit(m.Name, countR-marginX-60))
		o.color(muted)
		o.right(countR, o.y+2, fmt.Sprint(m.Count))
		o.font(true, 9.5)
		o.color(ink)
		o.right(pageW-marginX, o.y+2, Money(m.Total, d.Currency))
		o.y += 17
	}

	o.header = nil
}

func (o *doc) members() {
	d := o.d
	if len(d.Members) == 0 {
		return
	}

	o.heading("Po članovima")
	for _, m := range d.Members {
		o.need(17)
		o.font(false, 9.5)
		o.color(ink)
		o.text(marginX, o.y+2, o.fit(m.Name, contentW-140))
		o.font(true, 9.5)
		o.right(pageW-marginX, o.y+2, Money(m.Total, d.Currency))
		o.y += 17
	}
}

func (o *doc) topItems() {
	d := o.d
	if len(d.TopItems) == 0 {
		return
	}

	o.heading("Najskuplje stavke")

	const (
		dateX = marginX
		nameX = marginX + 62
		shopX = marginX + 300
	)

	for _, it := range d.TopItems {
		o.need(17)
		o.font(false, 9)
		o.color(muted)
		o.text(dateX, o.y+2, Date(it.IssuedAt))
		o.color(ink)
		o.text(nameX, o.y+2, o.fit(it.Name, shopX-nameX-10))
		o.color(muted)
		o.text(shopX, o.y+2, o.fit(it.Merchant, pageW-marginX-shopX-100))
		o.font(true, 9.5)
		o.color(ink)
		o.right(pageW-marginX, o.y+2, Money(it.Total, d.Currency))
		o.y += 17
	}
}

// installments lists the month's installments: the date, the shop, which
// one of how many, the fee and the amount, each in its own currency.
func (o *doc) installments() {
	d := o.d
	if len(d.Installments) == 0 {
		return
	}

	o.heading("Rate i čekovi ovog meseca")

	const (
		dateX = marginX
		shopX = marginX + 62
		nthR  = marginX + 330
		feeR  = pageW - marginX - 110
	)

	head := func() {
		o.font(false, 8)
		o.color(muted)
		o.text(shopX, o.y, "Prodavnica")
		o.right(nthR, o.y, "Rata")
		o.right(feeR, o.y, "Naknada")
		o.right(pageW-marginX, o.y, "Iznos")
		o.y += 13
		o.hline(o.y, rule)
		o.y += 5
	}

	o.header = head
	head()

	for _, in := range d.Installments {
		o.need(17)
		o.font(false, 9)
		o.color(muted)
		o.text(dateX, o.y+2, Date(in.DueOn))
		o.color(ink)
		o.text(shopX, o.y+2, o.fit(in.Merchant, nthR-shopX-40))
		o.color(muted)
		o.right(nthR, o.y+2, fmt.Sprintf("%d/%d", in.N, in.Count))
		if in.Fee != 0 {
			o.right(feeR, o.y+2, "+ "+Money(in.Fee, in.Currency))
		}
		o.font(true, 9.5)
		o.color(ink)
		o.right(pageW-marginX, o.y+2, Money(in.Amount, in.Currency))
		o.y += 17
	}

	o.header = nil
}

// The expenses, receipt by receipt.

// Item table columns: name, category, quantity, unit price, total.
const (
	colName  = marginX + 8
	colCat   = marginX + 232
	colQtyR  = marginX + 376
	colUnitR = marginX + 440
	colTotR  = pageW - marginX - 8
	lineH    = 12.5
)

func (o *doc) expenses() {
	d := o.d

	o.newPage()
	o.font(true, 17)
	o.color(ink)
	o.text(marginX, o.y, "Troškovi po računima")
	o.y += 26

	if len(d.Expenses) == 0 {
		o.note("Ovog meseca nema troškova.")
		return
	}

	for _, e := range d.Expenses {
		o.expense(e)
	}
}

// expenseTitle is the block's title line: the date, the shop and where,
// and who added it.
func expenseTitle(e Expense) string {
	s := Date(e.IssuedAt) + "  " + e.Merchant
	if e.Location != "" && e.Location != e.Merchant {
		s += " · " + e.Location
	}

	return s
}

func (o *doc) expense(e Expense) {
	d := o.d

	total := Money(e.Total, e.Currency)
	if e.Currency != d.Currency && e.HasConverted {
		total += " (" + Money(e.Converted, d.Currency) + ")"
	}

	// Keep the title with its first item lines (one without items).
	first := max(min(len(e.Items), 3), 1)
	o.need(30 + 14 + float64(first)*lineH)

	// The line under the title: whose it is in a household report, the
	// member's part of a split bill in a personal one.
	var sub []string
	if e.Member != "" {
		line := "Član: " + e.Member
		if e.AddedBy != "" {
			line += " · uneo/la " + e.AddedBy
		}
		sub = append(sub, line)
	}
	if e.Outside > 0 {
		sub = append(sub, "Deo su platili drugi · u potrošnju "+Money(e.Total-e.Outside, e.Currency))
	}
	if e.HasPart {
		sub = append(sub, "Raspodeljen račun · vaš deo "+Money(e.Part, e.Currency))
	}
	if e.Planned {
		sub = append(sub, "Na rate, ovog meseca "+Money(e.ThisMonth, e.Currency))
	}

	title := func(cont bool) {
		h := 24.0
		if len(sub) > 0 {
			h = 32
		}

		o.rect(marginX, o.y, contentW, h, panel)
		o.rect(marginX, o.y, 3, h, accent)

		o.font(true, 10)
		o.color(ink)
		o.right(pageW-marginX-8, o.y+6, total)

		label := expenseTitle(e)
		if cont {
			label += " (nastavak)"
		}
		o.text(marginX+10, o.y+6, o.fit(label, contentW-o.width(total)-34))

		if len(sub) > 0 {
			o.font(false, 8)
			o.color(muted)
			o.text(marginX+10, o.y+19, o.fit(strings.Join(sub, " · "), contentW-20))
		}

		o.y += h + 4
	}

	itemHead := func() {
		o.font(false, 7.5)
		o.color(muted)
		o.text(colName, o.y, "Stavka")
		o.text(colCat, o.y, "Kategorija")
		o.right(colQtyR, o.y, "Kol.")
		o.right(colUnitR, o.y, "Cena")
		o.right(colTotR, o.y, "Iznos")
		o.y += 11
	}

	title(false)
	itemHead()
	o.header = func() {
		title(true)
		itemHead()
	}

	var sum int64
	for _, it := range e.Items {
		sum += it.Total

		o.font(false, 8.5)
		lines := o.wrap(it.Name, colCat-colName-10, 3)
		cat := it.Category
		if cat == "" {
			cat = "Nekategorizovano"
		}
		catLines := o.wrap(cat, colQtyR-colCat-36, 2)
		n := max(len(lines), len(catLines))

		o.need(float64(n)*lineH + 2)

		o.color(ink)
		for j, l := range lines {
			o.text(colName, o.y+float64(j)*lineH, l)
		}

		o.color(muted)
		if it.Category == "" {
			o.color(accent)
		}
		for j, l := range catLines {
			o.text(colCat, o.y+float64(j)*lineH, l)
		}

		o.color(ink)
		o.right(colQtyR, o.y, Quantity(it.Quantity))
		if it.Quantity > 0 {
			unit := int64(float64(it.Total)*1000/float64(it.Quantity) + 0.5)
			if it.Total < 0 {
				unit = int64(float64(it.Total)*1000/float64(it.Quantity) - 0.5)
			}
			o.color(muted)
			o.right(colUnitR, o.y, Number(unit, models.MinorUnits(e.Currency)))
		}

		o.font(true, 8.5)
		o.color(ink)
		o.right(colTotR, o.y, Number(it.Total, models.MinorUnits(e.Currency)))

		o.y += float64(n)*lineH + 2
	}

	// What the items don't account for (a receipt whose items haven't
	// arrived in full, or a hand-entered total); without items, the whole
	// receipt, in its group.
	if rest := e.Total - sum; rest != 0 || len(e.Items) == 0 {
		name, cat := "Ostatak bez stavki", ""
		if len(e.Items) == 0 {
			name, cat = MissingItems, e.Group
		}

		o.need(lineH + 2)
		o.font(false, 8.5)
		o.color(muted)
		o.text(colName, o.y, name)
		if cat == "" {
			o.color(accent)
			cat = "Nekategorizovano"
		}
		o.text(colCat, o.y, o.fit(cat, colQtyR-colCat-36))
		o.font(true, 8.5)
		o.color(ink)
		o.right(colTotR, o.y, Number(rest, models.MinorUnits(e.Currency)))
		o.y += lineH + 2
	}

	o.header = nil
	o.y += 10
}
