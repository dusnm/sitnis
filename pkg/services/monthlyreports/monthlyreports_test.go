package monthlyreports

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/pdfreport"
	repo "sitnis/pkg/repositories/monthlyreports"
	"sitnis/pkg/repositories/stats"
	"sitnis/pkg/services/notifications"
	"sitnis/pkg/services/reports"
	"sitnis/pkg/storage"
)

var belgrade, _ = time.LoadLocation("Europe/Belgrade")

// store keeps reports in memory, one per user and month.
type store struct {
	users   []repo.Candidate
	reports []models.MonthlyReport
	// muted are users who turned report notifications off.
	muted map[pgtype.UUID]bool
}

func (s *store) Candidates(_ context.Context, month time.Time, user pgtype.UUID) ([]repo.Candidate, error) {
	var out []repo.Candidate
	for _, c := range s.users {
		if user.Valid && c.UserID != user {
			continue
		}

		if s.has(c.UserID, month) {
			continue
		}

		out = append(out, c)
	}

	return out, nil
}

func (s *store) has(user pgtype.UUID, month time.Time) bool {
	for _, r := range s.reports {
		if r.UserID == user && r.Month.Equal(month) {
			return true
		}
	}

	return false
}

func (s *store) Create(_ context.Context, r models.MonthlyReport) (models.MonthlyReport, models.Notification, error) {
	if s.has(r.UserID, r.Month) {
		return r, models.Notification{}, errors.New("duplicate")
	}

	r.ID = models.NewID()
	s.reports = append(s.reports, r)
	if s.muted[r.UserID] {
		return r, models.Notification{}, nil
	}

	return r, models.Notification{ID: models.NewID(), UserID: r.UserID, Kind: models.NotifyMonthlyReport, ReportID: r.ID}, nil
}

func (s *store) Remove(_ context.Context, month time.Time, user pgtype.UUID) ([]string, error) {
	var keys []string
	kept := s.reports[:0]
	for _, r := range s.reports {
		if r.Month.Equal(month) && (!user.Valid || r.UserID == user) {
			keys = append(keys, r.StorageKey)
			continue
		}
		kept = append(kept, r)
	}
	s.reports = kept

	return keys, nil
}

func (s *store) List(context.Context, pgtype.UUID, int, int) ([]models.MonthlyReport, int, error) {
	return s.reports, len(s.reports), nil
}

func (s *store) Get(_ context.Context, user, id pgtype.UUID) (models.MonthlyReport, error) {
	for _, r := range s.reports {
		if r.ID == id && r.UserID == user {
			return r, nil
		}
	}

	return models.MonthlyReport{}, ErrNotFound
}

// reporter answers with base, in RSD unless base says otherwise.
type reporter struct {
	queries []reports.Query
	base    reports.Report
}

func (r *reporter) Report(_ context.Context, _ models.Scope, q reports.Query) (reports.Report, error) {
	r.queries = append(r.queries, q)
	cur, prev, err := reports.Resolve(q.Spec, time.Date(2026, 12, 5, 12, 0, 0, 0, belgrade), belgrade)

	out := r.base
	out.Period, out.Previous, out.Total, out.Count = cur, prev, 10000, 1
	if out.Currency == "" {
		out.Currency = "RSD"
	}

	return out, err
}

// expenses has one expense, by owner, for household.
type expenses struct {
	extra     *[]models.Expense // listed after the receipt from Maxi
	owner     pgtype.UUID
	household pgtype.UUID
	filters   *[]models.ExpenseFilter
}

func (e expenses) List(_ context.Context, household pgtype.UUID, f models.ExpenseFilter) ([]models.Expense, models.Totals, error) {
	*e.filters = append(*e.filters, f)
	if household != e.household || (f.OwnerID.Valid && f.OwnerID != e.owner) {
		return nil, models.Totals{}, nil
	}

	list := []models.Expense{{
		OwnerID: e.owner, IssuedAt: f.From.Add(time.Hour), Merchant: "Maxi", Total: 10000, Currency: "RSD",
		Items: []models.Item{{Name: "Hleb", Quantity: 1000, Total: 10000, CategoryName: "Hrana i piće"}},
	}}
	if e.extra != nil {
		list = append(list, *e.extra...)
	}

	return list, models.Totals{Count: len(list)}, nil
}

type groups struct {
	list  []models.CategoryGroup
	calls *int
}

