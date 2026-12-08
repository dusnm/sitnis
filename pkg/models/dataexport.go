package models

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// DataExportStatus is where a data export is.
type DataExportStatus string

const (
	// DataExportPending is asked for and not built yet. While one is
	// pending the account can't be deleted.
	DataExportPending DataExportStatus = "pending"
	// DataExportReady can be downloaded until ExpiresAt.
	DataExportReady DataExportStatus = "ready"
	// DataExportFailed couldn't be built; the user may ask again.
	DataExportFailed DataExportStatus = "failed"
)

// DataExportTTL is how long a ready export is kept.
const DataExportTTL = 7 * 24 * time.Hour

// DataExportInterval is the least time between two requests by a user.
const DataExportInterval = 24 * time.Hour

// DataExport is a copy of a user's personal data (GDPR / ZZPL access and
// portability): a ZIP in file storage under StorageKey once ready.
type DataExport struct {
	ID          pgtype.UUID
	UserID      pgtype.UUID
	Status      DataExportStatus
	StorageKey  string
	Size        int64
	RequestedAt time.Time
	// ReadyAt and ExpiresAt are zero until it is ready.
	ReadyAt   time.Time
	ExpiresAt time.Time
	// Error is why it failed, for the logs; never shown to the user.
	Error string
}
