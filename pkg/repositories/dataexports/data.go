package dataexports

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// Data is everything an export holds about a user, as stored. It never
// carries credentials: no password hash or salt, TOTP key, token hashes,
// unsubscribe token or push keys.
type Data struct {
	Profile       Profile
	Expenses      []Expense
	Categories    []Category
	Groups        []Group
	Sessions      []Session
	Subscriptions []Subscription
	Settings      []DeviceSettings
	Notifications []Notification
	Invites       []Invite
	Reports       []Report
	// Recurring are the subscriptions (recurring payments) the user owns
	// or added; Subscriptions are push subscriptions.
	Recurring []Recurring
}

// Recurring is a subscription, a recurring payment.
type Recurring struct {
	// Role is RoleOwner, or RoleAddedFor for one the user added for
	// another member.
	Role        string
	OwnerName   string
	Name        string
	Amount      int64
	Currency    string
	Period      string
	Months      int
	NextDueOn   time.Time
	Website     string
	CancelledAt time.Time
	CreatedAt   time.Time
}

// Profile is the user's account.
type Profile struct {
	Email             string
	DisplayName       string
	EmailVerifiedAt   time.Time
	Currency          string
	SecondaryCurrency string
	ReportScope       string
	EmailPrefs        models.EmailPrefs
	AppPrefs          models.AppPrefs
	// HouseholdName and JoinedAt are the user's household, and when they
	// joined it.
	HouseholdName string
	JoinedAt      time.Time
	// TwoFactor says whether TOTP is on.
	TwoFactor bool
	// PhotoKey is the profile photo's key in file storage; empty for none.
	PhotoKey string
}

// Expense roles: the user's own, one they added for another member,
// another member's bill split with them, or another member's expense
// that the user only bookmarked.
const (
	RoleOwner      = "owner"
	RoleAddedFor   = "added_for"
	RoleSplit      = "split"
	RoleBookmarked = "bookmarked"
)

// Expense is an expense the user owns, or added for another member.
type Expense struct {
	ID   pgtype.UUID
	Role string
	// OwnerName and AddedByName name the owner and who entered it (""
	// once they deleted their account).
	OwnerName   string
	AddedByName string
	Merchant    string
	TaxID       string
	Location    string
	IssuedAt    time.Time
	Total       int64
	// Outside is what people outside the household had of the bill and
	// paid back; 0 when all of it was the household's.
	Outside       int64
	Currency      string
	InvoiceNumber string
	URL           string
	// InvoiceType is a fiscal receipt's invoice type (0 normal, 4
	// advance); invalid when it isn't known.
	InvoiceType pgtype.Int2
	// PaymentMethods are how a fiscal receipt was paid; nil when unknown.
	PaymentMethods []string
	// GroupID is the group a receipt without items is counted in.
	GroupID pgtype.UUID
	Items   []Item
	// YourPart is the user's part of the bill (Total less Outside when it
	// isn't split,
	// 0 for one they added for someone else and have no part of).
	YourPart int64
	// SplitMode and Split are how the bill is split among members, the
	// owner first; "" and nil when it isn't.
	SplitMode string
	Split     []SplitShare
	// Plan is how the bill is paid over time; nil when it was paid at
	// once.
	Plan *Plan
	// Bookmark is the user's bookmark on it; nil when they have none.
	Bookmark *Bookmark
}

// Bookmark is the user's bookmark on an expense.
type Bookmark struct {
	CreatedAt time.Time
}

// Plan is a bill's payment plan, the whole bill's (not only the user's
// part).
type Plan struct {
	Method       string
	Fee          int64
	Bank         string
	Installments []Installment
}

// Installment is one part of a Plan.
type Installment struct {
	N            int
	DueOn        time.Time
	Amount       int64
	Fee          int64
	ChequeNumber string
	Uncashed     bool
}

// SplitShare is a member's part of a split bill.
type SplitShare struct {
	// Name is the member's display name.
	Name   string
	Amount int64
}

// Item is a line of an expense.
type Item struct {
	Name string
	// Quantity is as stored, e.g. "1.500".
	Quantity string
	Total    int64
	// OutsideQuantity and OutsideTotal are how much of the line people
	// outside the household had ("0.000" and 0 when none).
	OutsideQuantity string
	OutsideTotal    int64
	CategoryID      pgtype.UUID
	GTIN            string
	// Of a bill split by items: YourPart is the user's part of the line
	// and Split each member's, the owner first; else invalid and empty.
	YourPart pgtype.Int8
	Split    []SplitShare
}

