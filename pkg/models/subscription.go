package models

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Subscription is a recurring payment that never ends by itself: every
// period it becomes an expense of its owner (see package subscription),
// until it is cancelled.
type Subscription struct {
	ID          pgtype.UUID
	HouseholdID pgtype.UUID
	// OwnerID is the member whose expenses its charges become.
	OwnerID pgtype.UUID
	// AddedBy is who added it; invalid once they delete their account.
	AddedBy pgtype.UUID
	// Name is the service, and its charges' merchant.
	Name string
	// Amount is one charge, in minor units of Currency.
	Amount   Amount
	Currency string
	// Period is subscription.Weekly, Monthly, Months or Yearly; Months
	// is N for Months, 0 otherwise.
	Period string
	Months int
	// AnchorOn is the date charges are counted from, NextDueOn the next
	// one; dates, midnight UTC.
	AnchorOn  time.Time
	NextDueOn time.Time
	// CancelledAt is when it was cancelled; nil while it is charged.
	CancelledAt *time.Time
	// Website is the service's address; "" when none was given.
	Website string
	// IconKey is where its icon is stored; "" until one is.
	IconKey string
	// IconStatus is IconPending, IconReady or IconFailed; "" without a
	// website.
	IconStatus string
	// IconFetchedAt is when the icon was last fetched, for clients'
	// caches; zero until it was.
	IconFetchedAt time.Time
	CreatedAt     time.Time
}

// How fetching a subscription's icon from its website went.
const (
	IconPending = "pending"
	IconReady   = "ready"
	IconFailed  = "failed"
)

// Cancelled reports whether s is no longer charged.
func (s Subscription) Cancelled() bool { return s.CancelledAt != nil }
