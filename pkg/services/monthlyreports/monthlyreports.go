// Package monthlyreports makes each user's monthly report: on the 1st, a
// PDF of the month before (see package pdfreport), kept in file storage,
// announced in their inbox, pushed to their browsers and emailed (the PDF
// attached) to those who want it. A report covers
// the user's household or only their own expenses, as they chose
// (users.report_scope). Its totals count spending when paid: a payment
// plan's installments in the month they fall due, listed apart. Users
// with no expenses and no installments in it get none.
package monthlyreports

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	"sitnis/pkg/pdfreport"
	"sitnis/pkg/repositories"
	repo "sitnis/pkg/repositories/monthlyreports"
	"sitnis/pkg/repositories/stats"
	"sitnis/pkg/services/email"
	"sitnis/pkg/services/notifications"
	ratesvc "sitnis/pkg/services/rates"
	"sitnis/pkg/services/reports"
	"sitnis/pkg/storage"
)

var (
	// ErrNotFound means no such report of the user's.
	ErrNotFound = errors.New("monthly report not found")
	// ErrMonth means the month hasn't ended yet.
	ErrMonth = errors.New("only a month that has ended can be reported")
	// ErrLocked means another server is making reports.
	ErrLocked = errors.New("monthly reports are being made elsewhere")
)

// Store keeps the reports; *repositories/monthlyreports.Repository
// implements it.
type Store interface {
	Candidates(ctx context.Context, month time.Time, user pgtype.UUID) ([]repo.Candidate, error)
	Create(ctx context.Context, r models.MonthlyReport) (models.MonthlyReport, models.Notification, error)
	Remove(ctx context.Context, month time.Time, user pgtype.UUID) ([]string, error)
	List(ctx context.Context, userID pgtype.UUID, limit, offset int) ([]models.MonthlyReport, int, error)
	Get(ctx context.Context, userID, id pgtype.UUID) (models.MonthlyReport, error)
}

// Reporter summarizes spending; *services/reports.Service implements it.
type Reporter interface {
	Report(ctx context.Context, sc models.Scope, q reports.Query) (reports.Report, error)
}

// Expenses lists expenses with their items;
// *repositories/expenses.Repository implements it.
type Expenses interface {
	List(ctx context.Context, householdID pgtype.UUID, f models.ExpenseFilter) ([]models.Expense, models.Totals, error)
}

// Plans lists the installments due in a period;
// *repositories/stats.Repository implements it.
type Plans interface {
	Installments(ctx context.Context, f stats.Filter) ([]stats.Installment, error)
}

// Households gives a household's name and members;
// *repositories/households.Repository implements it.
type Households interface {
	Get(ctx context.Context, id pgtype.UUID) (models.Household, error)
}

// Groups lists a household's category groups;
// *repositories/categories.Repository implements it.
type Groups interface {
	Groups(ctx context.Context, householdID pgtype.UUID) ([]models.CategoryGroup, error)
}

// Rates gives the exchange rate list in effect on a day;
// *services/rates.Service implements it.
type Rates interface {
	On(ctx context.Context, day time.Time) (models.RateList, error)
}

// Pusher pushes to a user's browsers; *services/notifications.Service
// implements it.
type Pusher interface {
	Push(ctx context.Context, userID pgtype.UUID, msg notifications.Message) (int, error)
}

// Users reads a user, to email them; *repositories/users.Repository
// implements it.
type Users interface {
	GetByID(ctx context.Context, id pgtype.UUID) (models.User, error)
}

// MaxAttachment is the largest report emailed as an attachment; a bigger
// one is only linked (mail servers refuse large messages).
const MaxAttachment = 10 << 20

// Locker keeps two servers from making reports at once.
type Locker interface {
	TryLock(ctx context.Context) (release func(), ok bool, err error)
}

