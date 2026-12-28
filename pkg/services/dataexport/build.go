package dataexport

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	repo "sitnis/pkg/repositories/dataexports"
	"sitnis/pkg/storage"
)

// The files an export holds.
const (
	FileReadme        = "README.txt"
	FileProfile       = "profil.json"
	FileExpenses      = "troskovi.json"
	FileItems         = "stavke.csv"
	FileCategories    = "kategorije.json"
	FileSessions      = "sesije.json"
	FileDevices       = "uredjaji.json"
	FileNotifications = "obavestenja.json"
	FileInvites       = "pozivnice.json"
	FileSubscriptions = "pretplate.json"
	FilePhoto         = "fotografija.jpg"
	// DirReports holds the monthly reports, as YYYY-MM.pdf.
	DirReports = "izvestaji/"
)

// build compiles e's user's data into a ZIP and stores it.
func (s *Service) build(ctx context.Context, e models.DataExport) (repo.Built, error) {
	data, err := s.d.Store.Data(ctx, e.UserID)
	if err != nil {
		return repo.Built{}, fmt.Errorf("reading the data: %w", err)
	}

	f, err := os.CreateTemp("", "sitnis-export-*.zip")
	if err != nil {
		return repo.Built{}, err
	}
	defer func() {
		_ = f.Close()
		_ = os.Remove(f.Name())
	}()

	if err := s.write(ctx, f, data); err != nil {
		return repo.Built{}, fmt.Errorf("writing the ZIP: %w", err)
	}

	size, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		return repo.Built{}, err
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return repo.Built{}, err
	}

	key := storageKey(e)
	if err := s.d.Files.Put(ctx, key, f, storage.Info{ContentType: "application/zip", Size: size}); err != nil {
		return repo.Built{}, fmt.Errorf("storing: %w", err)
	}

	return repo.Built{StorageKey: key, Size: size}, nil
}

// write writes the ZIP of d to w.
func (s *Service) write(ctx context.Context, w io.Writer, d repo.Data) error {
	z := zip.NewWriter(w)
	now := s.now()

	ex := newExpenses(d, s.d.Location)

	files := []struct {
		name  string
		write func(io.Writer) error
	}{
		{FileReadme, func(w io.Writer) error { return readme(w, now.In(s.d.Location)) }},
		{FileProfile, jsonFile(profileOf(d.Profile))},
		{FileExpenses, jsonFile(ex.list)},
		{FileItems, ex.csv},
		{FileCategories, jsonFile(categoriesOf(d))},
		{FileSessions, jsonFile(sessionsOf(d.Sessions))},
		{FileDevices, jsonFile(devicesOf(d))},
		{FileNotifications, jsonFile(notificationsOf(d.Notifications))},
		{FileInvites, jsonFile(invitesOf(d.Invites))},
		{FileSubscriptions, jsonFile(subscriptionsOf(d.Recurring))},
	}

	for _, file := range files {
		fw, err := z.CreateHeader(&zip.FileHeader{Name: file.name, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}

		if err := file.write(fw); err != nil {
			return fmt.Errorf("%s: %w", file.name, err)
		}
	}

	for _, r := range d.Reports {
		name := DirReports + r.Month.Format("2006-01") + ".pdf"
		if err := s.copyFile(ctx, z, r.StorageKey, name, now); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}

	if d.Profile.PhotoKey != "" {
		if err := s.copyFile(ctx, z, d.Profile.PhotoKey, FilePhoto, now); err != nil {
			return fmt.Errorf("%s: %w", FilePhoto, err)
		}
	}

	return z.Close()
}

// copyFile adds a stored file to the ZIP, as it is (PDFs and JPEGs are
// compressed already). A file that is gone is left out.
func (s *Service) copyFile(ctx context.Context, z *zip.Writer, key, name string, now time.Time) error {
	body, _, err := s.d.Files.Get(ctx, key)
	if errors.Is(err, storage.ErrNotFound) {
		s.d.Logger.Warn("a file of a data export is missing", slog.String("key", key))
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()

	fw, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: now})
	if err != nil {
		return err
	}

	_, err = io.Copy(fw, body)

	return err
}