// Category is a category an exported item is in.
type Category struct {
	ID      pgtype.UUID
	Name    string
	GroupID pgtype.UUID
}

// Group is a group an exported category or expense is in.
type Group struct {
	ID   pgtype.UUID
	Name string
}

// Session is a current sign-in.
type Session struct {
	ID        pgtype.UUID
	ExpiresAt time.Time
	UserAgent string
	IP        string
	DeviceID  pgtype.UUID
	Verified  bool
}

// Subscription is a browser's push subscription; only its endpoint, the
// keys stay out.
type Subscription struct {
	Endpoint  string
	CreatedAt time.Time
}

// DeviceSettings are a device's display settings.
type DeviceSettings struct {
	DeviceID  pgtype.UUID
	FontSize  int
	ColorMode string
	Accent    string
	Theme     string
	MenuIcons bool
	PhoneTabs []string
	UpdatedAt time.Time
}

// Notification is an inbox entry.
type Notification struct {
	Kind      string
	CreatedAt time.Time
	ReadAt    time.Time
	// ReportMonth is a monthly report's month; zero for other kinds.
	ReportMonth time.Time
	ExpenseID   pgtype.UUID
	Merchant    string
	ActorName   string
	ExportID    pgtype.UUID
	// Installment is the cheque a 'cheque_due' is about; 0 for other
	// kinds.
	Installment int
}

// Invite roles: a registration invite the user created, or registered
// with.
const (
	InviteCreated = "created"
	InviteUsed    = "used"
)

// Invite is a registration invite; never its code.
type Invite struct {
	Role      string
	CreatedAt time.Time
	UsedAt    time.Time
	RevokedAt time.Time
}

// Report is a monthly report made for the user.
type Report struct {
	Month      time.Time
	Scope      string
	StorageKey string
}

// Data reads everything an export holds about the user, or
// repositories.ErrNotFound when there is no such user.
func (r *Repository) Data(ctx context.Context, userID pgtype.UUID) (Data, error) {
	var d Data
	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		for _, read := range []func(context.Context, pgx.Tx, pgtype.UUID, *Data) error{
			profile, expenseList, items, categories, sessionList, subscriptions, deviceSettings,
			notificationList, invites, reports, recurring,
		} {
			if err := read(ctx, tx, userID, &d); err != nil {
				return err
			}
		}

		return nil
	})

	return d, err
}

func profile(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	p := &d.Profile
	var verified, joined pgtype.Timestamptz
	err := tx.QueryRow(ctx, `
		SELECT u.email, u.display_name, u.email_verified_at, u.currency, COALESCE(u.secondary_currency, ''),
			u.report_scope, u.email_reports, u.email_security, u.email_household, u.app_reports, u.app_expenses, u.app_cheques,
			COALESCE(h.name, ''), m.joined_at, COALESCE(a.totp_key IS NOT NULL, false), COALESCE(u.photo_key, '')
		FROM users u
		LEFT JOIN household_members m ON m.user_id = u.id
		LEFT JOIN households h ON h.id = m.household_id
		LEFT JOIN auth a ON a.user_id = u.id
		WHERE u.id = $1`, userID).Scan(&p.Email, &p.DisplayName, &verified, &p.Currency, &p.SecondaryCurrency,
		&p.ReportScope, &p.EmailPrefs.Reports, &p.EmailPrefs.Security, &p.EmailPrefs.Household, &p.AppPrefs.Reports, &p.AppPrefs.Expenses, &p.AppPrefs.Cheques,
		&p.HouseholdName, &joined, &p.TwoFactor, &p.PhotoKey)
	p.EmailVerifiedAt, p.JoinedAt = verified.Time, joined.Time

	return repositories.NotFound(err)
}

// exported are the expenses an export holds: the user's own, those they
// added for others, others' bills split with them, and those they
// bookmarked.
var exported = `(e.added_by = $1 OR ` + repositories.Involves("e", "$1") + `
	OR EXISTS (SELECT 1 FROM expense_bookmarks bm WHERE bm.expense_id = e.id AND bm.user_id = $1))`

