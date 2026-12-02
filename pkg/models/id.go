// Package models holds the domain types shared by repositories, services
// and DTOs. Models carry no JSON tags: the API shape lives in pkg/dto.
package models

import (
	"crypto/rand"
	"encoding/binary"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// NewID returns a UUIDv7 (RFC 9562): a 48-bit Unix millisecond timestamp
// followed by random bits, so IDs sort by creation time. Clients create
// their own IDs offline; the server uses this when it creates rows itself.
func NewID() pgtype.UUID {
	return newIDAt(time.Now())
}

func newIDAt(t time.Time) pgtype.UUID {
	var b [16]byte

	// crypto/rand.Read never returns an error (Go 1.24+).
	_, _ = rand.Read(b[6:])

	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(t.UnixMilli()))
	copy(b[:6], ts[2:])

	b[6] = (b[6] & 0x0f) | 0x70 // version 7
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10

	return pgtype.UUID{Bytes: b, Valid: true}
}