func jsonFile(v any) func(io.Writer) error {
	return func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)

		return enc.Encode(v)
	}
}

// stamp formats a time as RFC 3339 (UTC); "" for zero, left out.
func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.UTC().Format(time.RFC3339)
}

func id(u pgtype.UUID) string {
	if !u.Valid {
		return ""
	}

	return u.String()
}

// created is when a row with a UUIDv7 ID was made.
func created(u pgtype.UUID) string {
	t, ok := models.IDTime(u)
	if !ok {
		return ""
	}

	return stamp(t)
}

// decimal formats minor units of currency with a decimal point:
// 125050 RSD is "1250.50".
func decimal(minor int64, currency string) string {
	n := models.MinorUnits(currency)
	neg := minor < 0
	u := uint64(minor)
	if neg {
		u = uint64(-minor)
	}

	digits := strconv.FormatUint(u, 10)
	if n > 0 {
		if len(digits) <= n {
			digits = strings.Repeat("0", n-len(digits)+1) + digits
		}

		digits = digits[:len(digits)-n] + "." + digits[len(digits)-n:]
	}

	if neg {
		return "-" + digits
	}

	return digits
}

// Profile is profil.json.
type Profile struct {
	Email             string     `json:"email"`
	DisplayName       string     `json:"display_name"`
	EmailVerifiedAt   string     `json:"email_verified_at,omitempty"`
	Currency          string     `json:"currency"`
	SecondaryCurrency string     `json:"secondary_currency,omitempty"`
	ReportScope       string     `json:"report_scope"`
	EmailPrefs        EmailPrefs `json:"email_preferences"`
	AppPrefs          AppPrefs   `json:"app_notification_preferences"`
	Household         Household  `json:"household"`
	TwoFactor         bool       `json:"two_factor"`
	// Photo names the profile photo's file in the ZIP; absent for none.
	Photo string `json:"photo,omitempty"`
}

// EmailPrefs are the notification emails the user wants.
type EmailPrefs struct {
	MonthlyReport bool `json:"monthly_report"`
	Security      bool `json:"security"`
	Household     bool `json:"household"`
}

// AppPrefs are the optional notifications the user wants in the inbox.
type AppPrefs struct {
	MonthlyReport   bool `json:"monthly_report"`
	ExpenseAssigned bool `json:"expense_assigned"`
	ChequeDue       bool `json:"cheque_due"`
}

// Household is the user's household.
type Household struct {
	Name     string `json:"name"`
	JoinedAt string `json:"joined_at,omitempty"`
}

func profileOf(p repo.Profile) Profile {
	out := Profile{
		Email: p.Email, DisplayName: p.DisplayName, EmailVerifiedAt: stamp(p.EmailVerifiedAt),
		Currency: p.Currency, SecondaryCurrency: p.SecondaryCurrency, ReportScope: p.ReportScope,
		EmailPrefs: EmailPrefs{MonthlyReport: p.EmailPrefs.Reports, Security: p.EmailPrefs.Security, Household: p.EmailPrefs.Household},
		AppPrefs:   AppPrefs{MonthlyReport: p.AppPrefs.Reports, ExpenseAssigned: p.AppPrefs.Expenses, ChequeDue: p.AppPrefs.Cheques},
		Household:  Household{Name: p.HouseholdName, JoinedAt: stamp(p.JoinedAt)},
		TwoFactor:  p.TwoFactor,
	}
	if p.PhotoKey != "" {
		out.Photo = FilePhoto
	}

	return out
}