func (g groups) Groups(context.Context, pgtype.UUID) ([]models.CategoryGroup, error) {
	*g.calls++
	return g.list, nil
}

type households struct{ h models.Household }

func (h households) Get(context.Context, pgtype.UUID) (models.Household, error) { return h.h, nil }

type files struct{ m map[string][]byte }

func (f *files) Put(_ context.Context, key string, r io.Reader, _ storage.Info) error {
	b, _ := io.ReadAll(r)
	f.m[key] = b

	return nil
}

func (f *files) Get(_ context.Context, key string) (io.ReadCloser, storage.Info, error) {
	b, ok := f.m[key]
	if !ok {
		return nil, storage.Info{}, storage.ErrNotFound
	}

	return io.NopCloser(bytes.NewReader(b)), storage.Info{Size: int64(len(b))}, nil
}

func (f *files) Delete(_ context.Context, key string) error {
	delete(f.m, key)
	return nil
}

type pusher struct{ to []pgtype.UUID }

func (p *pusher) Push(_ context.Context, user pgtype.UUID, _ notifications.Message) (int, error) {
	p.to = append(p.to, user)
	return 1, nil
}

type locker struct{ held bool }

func (l *locker) TryLock(context.Context) (func(), bool, error) {
	if l.held {
		return func() {}, false, nil
	}

	return func() {}, true, nil
}

type fixture struct {
	svc            *Service
	store          *store
	reporter       *reporter
	filters        []models.ExpenseFilter
	extra          []models.Expense
	groups         []models.CategoryGroup
	groupCalls     int
	files          *files
	pusher         *pusher
	lock           *locker
	ana, ivan, tea repo.Candidate
}

// newFixture: Ana and Ivan share a household where only Ana added an
// expense; Tea is alone and added none. Ivan wants his own expenses only.
func newFixture() *fixture {
	shared, alone := models.NewID(), models.NewID()
	f := &fixture{
		ana:  repo.Candidate{UserID: models.NewID(), HouseholdID: shared, DisplayName: "Ana", Scope: models.ReportHousehold},
		ivan: repo.Candidate{UserID: models.NewID(), HouseholdID: shared, DisplayName: "Ivan", Scope: models.ReportOwn},
		tea:  repo.Candidate{UserID: models.NewID(), HouseholdID: alone, DisplayName: "Tea", Scope: models.ReportHousehold},
	}

	f.store = &store{users: []repo.Candidate{f.ana, f.ivan, f.tea}}
	f.reporter = &reporter{}
	f.files = &files{m: map[string][]byte{}}
	f.pusher = &pusher{}
	f.lock = &locker{}
	f.svc = New(Deps{
		Store: f.store, Reports: f.reporter,
		Expenses:   expenses{owner: f.ana.UserID, household: shared, filters: &f.filters, extra: &f.extra},
		Groups:     groups{list: f.groups, calls: &f.groupCalls},
		Households: households{models.Household{ID: shared, Name: "Kuća", Members: []models.Member{{UserID: f.ana.UserID, DisplayName: "Ana"}, {UserID: f.ivan.UserID, DisplayName: "Ivan"}}}},
		Files:      f.files, Pusher: f.pusher, Locker: f.lock, Location: belgrade, Logger: slog.New(slog.DiscardHandler),
	})
	f.svc.now = func() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, belgrade) }

	return f
}

