// Package dataexports holds the API types for copies of a user's personal
// data (GET/POST /api/v1/me/exports).
package dataexports

import (
	"time"

	"sitnis/pkg/dto"
	"sitnis/pkg/models"
)

// DataExport is a requested copy of the user's data. Once ready, its ZIP
// is at /api/v1/me/exports/{id}/zip until ExpiresAt.
type DataExport struct {
	ID          string `json:"id" format:"uuid"`
	Status      string `json:"status" enums:"pending,ready,failed" example:"ready"`
	RequestedAt string `json:"requested_at" format:"date-time"`
	// ReadyAt, ExpiresAt and Size are set once it is ready.
	ReadyAt   string `json:"ready_at,omitempty" format:"date-time"`
	ExpiresAt string `json:"expires_at,omitempty" format:"date-time"`
	Size      int64  `json:"size,omitempty" example:"482133"`
} //	@name	DataExport

// FromModel converts a data export.
func FromModel(e models.DataExport) DataExport {
	out := DataExport{
		ID: dto.FormatID(e.ID), Status: string(e.Status), RequestedAt: stamp(e.RequestedAt),
		ReadyAt: stamp(e.ReadyAt), ExpiresAt: stamp(e.ExpiresAt),
	}
	if e.Status == models.DataExportReady {
		out.Size = e.Size
	}

	return out
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.UTC().Format(time.RFC3339)
}