// Expense is an entry of troskovi.json. Amounts are in minor units of
// Currency.
type Expense struct {
	ID string `json:"id"`
	// Role is owner (the user's own), added_for (the user added it for
	// Owner), split (Owner's bill, split with the user) or bookmarked
	// (Owner's, which the user only bookmarked).
	Role     string `json:"role"`
	Owner    string `json:"owner"`
	AddedBy  string `json:"added_by,omitempty"`
	Merchant string `json:"merchant"`
	TaxID    string `json:"tax_id,omitempty"`
	Location string `json:"location,omitempty"`
	IssuedAt string `json:"issued_at"`
	AddedAt  string `json:"added_at,omitempty"`
	Total    int64  `json:"total"`
	// Outside is what people outside the household had of the bill and
	// paid back, which isn't the household's spending; absent when none.
	Outside       int64  `json:"outside,omitempty"`
	Currency      string `json:"currency"`
	InvoiceNumber string `json:"invoice_number,omitempty"`
	ReceiptURL    string `json:"receipt_url,omitempty"`
	// InvoiceType is a fiscal receipt's invoice type: 0 normal, 4
	// advance; absent when it isn't known.
	InvoiceType *int16 `json:"invoice_type,omitempty"`
	// PaymentMethods are how a fiscal receipt was paid (card, cheque,
	// cash, instant, transfer, voucher, other); absent when unknown.
	PaymentMethods []string `json:"payment_methods,omitempty"`
	Group          string   `json:"group,omitempty"`
	Items          []Item   `json:"items"`
	// YourPart is the user's part of the bill: Total less Outside unless
	// it is split.
	YourPart int64 `json:"your_part"`
	// Split is how the bill is split among members; absent when it isn't.
	Split *Split `json:"split,omitempty"`
	// Plan is how the bill is paid over time; absent when it was paid at
	// once.
	Plan *Plan `json:"payment_plan,omitempty"`
	// Bookmark is the user's bookmark on it; absent when they have none.
	Bookmark *Bookmark `json:"bookmark,omitempty"`
}

// Plan is a bill paid in installments: card installments, cheques, a
// deferred payment or another arrangement, the whole bill's.
type Plan struct {
	Method       string        `json:"method"`
	Fee          int64         `json:"fee"`
	Bank         string        `json:"bank,omitempty"`
	Installments []Installment `json:"installments"`
}

// Installment is one part of a Plan.
type Installment struct {
	N            int    `json:"n"`
	DueOn        string `json:"due_on"`
	Amount       int64  `json:"amount"`
	Fee          int64  `json:"fee"`
	ChequeNumber string `json:"cheque_number,omitempty"`
	Uncashed     bool   `json:"uncashed,omitempty"`
}

// Split is how a bill is divided among household members.
type Split struct {
	Mode  string       `json:"mode"`
	Parts []SplitShare `json:"parts"`
}

// SplitShare is one member's part of a split bill.
type SplitShare struct {
	Member string `json:"member"`
	Amount int64  `json:"amount"`
}

// Item is a line of an Expense.
type Item struct {
	Name     string      `json:"name"`
	Quantity json.Number `json:"quantity"`
	Total    int64       `json:"total"`
	// OutsideQuantity and OutsideTotal are how much of the line people
	// outside the household had; absent when none.
	OutsideQuantity json.Number `json:"outside_quantity,omitempty"`
	OutsideTotal    int64       `json:"outside_total,omitempty"`
	// Split is each member's part of the line of a bill split by items;
	// absent otherwise.
	Split []SplitShare `json:"split,omitempty"`
	// YourPart is yours of it, for the CSV.
	YourPart *int64 `json:"-"`
	Category string `json:"category,omitempty"`
	Group    string `json:"category_group,omitempty"`
	GTIN     string `json:"gtin,omitempty"`
}

// Bookmark is the user's bookmark on an expense: when they set it.
type Bookmark struct {
	CreatedAt string `json:"created_at"`
}