// Deps are the service's collaborators.
type Deps struct {
	Store      Store
	Reports    Reporter
	Expenses   Expenses
	Plans      Plans // nil lists no installments
	Households Households
	Groups     Groups
	// Rates gives the list each expense converts at (its day's); nil
	// converts none in the list of expenses.
	Rates  Rates
	Files  storage.Storage
	Pusher Pusher
	Locker Locker
	// Mailer emails each new report to its user (who wants it), with
	// Users to read them; nil, or not Enabled, sends none.
	Mailer email.Enqueuer
	Users  Users
	// Location is the households' time zone (Belgrade): months start at
	// its midnight.
	Location *time.Location
	Logger   *slog.Logger
}

// Service makes and serves monthly reports.
type Service struct {
	d   Deps
	now func() time.Time
}

// New creates the service.
func New(d Deps) *Service {
	d.Logger = d.Logger.With("component", "monthly-reports")
	return &Service{d: d, now: time.Now}
}

// Options choose what Generate makes.
type Options struct {
	// Month is any time in the month to report; zero for last month.
	Month time.Time
	// User makes only this user's report; invalid for everyone's.
	User pgtype.UUID
	// Force replaces reports already made for the month.
	Force bool
}

// Summary counts what Generate did.
type Summary struct {
	Month time.Time
	// Made reports; Empty users had no expenses in theirs; Failed ones
	// are logged and tried again on the next run.
	Made, Empty, Failed int
}

// LastMonth is the first day of the month before now's, in loc.
func LastMonth(now time.Time, loc *time.Location) time.Time {
	n := now.In(loc)
	return time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, -1, 0)
}

// Generate makes the reports for a month that has ended, for every user
// who has none yet (or, with Force, again).
func (s *Service) Generate(ctx context.Context, opt Options) (Summary, error) {
	now := s.now()
	month := LastMonth(now, s.d.Location)
	if !opt.Month.IsZero() {
		m := opt.Month.In(s.d.Location)
		month = time.Date(m.Year(), m.Month(), 1, 0, 0, 0, 0, s.d.Location)
	}

	sum := Summary{Month: month}
	offset := monthsBetween(now.In(s.d.Location), month)
	if offset >= 0 {
		return sum, ErrMonth
	}

	release, ok, err := s.d.Locker.TryLock(ctx)
	if err != nil {
		return sum, err
	}
	if !ok {
		return sum, ErrLocked
	}
	defer release()

	if opt.Force {
		keys, err := s.d.Store.Remove(ctx, month, opt.User)
		if err != nil {
			return sum, err
		}

		for _, k := range keys {
			if err := s.d.Files.Delete(ctx, k); err != nil {
				s.d.Logger.Warn("deleting a replaced report", slog.String("key", k), slog.Any("error", err))
			}
		}
	}

	candidates, err := s.d.Store.Candidates(ctx, month, opt.User)
	if err != nil {
		return sum, err
	}

	for _, c := range candidates {
		if ctx.Err() != nil {
			return sum, ctx.Err()
		}

		made, err := s.make(ctx, c, month, offset)
		switch {
		case err != nil:
			sum.Failed++
			s.d.Logger.Error("making a monthly report", slog.String("user", c.UserID.String()), slog.Any("error", err))
		case made:
			sum.Made++
		default:
			sum.Empty++
		}
	}

	s.d.Logger.Info("monthly reports", slog.String("month", month.Format("2006-01")),
		slog.Int("made", sum.Made), slog.Int("empty", sum.Empty), slog.Int("failed", sum.Failed))

	return sum, nil
}

// monthsBetween is how many months month is after now's month (negative
// before it).
func monthsBetween(now, month time.Time) int {
	return (month.Year()-now.Year())*12 + int(month.Month()) - int(now.Month())
}