func expenseList(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	rows, err := tx.Query(ctx, `
		SELECT e.id, CASE WHEN e.owner_id = $1 THEN '`+RoleOwner+`'
				WHEN `+repositories.Involves("e", "$1")+` THEN '`+RoleSplit+`'
				WHEN e.added_by = $1 THEN '`+RoleAddedFor+`' ELSE '`+RoleBookmarked+`' END,
			o.display_name, COALESCE(a.display_name, ''), e.merchant, COALESCE(e.tax_id, ''), COALESCE(e.location, ''),
			e.issued_at, e.total, e.outside, e.currency, COALESCE(e.invoice_number, ''), COALESCE(e.url, ''), e.category_group_id,
			`+repositories.Portion("e", "$1")+`, COALESCE(e.split_mode, ''), e.invoice_type, e.payment_methods,
			b.created_at
		FROM expenses e
		JOIN users o ON o.id = e.owner_id
		LEFT JOIN users a ON a.id = e.added_by
		LEFT JOIN expense_bookmarks b ON b.expense_id = e.id AND b.user_id = $1
		WHERE `+exported+`
		ORDER BY e.issued_at, e.id`, userID)
	if err != nil {
		return err
	}

	d.Expenses, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Expense, error) {
		var e Expense
		var marked pgtype.Timestamptz
		err := row.Scan(&e.ID, &e.Role, &e.OwnerName, &e.AddedByName, &e.Merchant, &e.TaxID, &e.Location,
			&e.IssuedAt, &e.Total, &e.Outside, &e.Currency, &e.InvoiceNumber, &e.URL, &e.GroupID, &e.YourPart, &e.SplitMode,
			&e.InvoiceType, &e.PaymentMethods, &marked)
		if marked.Valid {
			e.Bookmark = &Bookmark{CreatedAt: marked.Time}
		}

		return e, err
	})
	if err != nil {
		return err
	}

	if err := splitShares(ctx, tx, userID, d); err != nil {
		return err
	}

	return plans(ctx, tx, userID, d)
}

// plans fills in the payment plans of the exported expenses, their
// installments in order.
func plans(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	index := make(map[pgtype.UUID]int, len(d.Expenses))
	for i, e := range d.Expenses {
		index[e.ID] = i
	}

	rows, err := tx.Query(ctx, `
		SELECT p.expense_id, p.method, p.fee, COALESCE(p.bank, ''),
			i.n, i.due_on, i.amount, i.fee, COALESCE(i.cheque_number, ''), i.uncashed
		FROM expense_plans p
		JOIN expense_installments i ON i.expense_id = p.expense_id
		JOIN expenses e ON e.id = p.expense_id
		WHERE `+exported+`
		ORDER BY p.expense_id, i.n`, userID)
	if err != nil {
		return err
	}

	var expenseID pgtype.UUID
	var p Plan
	var in Installment
	var due pgtype.Date
	_, err = pgx.ForEachRow(rows, []any{&expenseID, &p.Method, &p.Fee, &p.Bank,
		&in.N, &due, &in.Amount, &in.Fee, &in.ChequeNumber, &in.Uncashed}, func() error {
		i, ok := index[expenseID]
		if !ok {
			return nil
		}

		e := &d.Expenses[i]
		if e.Plan == nil {
			e.Plan = &Plan{Method: p.Method, Fee: p.Fee, Bank: p.Bank}
		}

		in.DueOn = due.Time
		e.Plan.Installments = append(e.Plan.Installments, in)

		return nil
	})

	return err
}

// splitShares fills in the members' parts of the split bills, the owner
// first; the owner's is what the others' leave.
func splitShares(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	index := make(map[pgtype.UUID]int, len(d.Expenses))
	for i, e := range d.Expenses {
		index[e.ID] = i
	}

	rows, err := tx.Query(ctx, `
		SELECT s.expense_id, u.display_name,
			CASE WHEN s.user_id = e.owner_id
				THEN `+repositories.Own("e")+` - (SELECT COALESCE(sum(o.amount), 0) FROM expense_splits o
					WHERE o.expense_id = e.id AND o.user_id <> e.owner_id)
				ELSE s.amount END
		FROM expense_splits s
		JOIN expenses e ON e.id = s.expense_id
		JOIN users u ON u.id = s.user_id
		WHERE `+exported+`
		ORDER BY s.expense_id, s.user_id = e.owner_id DESC, s.user_id`, userID)
	if err != nil {
		return err
	}

	var expenseID pgtype.UUID
	var sh SplitShare
	_, err = pgx.ForEachRow(rows, []any{&expenseID, &sh.Name, &sh.Amount}, func() error {
		if i, ok := index[expenseID]; ok {
			d.Expenses[i].Split = append(d.Expenses[i].Split, sh)
		}

		return nil
	})

	return err
}