// expenses are the expenses, as troskovi.json and stavke.csv write them.
type expenses struct {
	list  []Expense
	data  repo.Data
	loc   *time.Location
	cats  map[pgtype.UUID]repo.Category
	group map[pgtype.UUID]string
}

func newExpenses(d repo.Data, loc *time.Location) *expenses {
	ex := &expenses{data: d, loc: loc, cats: map[pgtype.UUID]repo.Category{}, group: map[pgtype.UUID]string{}, list: []Expense{}}
	for _, c := range d.Categories {
		ex.cats[c.ID] = c
	}
	for _, g := range d.Groups {
		ex.group[g.ID] = g.Name
	}

	for _, e := range d.Expenses {
		out := Expense{
			ID: id(e.ID), Role: e.Role, Owner: e.OwnerName, AddedBy: e.AddedByName, Merchant: e.Merchant,
			TaxID: e.TaxID, Location: e.Location, IssuedAt: stamp(e.IssuedAt), AddedAt: created(e.ID),
			Total: e.Total, Outside: e.Outside, Currency: e.Currency, InvoiceNumber: e.InvoiceNumber, ReceiptURL: e.URL,
			PaymentMethods: e.PaymentMethods, Group: ex.group[e.GroupID], Items: []Item{}, YourPart: e.YourPart,
		}
		if e.InvoiceType.Valid {
			out.InvoiceType = &e.InvoiceType.Int16
		}
		if e.SplitMode != "" {
			out.Split = &Split{Mode: e.SplitMode, Parts: []SplitShare{}}
			for _, sh := range e.Split {
				out.Split.Parts = append(out.Split.Parts, SplitShare{Member: sh.Name, Amount: sh.Amount})
			}
		}
		if e.Plan != nil {
			out.Plan = &Plan{Method: e.Plan.Method, Fee: e.Plan.Fee, Bank: e.Plan.Bank, Installments: []Installment{}}
			for _, in := range e.Plan.Installments {
				out.Plan.Installments = append(out.Plan.Installments, Installment{
					N: in.N, DueOn: in.DueOn.Format(time.DateOnly), Amount: in.Amount, Fee: in.Fee,
					ChequeNumber: in.ChequeNumber, Uncashed: in.Uncashed,
				})
			}
		}
		if e.Bookmark != nil {
			out.Bookmark = &Bookmark{CreatedAt: stamp(e.Bookmark.CreatedAt)}
		}
		for _, it := range e.Items {
			c := ex.cats[it.CategoryID]
			line := Item{
				Name: it.Name, Quantity: json.Number(it.Quantity), Total: it.Total,
				Category: c.Name, Group: ex.group[c.GroupID], GTIN: it.GTIN,
			}
			if it.OutsideTotal != 0 {
				line.OutsideQuantity, line.OutsideTotal = json.Number(it.OutsideQuantity), it.OutsideTotal
			}
			for _, sh := range it.Split {
				line.Split = append(line.Split, SplitShare{Member: sh.Name, Amount: sh.Amount})
			}
			if it.YourPart.Valid {
				part := it.YourPart.Int64
				line.YourPart = &part
			}
			out.Items = append(out.Items, line)
		}

		ex.list = append(ex.list, out)
	}

	return ex
}

// linePart is the user's part of an item line of total on a bill of
// bill, of which theirs is part: in proportion, rounded half away from
// zero as the database rounds it.
func linePart(total, part, bill int64) int64 {
	if part == bill || bill == 0 {
		return total
	}

	r := new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(total), big.NewInt(part)), big.NewInt(bill))
	n, d := r.Num(), r.Denom()
	q, m := new(big.Int).QuoRem(n, d, new(big.Int))
	if new(big.Int).Mul(new(big.Int).Abs(m), big.NewInt(2)).Cmp(d) >= 0 {
		q.Add(q, big.NewInt(int64(n.Sign())))
	}

	return q.Int64()
}

