package models

import (
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// User is an account holder. Users are grouped in households, which own
// the expenses and categories; an expense's OwnerID is the user who added
// it. Credentials live in Auth.
type User struct {
	ID          pgtype.UUID
	Email       string
	DisplayName string
	// PhotoKey is the profile photo's key in file storage; empty when the
	// user has no photo (NULL in the database).
	PhotoKey string
	// Currency is what amounts are shown in; others are converted.
	Currency string
	// SecondaryCurrency is the one the app can switch every amount to;
	// empty for none. Never the same as Currency.
	SecondaryCurrency string
	// ReportScope is whose expenses the user's monthly report covers.
	ReportScope ReportScope
	// EmailVerifiedAt is when the user confirmed Email by a mailed link;
	// zero while unverified.
	EmailVerifiedAt time.Time
	// EmailPrefs are the notification emails the user wants.
	EmailPrefs EmailPrefs
	// AppPrefs are the notifications the user wants in the inbox.
	AppPrefs AppPrefs
}

// AppPrefs are the notifications a user wants in their inbox, which are
// also pushed to their devices; all off by default. A copy of their data
// being ready (NotifyDataExport) is always announced.
type AppPrefs struct {
	// Reports: a monthly report is ready (NotifyMonthlyReport).
	Reports bool
	// Expenses: another member added an expense for the user or gave
	// them one (NotifyExpenseAssigned).
	Expenses bool
	// Cheques: one of the user's cheques can be cashed tomorrow
	// (NotifyChequeDue).
	Cheques bool
}

// EmailVerified reports whether the user's address is confirmed.
func (u User) EmailVerified() bool { return !u.EmailVerifiedAt.IsZero() }

// Argon2Params are the Argon2id cost parameters a password hash was made
// with.
type Argon2Params struct {
	// Time is the number of passes over memory.
	Time uint32
	// Memory is in KiB.
	Memory  uint32
	Threads uint8
}

// DefaultArgon2Params are used for new hashes: 2 passes over 64 MiB with
// one thread. When they are raised, hashes made with older parameters are
// replaced on the user's next successful login.
var DefaultArgon2Params = Argon2Params{Time: 2, Memory: 64 * 1024, Threads: 1}

// Auth holds a user's credentials (one row per user).
type Auth struct {
	UserID pgtype.UUID

	// PasswordHash is the Argon2id output for the password and
	// PasswordSalt, made with Argon2.
	PasswordHash []byte
	PasswordSalt []byte
	Argon2       Argon2Params

	// TOTPKey is the encrypted TOTP secret; nil when TOTP is off. Store it
	// only after the user has confirmed a first code.
	TOTPKey []byte
	// TOTPAlgorithm is "SHA1" or "SHA256"; empty when TOTP is off.
	TOTPAlgorithm string
	// TOTPLastStep is the last accepted 30-second step; nil if none yet.
	TOTPLastStep *int64
}

// TOTPEnabled reports whether logins need a TOTP code.
func (a Auth) TOTPEnabled() bool {
	return len(a.TOTPKey) > 0
}

// NeedsRehash reports whether the hash was made with parameters other
// than current, and should be replaced after a successful login.
func (a Auth) NeedsRehash(current Argon2Params) bool {
	return a.Argon2 != current
}

// Household groups users who share expenses: every member can read and
// change every expense of it.
type Household struct {
	ID        pgtype.UUID
	Name      string
	CreatedAt time.Time
	Members   []Member
}

// Personal reports whether the household has only one member.
func (h Household) Personal() bool {
	return len(h.Members) <= 1
}

// Member is a user in a household.
type Member struct {
	UserID      pgtype.UUID
	DisplayName string
	JoinedAt    time.Time
	// PhotoKey is the member's profile photo key; empty without one.
	PhotoKey string
}

// PhotoVersion is the part of a photo key that changes with each new
// photo ("users/<id>/photo-<version>.jpg"), for clients' caches; empty
// without a photo.
func PhotoVersion(key string) string {
	if key == "" {
		return ""
	}

	name := key[strings.LastIndexByte(key, '/')+1:]
	name = strings.TrimSuffix(strings.TrimPrefix(name, "photo-"), ".jpg")

	return name
}

// InvitesPerUser is how many registration invites a user may issue; one
// revoked before use doesn't count.
const InvitesPerUser = 10

// Invite is a registration invite. Its code is only known when it is
// made; the database keeps a hash.
type Invite struct {
	ID        pgtype.UUID
	CreatedBy pgtype.UUID // invalid for invites made with `sitnis invite`
	CreatedAt time.Time
	UsedBy    pgtype.UUID
	// UsedByName is the display name of who used it, when listing.
	UsedByName string
	UsedAt     time.Time // zero while unused
	RevokedAt  time.Time // zero unless revoked
}

// Status is "unused", "used" or "revoked".
func (i Invite) Status() string {
	switch {
	case !i.UsedAt.IsZero():
		return "used"
	case !i.RevokedAt.IsZero():
		return "revoked"
	}

	return "unused"
}