func TestGenerate(t *testing.T) {
	f := newFixture()
	ctx := context.Background()

	sum, err := f.svc.Generate(ctx, Options{})
	if err != nil {
		t.Fatal(err)
	}

	if want := time.Date(2026, 11, 1, 0, 0, 0, 0, belgrade); !sum.Month.Equal(want) {
		t.Errorf("month %v, want %v", sum.Month, want)
	}

	// Ana gets the household's; Ivan (own only) and Tea had nothing.
	if sum.Made != 1 || sum.Empty != 2 || sum.Failed != 0 {
		t.Fatalf("summary %+v, want 1 made, 2 empty", sum)
	}

	if len(f.store.reports) != 1 || f.store.reports[0].UserID != f.ana.UserID {
		t.Fatalf("reports %+v, want Ana's", f.store.reports)
	}

	if len(f.pusher.to) != 1 || f.pusher.to[0] != f.ana.UserID {
		t.Errorf("pushed to %v, want Ana", f.pusher.to)
	}

	for _, q := range f.reporter.queries {
		if q.Spec.Kind != reports.CalendarMonth || q.Spec.Offset != -1 {
			t.Errorf("spec %+v, want last calendar month", q.Spec)
		}
	}

	if len(f.reporter.queries) != 1 {
		t.Errorf("%d summaries, want only Ana's (the others had no expenses)", len(f.reporter.queries))
	}

	if o := f.filters[1].OwnerID; o != f.ivan.UserID {
		t.Errorf("Ivan's report covers %v, want only his own", o)
	}

	if from := f.filters[0].From; !from.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, belgrade)) || f.filters[0].OwnerID.Valid {
		t.Errorf("Ana's filter %+v, want all of November's household expenses", f.filters[0])
	}

	m, body, err := f.svc.Open(ctx, f.ana.UserID, f.store.reports[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(body)
	if !bytes.HasPrefix(b, []byte("%PDF-")) || m.Size != int64(len(b)) {
		t.Errorf("stored %d bytes, size %d", len(b), m.Size)
	}

	if _, _, err := f.svc.Open(ctx, f.ivan.UserID, f.store.reports[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Ivan opened Ana's report: %v", err)
	}

	// Again: nothing new, nothing pushed twice.
	if sum, err = f.svc.Generate(ctx, Options{}); err != nil || sum.Made != 0 {
		t.Errorf("second run %+v, %v; want nothing made", sum, err)
	}

	if len(f.pusher.to) != 1 {
		t.Errorf("pushed %d times", len(f.pusher.to))
	}

	// Forced: Ana's is made again, the old file deleted.
	old := f.store.reports[0].StorageKey
	f.svc.now = func() time.Time { return time.Date(2026, 12, 5, 13, 0, 0, 0, belgrade) }
	if sum, err = f.svc.Generate(ctx, Options{User: f.ana.UserID, Force: true}); err != nil || sum.Made != 1 {
		t.Errorf("forced run %+v, %v; want 1 made", sum, err)
	}

	if _, ok := f.files.m[old]; ok || len(f.files.m) != 1 || len(f.store.reports) != 1 {
		t.Errorf("after forcing: %d files, %d reports, old file kept %v", len(f.files.m), len(f.store.reports), ok)
	}
}

// A user who turned report notifications off still gets the report, but
// no inbox entry and so no push.
func TestGenerateMuted(t *testing.T) {
	f := newFixture()
	f.store.muted = map[pgtype.UUID]bool{f.ana.UserID: true}

	sum, err := f.svc.Generate(context.Background(), Options{})
	if err != nil || sum.Made != 1 {
		t.Fatalf("summary %+v, %v", sum, err)
	}

	if len(f.pusher.to) != 0 {
		t.Errorf("pushed to %v, want nobody", f.pusher.to)
	}
}

func TestGenerateRefuses(t *testing.T) {
	f := newFixture()
	ctx := context.Background()

	for _, m := range []time.Time{
		time.Date(2026, 12, 20, 0, 0, 0, 0, belgrade),
		time.Date(2027, 1, 15, 0, 0, 0, 0, belgrade),
	} {
		if _, err := f.svc.Generate(ctx, Options{Month: m}); !errors.Is(err, ErrMonth) {
			t.Errorf("%v: %v, want ErrMonth", m, err)
		}
	}

	f.lock.held = true
	if _, err := f.svc.Generate(ctx, Options{}); !errors.Is(err, ErrLocked) {
		t.Errorf("locked: %v", err)
	}
}

func TestNextMonthly(t *testing.T) {
	cfg := DefaultSchedule()
	cases := []struct{ now, want time.Time }{
		{time.Date(2026, 12, 5, 12, 0, 0, 0, belgrade), time.Date(2027, 1, 1, 6, 0, 0, 0, belgrade)},
		{time.Date(2026, 12, 1, 5, 59, 0, 0, belgrade), time.Date(2026, 12, 1, 6, 0, 0, 0, belgrade)},
		{time.Date(2026, 12, 1, 6, 0, 0, 0, belgrade), time.Date(2027, 1, 1, 6, 0, 0, 0, belgrade)},
		// 1 April 06:00 is in summer time, 31 March in winter.
		{time.Date(2026, 3, 20, 12, 0, 0, 0, belgrade), time.Date(2026, 4, 1, 6, 0, 0, 0, belgrade)},
	}

	for _, c := range cases {
		if got := cfg.NextMonthly(c.now); !got.Equal(c.want) {
			t.Errorf("NextMonthly(%v) = %v, want %v", c.now, got, c.want)
		}
	}

	if got := LastMonth(time.Date(2026, 1, 1, 0, 30, 0, 0, belgrade), belgrade); !got.Equal(time.Date(2025, 12, 1, 0, 0, 0, 0, belgrade)) {
		t.Errorf("LastMonth = %v", got)
	}
}

func TestBuildNotes(t *testing.T) {
	list := &models.RateList{No: 231, Date: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC),
		Rates: map[string]models.Rate{"EUR": {Unit: 1, Middle: big.NewRat(1176467, 10000)}}}

	cases := []struct {
		name string
		base reports.Report
		want string
	}{
		{"in euros", reports.Report{Currency: "EUR", Rates: list, RatesUsed: []string{"EUR"}},
			"Iznosi su preračunati po srednjem kursu NBS br. 231 od 03.12.2026. (EUR)."},
		{"no rate for CHF", reports.Report{Requested: "CHF"},
			"Izveštaj je u dinarima: za CHF nije bilo kursa."},
		{"dinars only", reports.Report{}, ""},
	}

	for _, c := range cases {
		f := newFixture()
		f.reporter.base = c.base
		month := time.Date(2026, 11, 1, 0, 0, 0, 0, belgrade)

		d, ok, err := f.svc.build(context.Background(), f.ana, month, -1)
		if err != nil || !ok {
			t.Fatalf("%s: %v, %v", c.name, ok, err)
		}

		if d.RatesNote != c.want {
			t.Errorf("%s: note %q, want %q", c.name, d.RatesNote, c.want)
		}

		if want := c.base.Currency; want != "" && d.Currency != want {
			t.Errorf("%s: currency %s, want %s", c.name, d.Currency, want)
		}
	}
}

// The report lists spending by group and by category; uncategorized
// spending and a group's receipts without items are named.
func TestBuildShares(t *testing.T) {
	groceries, food := models.NewID(), models.NewID()
	f := newFixture()
	f.reporter.base = reports.Report{
		Groups: []reports.CategoryLine{
			{ID: groceries, Name: "Namirnice", Total: 7000, Previous: 5000}, {Total: 3000}, {ID: models.NewID(), Name: "Prevoz"},
		},
		Categories: []reports.CategoryLine{
			{ID: food, Name: "Hleb", Total: 4000}, {ID: groceries, Name: "Namirnice", Total: 3000, WholeBill: true}, {Total: 3000},
		},
	}

	d, ok, err := f.svc.build(context.Background(), f.ana, time.Date(2026, 11, 1, 0, 0, 0, 0, belgrade), -1)
	if err != nil || !ok {
		t.Fatalf("%v, %v", ok, err)
	}

	wantGroups := []pdfreport.CategoryLine{{Name: "Namirnice", Total: 7000, Previous: 5000}, {Name: uncategorized, Total: 3000}}
	if !slices.Equal(d.Groups, wantGroups) {
		t.Errorf("groups %+v", d.Groups)
	}

	wantCats := []pdfreport.CategoryLine{{Name: "Hleb", Total: 4000}, {Name: "Namirnice · " + wholeBill, Total: 3000}, {Name: uncategorized, Total: 3000}}
	if !slices.Equal(d.Categories, wantCats) {
		t.Errorf("categories %+v", d.Categories)
	}
}

// A receipt without items is listed with its group's name; groups are
// looked up only for such a receipt.
func TestBuildMissingItems(t *testing.T) {
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, belgrade)
	f := newFixture()
	if _, _, err := f.svc.build(context.Background(), f.ana, month, -1); err != nil || f.groupCalls != 0 {
		t.Fatalf("%d group lookups, %v", f.groupCalls, err)
	}

	groceries := models.NewID()
	f = newFixture()
	f.groups = []models.CategoryGroup{{ID: groceries, Name: "Namirnice"}}
	f.svc.d.Groups = groups{list: f.groups, calls: &f.groupCalls}
	f.extra = []models.Expense{
		{IssuedAt: month.Add(48 * time.Hour), Merchant: "Pijaca", Total: 5000, Currency: "RSD", GroupID: groceries},
		{IssuedAt: month.Add(72 * time.Hour), Merchant: "Pekara", Total: 300, Currency: "RSD"},
	}

	d, ok, err := f.svc.build(context.Background(), f.ana, month, -1)
	if err != nil || !ok || f.groupCalls != 1 {
		t.Fatalf("%v, %v, %d group lookups", ok, err, f.groupCalls)
	}

	if len(d.Expenses) != 3 || d.Expenses[0].Group != "" || d.Expenses[1].Group != "Namirnice" || len(d.Expenses[1].Items) != 0 ||
		d.Expenses[2].Group != "" {
		t.Fatalf("expenses %+v", d.Expenses)
	}
}