// csvHeader are stavke.csv's columns.
var csvHeader = []string{
	"expense_id", "role", "date", "merchant", "item", "quantity", "total_minor", "total", "currency",
	"category", "category_group", "gtin", "your_part_minor", "payment_plan", "installments", "outside_minor",
}

// csv writes stavke.csv: one row per item.
func (ex *expenses) csv(w io.Writer) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(csvHeader); err != nil {
		return err
	}

	for _, e := range ex.list {
		date := ""
		if t, err := time.Parse(time.RFC3339, e.IssuedAt); err == nil {
			date = t.In(ex.loc).Format(time.DateOnly)
		}

		// The plan's method and number of installments, on each of its
		// expense's rows; empty when it was paid at once.
		method, count := "", ""
		if e.Plan != nil {
			method, count = e.Plan.Method, strconv.Itoa(len(e.Plan.Installments))
		}

		for _, it := range e.Items {
			part := linePart(it.Total-it.OutsideTotal, e.YourPart, e.Total-e.Outside)
			if it.YourPart != nil {
				part = *it.YourPart
			}

			if err := cw.Write([]string{
				e.ID, e.Role, date, e.Merchant, it.Name, string(it.Quantity), strconv.FormatInt(it.Total, 10),
				decimal(it.Total, e.Currency), e.Currency, it.Category, it.Group, it.GTIN,
				strconv.FormatInt(part, 10), method, count,
				strconv.FormatInt(it.OutsideTotal, 10),
			}); err != nil {
				return err
			}
		}
	}

	cw.Flush()

	return cw.Error()
}

// Categories is kategorije.json: the categories and groups the exported
// expenses are in.
type Categories struct {
	Categories []Category `json:"categories"`
	Groups     []Group    `json:"groups"`
}

// Category is a category of Categories.
type Category struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	GroupID string `json:"group_id"`
}

// Group is a group of Categories.
type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func categoriesOf(d repo.Data) Categories {
	out := Categories{Categories: []Category{}, Groups: []Group{}}
	for _, c := range d.Categories {
		out.Categories = append(out.Categories, Category{ID: id(c.ID), Name: c.Name, GroupID: id(c.GroupID)})
	}
	for _, g := range d.Groups {
		out.Groups = append(out.Groups, Group{ID: id(g.ID), Name: g.Name})
	}

	return out
}

// Session is an entry of sesije.json.
type Session struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at,omitempty"`
	ExpiresAt string `json:"expires_at"`
	UserAgent string `json:"user_agent"`
	IP        string `json:"ip,omitempty"`
	DeviceID  string `json:"device_id"`
}

func sessionsOf(list []repo.Session) []Session {
	out := []Session{}
	for _, s := range list {
		out = append(out, Session{
			ID: id(s.ID), CreatedAt: created(s.ID), ExpiresAt: stamp(s.ExpiresAt),
			UserAgent: s.UserAgent, IP: s.IP, DeviceID: id(s.DeviceID),
		})
	}

	return out
}

// Devices is uredjaji.json: the browsers push notifications go to (only
// their push service's host), and each device's display settings.
type Devices struct {
	Push     []PushDevice     `json:"push_subscriptions"`
	Settings []DeviceSettings `json:"display_settings"`
}

// PushDevice is a browser subscribed to push notifications.
type PushDevice struct {
	Host      string `json:"host"`
	CreatedAt string `json:"created_at"`
}

// DeviceSettings are a device's display settings.
type DeviceSettings struct {
	DeviceID  string   `json:"device_id"`
	FontSize  int      `json:"font_size"`
	ColorMode string   `json:"color_mode"`
	Accent    string   `json:"accent"`
	Theme     string   `json:"theme"`
	MenuIcons bool     `json:"menu_icons"`
	PhoneTabs []string `json:"phone_tabs"`
	UpdatedAt string   `json:"updated_at"`
}