func items(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	index := make(map[pgtype.UUID]int, len(d.Expenses))
	for i, e := range d.Expenses {
		index[e.ID] = i
	}

	shares, err := lineShares(ctx, tx, userID)
	if err != nil {
		return err
	}

	rows, err := tx.Query(ctx, `
		SELECT i.id, i.expense_id, i.name, i.quantity::text, i.total, i.outside_quantity::text, i.outside_total,
			i.category_id, COALESCE(i.gtin, ''),
			CASE WHEN e.split_mode = 'items' THEN `+repositories.LinePortion("i", "e", "$1")+` END
		FROM expense_items i JOIN expenses e ON e.id = i.expense_id
		WHERE `+exported+`
		ORDER BY i.expense_id, i.id`, userID)
	if err != nil {
		return err
	}

	var itemID, expenseID pgtype.UUID
	var it Item
	_, err = pgx.ForEachRow(rows, []any{&itemID, &expenseID, &it.Name, &it.Quantity, &it.Total, &it.OutsideQuantity, &it.OutsideTotal,
		&it.CategoryID, &it.GTIN, &it.YourPart}, func() error {
		if i, ok := index[expenseID]; ok {
			line := it
			line.Split = shares[itemID]
			d.Expenses[i].Items = append(d.Expenses[i].Items, line)
		}

		return nil
	})

	return err
}

// lineShares are the members' parts of the exported lines of bills split
// by items, by item ID, the owner first; the owner's is what the others'
// leave.
func lineShares(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) (map[pgtype.UUID][]SplitShare, error) {
	rows, err := tx.Query(ctx, `
		SELECT s.item_id, u.display_name,
			CASE WHEN s.user_id = e.owner_id
				THEN (i.total - i.outside_total) - (SELECT COALESCE(sum(o.amount), 0) FROM expense_item_splits o
					WHERE o.item_id = i.id AND o.user_id <> e.owner_id)
				ELSE s.amount END
		FROM expense_item_splits s
		JOIN expense_items i ON i.id = s.item_id
		JOIN expenses e ON e.id = s.expense_id
		JOIN users u ON u.id = s.user_id
		WHERE e.split_mode = 'items' AND `+exported+`
		ORDER BY s.item_id, s.user_id = e.owner_id DESC, s.user_id`, userID)
	if err != nil {
		return nil, err
	}

	out := map[pgtype.UUID][]SplitShare{}
	var itemID pgtype.UUID
	var sh SplitShare
	_, err = pgx.ForEachRow(rows, []any{&itemID, &sh.Name, &sh.Amount}, func() error {
		out[itemID] = append(out[itemID], sh)

		return nil
	})

	return out, err
}

func categories(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	rows, err := tx.Query(ctx, `
		SELECT c.id, c.name, c.group_id FROM categories c
		WHERE c.id IN (SELECT i.category_id FROM expense_items i JOIN expenses e ON e.id = i.expense_id WHERE `+exported+`)
		ORDER BY c.name, c.id`, userID)
	if err != nil {
		return err
	}

	if d.Categories, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Category]); err != nil {
		return err
	}

	rows, err = tx.Query(ctx, `
		SELECT g.id, g.name FROM category_groups g
		WHERE g.id IN (
			SELECT c.group_id FROM categories c
			WHERE c.id IN (SELECT i.category_id FROM expense_items i JOIN expenses e ON e.id = i.expense_id WHERE `+exported+`)
			UNION SELECT e.category_group_id FROM expenses e WHERE `+exported+`)
		ORDER BY g.name, g.id`, userID)
	if err != nil {
		return err
	}

	d.Groups, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Group])

	return err
}

