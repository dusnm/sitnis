// Package notifications holds the API types for the inbox, monthly
// reports and Web Push.
package notifications

import (
	"time"

	"github.com/dusnm/sienna"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
)

// Report list pages: 10 by default, at most 100.
const (
	DefaultReportLimit = 10
	MaxReportLimit     = 100
)

// Notification is an inbox entry. Clients word it from its kind:
// monthly_report says report (with its month) is ready; expense_assigned
// says actor added expense for the user, or gave it to them;
// expense_split says actor split expense with the user; data_export says
// a copy of the user's data (export) is ready to download; app_updated
// says the server was updated to app_version; cheque_due says cheque (of
// expense's plan) can be cashed tomorrow. Clients should show a generic
// entry for a kind they don't know.
type Notification struct {
	ID        string `json:"id" format:"uuid"`
	Kind      string `json:"kind" enums:"monthly_report,expense_assigned,data_export,expense_split,app_updated,cheque_due" example:"monthly_report"`
	CreatedAt string `json:"created_at" format:"date-time"`
	// ReadAt is absent while it is unread.
	ReadAt  string               `json:"read_at,omitempty" format:"date-time"`
	Report  *MonthlyReport       `json:"report,omitempty"`
	Expense *NotificationExpense `json:"expense,omitempty"`
	// Actor is who added or gave the expense; absent once they deleted
	// their account.
	Actor  *Actor              `json:"actor,omitempty"`
	Export *NotificationExport `json:"export,omitempty"`
	// AppVersion is the release an app_updated announces.
	AppVersion string `json:"app_version,omitempty" example:"1.1.0"`
	// Cheque is the cheque a cheque_due is about; absent once its plan
	// changed and it is gone.
	Cheque *NotificationCheque `json:"cheque,omitempty"`
} //	@name	Notification

// NotificationCheque is the cheque a cheque_due is about: installment n
// of count of its expense's plan.
type NotificationCheque struct {
	N     int    `json:"n" example:"3"`
	Count int    `json:"count" example:"12"`
	DueOn string `json:"due_on" format:"date" example:"2026-12-15"`
	// Amount is what it is written for, its part of the plan's fee
	// included, in minor units of the expense's currency.
	Amount int64 `json:"amount" example:"505000"`
} //	@name	NotificationCheque

// NotificationExport is the data export a data_export is about; its ZIP
// is at /api/v1/me/exports/{id}/zip.
type NotificationExport struct {
	ID string `json:"id" format:"uuid"`
	// ExpiresAt is when it is deleted; absent when unknown.
	ExpiresAt string `json:"expires_at,omitempty" format:"date-time"`
} //	@name	NotificationExport

// NotificationExpense is the expense an expense_assigned or expense_split
// is about.
type NotificationExpense struct {
	ID       string `json:"id" format:"uuid"`
	Merchant string `json:"merchant" example:"Maxi"`
	// Total is in minor units of Currency.
	Total    int64  `json:"total" example:"125000"`
	Currency string `json:"currency" example:"RSD"`
	// Portion is the user's part of a split bill (expense_split only),
	// in minor units of Currency.
	Portion *int64 `json:"portion,omitempty" example:"62500"`
} //	@name	NotificationExpense

// Actor is a member a notification names.
type Actor struct {
	ID          string `json:"id" format:"uuid"`
	DisplayName string `json:"display_name" example:"Milica"`
} //	@name	NotificationActor

// MonthlyReport is a month's report; its PDF is at
// /api/v1/monthly-reports/{id}/pdf.
type MonthlyReport struct {
	ID string `json:"id" format:"uuid"`
	// Month is the month's first day.
	Month string `json:"month" format:"date" example:"2026-11-01"`
	// Scope is whose expenses it covers, as set when it was made.
	Scope     string `json:"scope,omitempty" enums:"household,own"`
	Size      int64  `json:"size,omitempty" example:"48213"`
	CreatedAt string `json:"created_at,omitempty" format:"date-time"`
} //	@name	MonthlyReport

// Unread is how many notifications are unread.
type Unread struct {
	Count int `json:"count" example:"1"`
} //	@name	UnreadCount

// Push says whether this server sends push notifications and whether
// this session's browser is subscribed.
type Push struct {
	Enabled bool `json:"enabled"`
	// PublicKey is the VAPID key to subscribe with (applicationServerKey),
	// base64url; absent when push is off.
	PublicKey  string `json:"public_key,omitempty"`
	Subscribed bool   `json:"subscribed"`
} //	@name	PushStatus

// SubscriptionRequest is the browser's PushSubscription, as its toJSON()
// gives it.
type SubscriptionRequest struct {
	Endpoint string `json:"endpoint" example:"https://fcm.googleapis.com/fcm/send/…"`
	// ExpirationTime is when the push service ends the subscription (ms
	// since the epoch); browsers send null. Accepted and not stored: an
	// expired subscription is deleted when a push to it fails.
	ExpirationTime *int64 `json:"expirationTime,omitempty" extensions:"x-nullable"`
	Keys           struct {
		P256DH string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
} //	@name	PushSubscriptionRequest

// Validate implements sienna.Validator; the service checks the details.
func (r SubscriptionRequest) Validate() error {
	var v sienna.ValidationError
	if r.Endpoint == "" {
		v.Add("/endpoint", "is required")
	}

	if r.Keys.P256DH == "" {
		v.Add("/keys/p256dh", "is required")
	}

	if r.Keys.Auth == "" {
		v.Add("/keys/auth", "is required")
	}

	return v.Err()
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.UTC().Format(time.RFC3339)
}

// FromNotification converts an inbox entry.
func FromNotification(n models.Notification) Notification {
	out := Notification{
		ID: dto.FormatID(n.ID), Kind: string(n.Kind), CreatedAt: stamp(n.CreatedAt), ReadAt: stamp(n.ReadAt),
		AppVersion: n.AppVersion,
	}

	if n.ReportID.Valid {
		out.Report = &MonthlyReport{
			ID: dto.FormatID(n.ReportID), Month: n.ReportMonth.Format(dto.DateLayout), Scope: string(n.ReportScope),
		}
	}

	if n.Expense.ID.Valid {
		out.Expense = &NotificationExpense{
			ID: dto.FormatID(n.Expense.ID), Merchant: n.Expense.Merchant,
			Total: int64(n.Expense.Total), Currency: n.Expense.Currency,
		}
		if n.Expense.Portion != nil {
			p := int64(*n.Expense.Portion)
			out.Expense.Portion = &p
		}
	}

	if n.ActorID.Valid {
		out.Actor = &Actor{ID: dto.FormatID(n.ActorID), DisplayName: n.ActorName}
	}

	if n.Kind == models.NotifyChequeDue && n.Installment.N > 0 {
		in := n.Installment
		out.Cheque = &NotificationCheque{
			N: in.N, Count: in.Count, DueOn: in.DueOn.Format(dto.DateLayout), Amount: int64(in.Amount + in.Fee),
		}
	}

	if n.ExportID.Valid {
		out.Export = &NotificationExport{ID: dto.FormatID(n.ExportID), ExpiresAt: stamp(n.ExportExpiresAt)}
	}

	return out
}

// FromReport converts a monthly report.
func FromReport(m models.MonthlyReport) MonthlyReport {
	return MonthlyReport{
		ID: dto.FormatID(m.ID), Month: m.Month.Format(dto.DateLayout), Scope: string(m.Scope),
		Size: m.Size, CreatedAt: stamp(m.CreatedAt),
	}
}
