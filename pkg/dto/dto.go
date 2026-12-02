// Package dto holds helpers shared by the request and response types in
// its subpackages, one per domain. DTOs define the API (and sync) shape;
// models stay free of JSON concerns.
package dto

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// DateLayout is the format of calendar dates in the API.
const DateLayout = time.DateOnly

// ParseID parses an optional UUID; "" gives an invalid (NULL) ID.
func ParseID(s string) (pgtype.UUID, error) {
	var id pgtype.UUID
	if s == "" {
		return id, nil
	}

	if err := id.Scan(s); err != nil {
		return pgtype.UUID{}, err
	}

	return id, nil
}

// FormatID formats a UUID, or "" for an invalid (NULL) one.
func FormatID(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}

	return id.String()
}
