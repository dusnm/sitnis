package models

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// ReportScope is whose expenses a user's monthly report covers.
type ReportScope string

const (
	// ReportHousehold covers the whole household's expenses (the
	// default).
	ReportHousehold ReportScope = "household"
	// ReportOwn covers only the user's own.
	ReportOwn ReportScope = "own"
)

// ValidReportScope reports whether s is a report scope.
func ValidReportScope(s string) bool {
	return s == string(ReportHousehold) || s == string(ReportOwn)
}

// MonthlyReport is a month's expenses as a PDF, made for one user and
// kept in file storage.
type MonthlyReport struct {
	ID          pgtype.UUID
	UserID      pgtype.UUID
	HouseholdID pgtype.UUID
	// Month is the month's first day (a date, UTC midnight).
	Month      time.Time
	Scope      ReportScope
	StorageKey string
	Size       int64
	CreatedAt  time.Time
}

// NotificationKind is what a notification is about.
type NotificationKind string

const (
	// NotifyMonthlyReport says a monthly report is ready.
	NotifyMonthlyReport NotificationKind = "monthly_report"
	// NotifyExpenseAssigned says another member added an expense for the
	// user, or gave them one.
	NotifyExpenseAssigned NotificationKind = "expense_assigned"
	// NotifyDataExport says a copy of the user's data (ExportID) is ready
	// to download.
	NotifyDataExport NotificationKind = "data_export"
	// NotifyExpenseSplit says another member split a bill with the user.
	NotifyExpenseSplit NotificationKind = "expense_split"
	// NotifyAppUpdated says the server was updated to a new release
	// (AppVersion); every user gets one per release.
	NotifyAppUpdated NotificationKind = "app_updated"
	// NotifyChequeDue says one of the user's cheques (Installment of
	// Expense's plan) can be cashed tomorrow.
	NotifyChequeDue NotificationKind = "cheque_due"
)

// Notification is an entry in a user's inbox: a kind and what it is
// about; clients word it.
type Notification struct {
	ID        pgtype.UUID
	UserID    pgtype.UUID
	Kind      NotificationKind
	CreatedAt time.Time
	// ReadAt is zero until the user has seen it.
	ReadAt time.Time
	// ReportID, ReportMonth and ReportScope are the report a
	// NotifyMonthlyReport is about.
	ReportID    pgtype.UUID
	ReportMonth time.Time
	ReportScope ReportScope
	// Expense is the expense a NotifyExpenseAssigned, NotifyExpenseSplit
	// or NotifyChequeDue is about (its ID, merchant, total and currency); for a split, its
	// Portion is the user's part.
	Expense Expense
	// ActorID and ActorName are the member who added or gave it; invalid
	// and "" once they delete their account.
	ActorID   pgtype.UUID
	ActorName string
	// ExportID is the data export a NotifyDataExport is about, and
	// ExportExpiresAt when it is deleted (zero until ready).
	ExportID        pgtype.UUID
	ExportExpiresAt time.Time
	// AppVersion is the release a NotifyAppUpdated announces, e.g.
	// "1.1.0".
	AppVersion string
	// Installment is the cheque a NotifyChequeDue is about: its N of
	// Count, the day it can be cashed (DueOn), and its Amount and Fee.
	// Zero when its plan changed and it is gone.
	Installment Obligation
}

// PushSubscription is a browser's Web Push subscription, valid while
// the session it was made in lasts.
type PushSubscription struct {
	ID        pgtype.UUID
	UserID    pgtype.UUID
	SessionID pgtype.UUID
	// Endpoint is the push service URL; P256DH and Auth are the browser's
	// public key and auth secret, base64url.
	Endpoint     string
	P256DH, Auth string
	CreatedAt    time.Time
}