// make renders, stores and announces one user's report; false when they
// had no expenses in it.
func (s *Service) make(ctx context.Context, c repo.Candidate, month time.Time, offset int) (bool, error) {
	data, ok, err := s.build(ctx, c, month, offset)
	if err != nil || !ok {
		return false, err
	}

	var buf bytes.Buffer
	if err := pdfreport.Render(&buf, data); err != nil {
		return false, fmt.Errorf("rendering: %w", err)
	}

	key := fmt.Sprintf("reports/%s/%s-%d.pdf", c.UserID.String(), month.Format("2006-01"), s.now().Unix())
	if err := s.d.Files.Put(ctx, key, bytes.NewReader(buf.Bytes()),
		storage.Info{ContentType: "application/pdf", Size: int64(buf.Len())}); err != nil {
		return false, fmt.Errorf("storing: %w", err)
	}

	_, n, err := s.d.Store.Create(ctx, models.MonthlyReport{
		UserID: c.UserID, HouseholdID: c.HouseholdID, Month: month, Scope: c.Scope,
		StorageKey: key, Size: int64(buf.Len()),
	})
	if err != nil {
		_ = s.d.Files.Delete(context.WithoutCancel(ctx), key)
		return false, fmt.Errorf("recording: %w", err)
	}

	// Pushed only with its inbox entry, which the user may have turned off.
	if n.ID.Valid {
		msg := notifications.Message{
			Title: "Mesečni izveštaj je spreman",
			Body:  "Troškovi za " + pdfreport.MonthName(month) + " su u Obaveštenjima.",
			URL:   "/inbox",
			Tag:   "report-" + month.Format("2006-01"),
		}
		if _, err := s.d.Pusher.Push(ctx, c.UserID, msg); err != nil {
			s.d.Logger.Warn("pushing a report notification", slog.Any("error", err))
		}
	}

	s.mail(ctx, c, data, key, int64(buf.Len()))

	return true, nil
}

// mail queues the report's email; failures are logged, the report stands.
func (s *Service) mail(ctx context.Context, c repo.Candidate, d pdfreport.Data, key string, size int64) {
	if s.d.Mailer == nil || s.d.Users == nil || !s.d.Mailer.Enabled() {
		return
	}

	u, err := s.d.Users.GetByID(ctx, c.UserID)
	if err != nil {
		s.d.Logger.Warn("emailing a report: reading the user", slog.String("user", c.UserID.String()), slog.Any("error", err))
		return
	}

	data := &mailer.ReportData{
		Month:     d.Month,
		MonthName: pdfreport.MonthName(d.Month),
		Total:     pdfreport.Money(d.Total, d.Currency),
		InboxURL:  s.d.Mailer.Link("/inbox"),
		Attached:  size < MaxAttachment,
	}
	if !d.Own {
		data.Household = d.Title
	}

	m := email.Mail{Kind: models.EmailReport, Data: data}
	if data.Attached {
		m.Attachment = &email.Attachment{
			StorageKey: key, Name: "sitnis-" + d.Month.Format("2006-01") + ".pdf", ContentType: "application/pdf",
		}
	}

	if err := s.d.Mailer.Enqueue(ctx, u, m); err != nil && !errors.Is(err, email.ErrDisabled) {
		s.d.Logger.Warn("emailing a report", slog.String("user", c.UserID.String()), slog.Any("error", err))
	}
}

// uncategorized names spending without a category.
const uncategorized = "Nekategorizovano"

// wholeBill follows a group's name on the line of its receipts without
// items.
const wholeBill = "računi bez stavki"

// fees names the line of payment plans' fees.
const fees = "Naknade za rate"