// plans has installments due in the household, and records the filters
// it was asked for.
type plans struct {
	household pgtype.UUID
	list      []stats.Installment
	filters   *[]stats.Filter
}

func (p plans) Installments(_ context.Context, f stats.Filter) ([]stats.Installment, error) {
	*p.filters = append(*p.filters, f)
	if f.HouseholdID != p.household {
		return nil, nil
	}

	return p.list, nil
}

// The report counts spending when paid: the month's installments are
// listed, a planned purchase says what it pays this month, the fees have
// a line of their own, and installments alone make a report.
func TestBuildInstallments(t *testing.T) {
	month := time.Date(2026, 11, 1, 0, 0, 0, 0, belgrade)
	tv, older := models.NewID(), models.NewID()

	f := newFixture()
	var filters []stats.Filter
	due := []stats.Installment{
		{ExpenseID: older, Merchant: "Gigatron", N: 3, Count: 12, DueOn: time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC), Amount: 500000, Fee: 5000, Currency: "RSD"},
		{ExpenseID: tv, Merchant: "Tehnomanija", N: 1, Count: 4, DueOn: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), Amount: 2500000, Currency: "RSD"},
	}
	f.svc.d.Plans = plans{household: f.ana.HouseholdID, filters: &filters, list: due}
	f.extra = []models.Expense{{ID: tv, IssuedAt: month.Add(48 * time.Hour), Merchant: "Tehnomanija", Total: 10000000, Currency: "RSD",
		Plan: &models.Plan{Method: "card"}}}
	f.reporter.base = reports.Report{
		Categories: []reports.CategoryLine{{Total: 5000, Fees: true}},
		Groups:     []reports.CategoryLine{{Total: 5000, Fees: true}},
	}

	d, ok, err := f.svc.build(context.Background(), f.ana, month, -1)
	if err != nil || !ok {
		t.Fatalf("%v, %v", ok, err)
	}

	if q := f.reporter.queries[0]; q.Basis != stats.Paid {
		t.Errorf("basis %q, want paid", q.Basis)
	}

	if len(filters) != 1 || filters[0].Owner.Valid || !filters[0].From.Equal(month) || !filters[0].To.Equal(month.AddDate(0, 1, 0)) {
		t.Errorf("installments asked for %+v", filters)
	}

	want := []pdfreport.Installment{
		{DueOn: time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC), Merchant: "Gigatron", N: 3, Count: 12, Amount: 500000, Fee: 5000, Currency: "RSD"},
		{DueOn: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC), Merchant: "Tehnomanija", N: 1, Count: 4, Amount: 2500000, Currency: "RSD"},
	}
	if !slices.Equal(d.Installments, want) {
		t.Errorf("installments %+v", d.Installments)
	}

	if len(d.Expenses) != 2 || d.Expenses[0].Planned || !d.Expenses[1].Planned || d.Expenses[1].ThisMonth != 2500000 {
		t.Errorf("expenses %+v", d.Expenses)
	}

	if len(d.Categories) != 1 || d.Categories[0].Name != fees || len(d.Groups) != 1 || d.Groups[0].Name != fees {
		t.Errorf("categories %+v, groups %+v", d.Categories, d.Groups)
	}

	// Tea bought nothing but has an installment due: she gets a report,
	// and Ivan's own asks for his parts.
	f = newFixture()
	filters = nil
	f.svc.d.Plans = plans{household: f.tea.HouseholdID, filters: &filters, list: due[:1]}
	if d, ok, err = f.svc.build(context.Background(), f.tea, month, -1); err != nil || !ok || len(d.Expenses) != 0 || len(d.Installments) != 1 {
		t.Fatalf("Tea: %v, %v, %+v", ok, err, d)
	}

	if _, ok, err = f.svc.build(context.Background(), f.ivan, month, -1); err != nil || ok {
		t.Fatalf("Ivan: %v, %v", ok, err)
	}
	if filters[1].Owner != f.ivan.UserID {
		t.Errorf("Ivan's installments asked for %+v", filters[1])
	}
}
