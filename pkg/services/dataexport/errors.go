// Package dataexport builds copies of a user's personal data (GDPR /
// ZZPL rights of access and portability) in the background: asked for,
// compiled into a ZIP, kept for a week.
package dataexport

import "errors"

var (
	// ErrNotFound is an export that doesn't exist or isn't the user's.
	ErrNotFound = errors.New("data export not found")
	// ErrNotReady is an export that can't be downloaded (pending, failed
	// or expired).
	ErrNotReady = errors.New("data export not ready")
	// ErrTooSoon is a request within models.DataExportInterval of the
	// user's previous one.
	ErrTooSoon = errors.New("data export requested too soon")
)
