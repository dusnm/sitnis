package models

import (
	"math"
	"math/big"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestNewID(t *testing.T) {
	const n = 10000
	seen := make(map[[16]byte]bool, n)

	for range n {
		id := NewID()
		if !id.Valid {
			t.Fatal("invalid ID")
		}

		if v := id.Bytes[6] >> 4; v != 7 {
			t.Fatalf("version %d, want 7", v)
		}

		if v := id.Bytes[8] >> 6; v != 0b10 {
			t.Fatalf("variant %b, want 10", v)
		}

		if seen[id.Bytes] {
			t.Fatalf("duplicate ID %s", id)
		}
		seen[id.Bytes] = true
	}
}

func TestAmountString(t *testing.T) {
	cases := []struct {
		a    Amount
		want string
	}{
		{0, "0,00"},
		{5, "0,05"},
		{45000, "450,00"},
		{123456, "1234,56"},
		{-1230, "-12,30"},
		{-5, "-0,05"},
		{math.MinInt64, "-92233720368547758,08"},
	}

	for _, c := range cases {
		if got := c.a.String(); got != c.want {
			t.Errorf("Amount(%d).String() = %q, want %q", int64(c.a), got, c.want)
		}
	}
}

func TestQuantityNumeric(t *testing.T) {
	for _, q := range []Quantity{0, 1, 1000, 1500, 123456789, -250} {
		n, err := q.NumericValue()
		if err != nil {
			t.Fatal(err)
		}

		var back Quantity
		if err := back.ScanNumeric(n); err != nil || back != q {
			t.Fatalf("round trip %d: got %d, %v", q, back, err)
		}
	}

	// Postgres may return other scales: 1.5 as 15e-1, 2 as 2e0.
	cases := []struct {
		n    pgtype.Numeric
		want Quantity
	}{
		{pgtype.Numeric{Int: big.NewInt(15), Exp: -1, Valid: true}, 1500},
		{pgtype.Numeric{Int: big.NewInt(2), Exp: 0, Valid: true}, 2000},
		{pgtype.Numeric{Int: big.NewInt(3), Exp: 2, Valid: true}, 300000},
	}
	for _, c := range cases {
		var q Quantity
		if err := q.ScanNumeric(c.n); err != nil || q != c.want {
			t.Errorf("ScanNumeric(%v) = %d, %v; want %d", c.n, q, err, c.want)
		}
	}

	var q Quantity
	if err := q.ScanNumeric(pgtype.Numeric{Int: big.NewInt(12345), Exp: -4, Valid: true}); err == nil {
		t.Error("accepted four decimals")
	}

	if err := q.ScanNumeric(pgtype.Numeric{}); err == nil {
		t.Error("accepted NULL")
	}

	if s := Quantity(1500).String(); s != "1,500" {
		t.Errorf("String() = %q", s)
	}
}

func TestAuthNeedsRehash(t *testing.T) {
	a := Auth{Argon2: DefaultArgon2Params}
	if a.NeedsRehash(DefaultArgon2Params) {
		t.Fatal("current parameters need a rehash")
	}

	raised := DefaultArgon2Params
	raised.Memory *= 2
	if !a.NeedsRehash(raised) {
		t.Fatal("outdated parameters do not need a rehash")
	}
}

func TestItemNormalizedName(t *testing.T) {
	n := Item{Name: " Karelia Slims KOM (Ђ)"}.NormalizedName()
	if n.Text != "karelia slims" || n.Key != "karelia slims" {
		t.Fatalf("NormalizedName() = %+v", n)
	}
}

func TestIDTime(t *testing.T) {
	at := time.Date(2026, 12, 7, 12, 30, 15, 250_000_000, time.UTC)
	if got, ok := IDTime(newIDAt(at)); !ok || !got.Equal(at) {
		t.Fatalf("IDTime = %v, %v; want %v", got, ok, at)
	}

	// Not a UUIDv7 (here version 4): no time.
	v4 := NewID()
	v4.Bytes[6] = (v4.Bytes[6] & 0x0f) | 0x40
	if _, ok := IDTime(v4); ok {
		t.Fatal("a UUIDv4 has a time")
	}
}
