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

// NotifyMonthlyReport says a monthly report is ready.
const NotifyMonthlyReport NotificationKind = "monthly_report"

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