func devicesOf(d repo.Data) Devices {
	out := Devices{Push: []PushDevice{}, Settings: []DeviceSettings{}}
	for _, s := range d.Subscriptions {
		host := ""
		if u, err := url.Parse(s.Endpoint); err == nil {
			host = u.Hostname()
		}

		out.Push = append(out.Push, PushDevice{Host: host, CreatedAt: stamp(s.CreatedAt)})
	}
	for _, s := range d.Settings {
		out.Settings = append(out.Settings, DeviceSettings{
			DeviceID: id(s.DeviceID), FontSize: s.FontSize, ColorMode: s.ColorMode, Accent: s.Accent, Theme: s.Theme, MenuIcons: s.MenuIcons, PhoneTabs: s.PhoneTabs, UpdatedAt: stamp(s.UpdatedAt),
		})
	}

	return out
}

// Notification is an entry of obavestenja.json.
type Notification struct {
	Kind        string `json:"kind"`
	CreatedAt   string `json:"created_at"`
	ReadAt      string `json:"read_at,omitempty"`
	ReportMonth string `json:"report_month,omitempty"`
	ExpenseID   string `json:"expense_id,omitempty"`
	Merchant    string `json:"merchant,omitempty"`
	Actor       string `json:"actor,omitempty"`
	ExportID    string `json:"export_id,omitempty"`
	Installment int    `json:"installment,omitempty"`
}

func notificationsOf(list []repo.Notification) []Notification {
	out := []Notification{}
	for _, n := range list {
		month := ""
		if !n.ReportMonth.IsZero() {
			month = n.ReportMonth.Format("2006-01")
		}

		out = append(out, Notification{
			Kind: n.Kind, CreatedAt: stamp(n.CreatedAt), ReadAt: stamp(n.ReadAt), ReportMonth: month,
			ExpenseID: id(n.ExpenseID), Merchant: n.Merchant, Actor: n.ActorName, ExportID: id(n.ExportID),
			Installment: n.Installment,
		})
	}

	return out
}

// Invite is an entry of pozivnice.json.
type Invite struct {
	// Role is created (the user made it) or used (they registered with
	// it).
	Role      string `json:"role"`
	CreatedAt string `json:"created_at"`
	Used      bool   `json:"used"`
	UsedAt    string `json:"used_at,omitempty"`
	RevokedAt string `json:"revoked_at,omitempty"`
}

func invitesOf(list []repo.Invite) []Invite {
	out := []Invite{}
	for _, in := range list {
		out = append(out, Invite{
			Role: in.Role, CreatedAt: stamp(in.CreatedAt), Used: !in.UsedAt.IsZero(),
			UsedAt: stamp(in.UsedAt), RevokedAt: stamp(in.RevokedAt),
		})
	}

	return out
}

// Subscription is an entry of pretplate.json.
type Subscription struct {
	// Role is owner, or added_for one the user added for another member.
	Role   string `json:"role"`
	Owner  string `json:"owner"`
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
	// AmountText is Amount in the currency's units, e.g. "1199.00".
	AmountText string `json:"amount_text"`
	Currency   string `json:"currency"`
	Period     string `json:"period"`
	Months     int    `json:"months,omitempty"`
	NextDueOn  string `json:"next_due_on"`
	Website    string `json:"website,omitempty"`
	Cancelled  string `json:"cancelled_at,omitempty"`
	CreatedAt  string `json:"created_at"`
}

func subscriptionsOf(list []repo.Recurring) []Subscription {
	out := []Subscription{}
	for _, r := range list {
		out = append(out, Subscription{
			Role: r.Role, Owner: r.OwnerName, Name: r.Name, Amount: r.Amount, AmountText: decimal(r.Amount, r.Currency),
			Currency: r.Currency, Period: r.Period, Months: r.Months, NextDueOn: r.NextDueOn.Format(time.DateOnly),
			Website: r.Website, Cancelled: stamp(r.CancelledAt), CreatedAt: stamp(r.CreatedAt),
		})
	}

	return out
}