// build gathers a user's report; false when it would be empty.
func (s *Service) build(ctx context.Context, c repo.Candidate, month time.Time, offset int) (pdfreport.Data, bool, error) {
	h, err := s.d.Households.Get(ctx, c.HouseholdID)
	if err != nil {
		return pdfreport.Data{}, false, fmt.Errorf("household: %w", err)
	}

	own := c.Scope == models.ReportOwn
	q := reports.Query{Spec: reports.Spec{Kind: reports.CalendarMonth, Offset: offset}, Basis: stats.Paid}
	if own {
		q.Owner = c.UserID
	}

	// The expenses and installments first: most months, some users have
	// none.
	period, _, err := reports.Resolve(q.Spec, s.now(), s.d.Location)
	if err != nil {
		return pdfreport.Data{}, false, err
	}

	list, _, err := s.d.Expenses.List(ctx, c.HouseholdID, models.ExpenseFilter{From: period.From, To: period.To, OwnerID: q.Owner})
	if err != nil {
		return pdfreport.Data{}, false, fmt.Errorf("expenses: %w", err)
	}

	var due []stats.Installment
	if s.d.Plans != nil {
		due, err = s.d.Plans.Installments(ctx, stats.Filter{HouseholdID: c.HouseholdID, Owner: q.Owner, From: period.From, To: period.To})
		if err != nil {
			return pdfreport.Data{}, false, fmt.Errorf("installments: %w", err)
		}
	}

	if len(list) == 0 && len(due) == 0 {
		return pdfreport.Data{}, false, nil
	}

	sc := models.Scope{UserID: c.UserID, HouseholdID: c.HouseholdID}
	r, err := s.d.Reports.Report(ctx, sc, q)
	if err != nil {
		return pdfreport.Data{}, false, fmt.Errorf("summary: %w", err)
	}

	names := map[pgtype.UUID]string{}
	for _, m := range h.Members {
		names[m.UserID] = m.DisplayName
	}

	d := pdfreport.Data{
		Month:         month,
		Title:         h.Name,
		Own:           own,
		Currency:      r.Currency,
		Generated:     s.now().In(s.d.Location),
		Total:         r.Total,
		PreviousTotal: r.PreviousTotal,
		Count:         r.Count,
	}

	if own {
		d.Title = "Lični troškovi · " + c.DisplayName
	}

	for _, cat := range r.Categories {
		if cat.Total == 0 {
			continue
		}

		name := cat.Name
		switch {
		case cat.Fees:
			name = fees
		case cat.WholeBill:
			name += " · " + wholeBill
		case !cat.ID.Valid || name == "":
			name = uncategorized
		}

		d.Categories = append(d.Categories, pdfreport.CategoryLine{Name: name, Total: cat.Total, Previous: cat.Previous})
	}

	for _, g := range r.Groups {
		if g.Total == 0 {
			continue
		}

		name := g.Name
		switch {
		case g.Fees:
			name = fees
		case !g.ID.Valid || name == "":
			name = uncategorized
		}

		d.Groups = append(d.Groups, pdfreport.CategoryLine{Name: name, Total: g.Total, Previous: g.Previous})
	}

	for _, m := range r.Merchants {
		d.Merchants = append(d.Merchants, pdfreport.MerchantLine{Name: m.Name, Total: m.Total, Count: m.Count})
	}

	shared := !own && len(h.Members) > 1
	if shared {
		for _, m := range r.Members {
			d.Members = append(d.Members, pdfreport.MemberLine{Name: cmp.Or(names[m.UserID], "Bivši član"), Total: m.Total})
		}
	}

	for _, it := range r.Items {
		d.TopItems = append(d.TopItems, pdfreport.TopItem{
			Name: it.Name, Merchant: it.Merchant, IssuedAt: it.IssuedAt.In(s.d.Location), Total: it.Total,
		})
	}

	for _, u := range r.Unconverted {
		d.Unconverted = append(d.Unconverted, pdfreport.CurrencyAmount{Currency: u.Currency, Amount: u.Original})
	}

	var notes []string
	if r.Requested != "" {
		notes = append(notes, fmt.Sprintf("Izveštaj je u dinarima: za %s nije bilo kursa.", r.Requested))
	}

	switch {
	case r.Rates == nil || len(r.RatesUsed) == 0:
	case r.FirstRates != nil && !r.FirstRates.Date.Equal(r.Rates.Date):
		how := "Iznosi u stranim valutama preračunati su u dinare po srednjem kursu NBS na dan svakog troška"
		if r.Currency != models.DefaultCurrency {
			how = "Iznosi su preračunati u dinare po srednjem kursu NBS na dan svakog troška, a u " + r.Currency + " po kursu na dan izveštaja"
		}
		notes = append(notes, fmt.Sprintf("%s, po listama od %s do %s (%s).",
			how, pdfreport.Date(r.FirstRates.Date), pdfreport.Date(r.Rates.Date), strings.Join(r.RatesUsed, ", ")))
	default:
		notes = append(notes, fmt.Sprintf("Iznosi su preračunati po srednjem kursu NBS br. %d od %s (%s).",
			r.Rates.No, pdfreport.Date(r.Rates.Date), strings.Join(r.RatesUsed, ", ")))
	}

	d.RatesNote = strings.Join(notes, " ")

	// The month's installments, and what each expense pays this month.
	thisMonth := map[pgtype.UUID]int64{}
	for _, in := range due {
		d.Installments = append(d.Installments, pdfreport.Installment{
			DueOn: in.DueOn, Merchant: in.Merchant, N: in.N, Count: in.Count, Amount: in.Amount, Fee: in.Fee, Currency: in.Currency,
		})
		thisMonth[in.ExpenseID] += in.Amount + in.Fee
	}

	slices.SortStableFunc(list, func(a, b models.Expense) int { return a.IssuedAt.Compare(b.IssuedAt) })

	// Receipts without items are listed in their group.
	groups := map[pgtype.UUID]string{}
	for _, e := range list {
		if len(e.Items) == 0 && e.GroupID.Valid {
			gs, err := s.d.Groups.Groups(ctx, c.HouseholdID)
			if err != nil {
				return pdfreport.Data{}, false, fmt.Errorf("groups: %w", err)
			}

			for _, g := range gs {
				groups[g.ID] = g.Name
			}

			break
		}
	}

	var book *ratesvc.Book
	if s.d.Rates != nil {
		book = ratesvc.NewBook(ctx, s.d.Rates.On)
	}
	conv := book.Converter(r.Currency, ratesvc.Day(s.now()))

	for _, e := range list {
		x := pdfreport.Expense{
			IssuedAt: e.IssuedAt.In(s.d.Location), Merchant: e.Merchant, Location: e.Location,
			Total: int64(e.Total), Outside: int64(e.Outside), Currency: e.Currency, Group: groups[e.GroupID],
		}

		if e.Portion != nil && *e.Portion != e.Own() {
			x.Part, x.HasPart = int64(*e.Portion), true
		}

		if e.Plan != nil {
			x.Planned, x.ThisMonth = true, thisMonth[e.ID]
		}

		if shared {
			x.Member = cmp.Or(names[e.OwnerID], "Bivši član")
			if e.AddedBy.Valid && e.AddedBy != e.OwnerID {
				x.AddedBy = cmp.Or(names[e.AddedBy], "bivši član")
			}
		}

		if e.Currency != r.Currency {
			if v, ok := conv.Convert(int64(e.Total), e.Currency, ratesvc.Day(e.IssuedAt)); ok {
				x.Converted, x.HasConverted = v, true
			}
		}

		for _, it := range e.Items {
			x.Items = append(x.Items, pdfreport.Item{
				Name: it.Name, Category: it.CategoryName, Quantity: it.Quantity, Total: int64(it.Total),
			})
		}

		d.Expenses = append(d.Expenses, x)
	}

	if err := book.Err(); err != nil {
		return pdfreport.Data{}, false, fmt.Errorf("exchange rates: %w", err)
	}

	return d, true, nil
}

// List returns a page of the user's reports, newest first, and how many
// they have in all.
func (s *Service) List(ctx context.Context, userID pgtype.UUID, limit, offset int) ([]models.MonthlyReport, int, error) {
	return s.d.Store.List(ctx, userID, limit, offset)
}

// Open returns one of the user's reports and its PDF; the caller closes
// the reader. ErrNotFound when there is no such report.
func (s *Service) Open(ctx context.Context, userID, id pgtype.UUID) (models.MonthlyReport, io.ReadCloser, error) {
	m, err := s.d.Store.Get(ctx, userID, id)
	if errors.Is(err, repositories.ErrNotFound) {
		return m, nil, ErrNotFound
	}
	if err != nil {
		return m, nil, err
	}

	body, _, err := s.d.Files.Get(ctx, m.StorageKey)
	if errors.Is(err, storage.ErrNotFound) {
		return m, nil, ErrNotFound
	}

	return m, body, err
}