func sessionList(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	rows, err := tx.Query(ctx, `
		SELECT id, expires_at, user_agent, COALESCE(host(ip), ''), device_id, verified
		FROM sessions WHERE user_id = $1 AND expires_at > now() ORDER BY id`, userID)
	if err != nil {
		return err
	}

	d.Sessions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Session])

	return err
}

func subscriptions(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	rows, err := tx.Query(ctx, `
		SELECT endpoint, created_at FROM push_subscriptions WHERE user_id = $1 ORDER BY created_at, id`, userID)
	if err != nil {
		return err
	}

	d.Subscriptions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Subscription])

	return err
}

func deviceSettings(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	rows, err := tx.Query(ctx, `
		SELECT device_id, font_size, color_mode, accent, theme, menu_icons, phone_tabs, updated_at
		FROM user_settings WHERE user_id = $1 ORDER BY updated_at, device_id`, userID)
	if err != nil {
		return err
	}

	d.Settings, err = pgx.CollectRows(rows, pgx.RowToStructByPos[DeviceSettings])

	return err
}

func notificationList(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	rows, err := tx.Query(ctx, `
		SELECT n.kind, n.created_at, n.read_at, m.month, n.expense_id, COALESCE(e.merchant, ''),
			COALESCE(a.display_name, ''), n.export_id, COALESCE(n.installment_n, 0)
		FROM notifications n
		LEFT JOIN monthly_reports m ON m.id = n.report_id
		LEFT JOIN expenses e ON e.id = n.expense_id
		LEFT JOIN users a ON a.id = n.actor_id
		WHERE n.user_id = $1
		ORDER BY n.created_at, n.id`, userID)
	if err != nil {
		return err
	}

	d.Notifications, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Notification, error) {
		var n Notification
		var read pgtype.Timestamptz
		var month pgtype.Date
		err := row.Scan(&n.Kind, &n.CreatedAt, &read, &month, &n.ExpenseID, &n.Merchant, &n.ActorName, &n.ExportID, &n.Installment)
		n.ReadAt, n.ReportMonth = read.Time, month.Time

		return n, err
	})

	return err
}

func invites(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	rows, err := tx.Query(ctx, `
		SELECT CASE WHEN created_by = $1 THEN '`+InviteCreated+`' ELSE '`+InviteUsed+`' END,
			created_at, used_at, revoked_at
		FROM registration_invites WHERE created_by = $1 OR used_by = $1
		ORDER BY created_at, id`, userID)
	if err != nil {
		return err
	}

	d.Invites, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Invite, error) {
		var in Invite
		var used, revoked pgtype.Timestamptz
		err := row.Scan(&in.Role, &in.CreatedAt, &used, &revoked)
		in.UsedAt, in.RevokedAt = used.Time, revoked.Time

		return in, err
	})

	return err
}

// recurring reads the subscriptions the user owns or added for others.
func recurring(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	rows, err := tx.Query(ctx, `
		SELECT CASE WHEN s.owner_id = $1 THEN '`+RoleOwner+`' ELSE '`+RoleAddedFor+`' END, o.display_name,
			s.name, s.amount, s.currency, s.period, COALESCE(s.months, 0), s.next_due_on, COALESCE(s.website, ''),
			s.cancelled_at, s.created_at
		FROM subscriptions s JOIN users o ON o.id = s.owner_id
		WHERE s.owner_id = $1 OR s.added_by = $1
		ORDER BY s.created_at, s.id`, userID)
	if err != nil {
		return err
	}

	d.Recurring, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Recurring, error) {
		var r Recurring
		var next pgtype.Date
		var cancelled pgtype.Timestamptz
		err := row.Scan(&r.Role, &r.OwnerName, &r.Name, &r.Amount, &r.Currency, &r.Period, &r.Months, &next, &r.Website,
			&cancelled, &r.CreatedAt)
		r.NextDueOn, r.CancelledAt = next.Time, cancelled.Time

		return r, err
	})

	return err
}

func reports(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, d *Data) error {
	rows, err := tx.Query(ctx, `
		SELECT month, scope, storage_key FROM monthly_reports WHERE user_id = $1 ORDER BY month`, userID)
	if err != nil {
		return err
	}

	d.Reports, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Report, error) {
		var rep Report
		var month pgtype.Date
		err := row.Scan(&month, &rep.Scope, &rep.StorageKey)
		rep.Month = month.Time

		return rep, err
	})

	return err
}
