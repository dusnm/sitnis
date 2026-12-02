package models

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
	"time"
)

// vp describes a payload to build, following the table in "Create
// Verification URL" field by field.
type vp struct {
	version         byte
	requestedBy     string
	signedBy        string
	totalCounter    uint32
	txCounter       uint32
	totalAmount     uint64
	millis          uint64
	invoiceType     byte
	transactionType byte
	buyerID         string
	encryptedLen    int
	signatureLen    int
	badChecksum     bool
}

func validVP() vp {
	return vp{
		version:      3,
		requestedBy:  "AB12CD34",
		signedBy:     "EF56GH78",
		totalCounter: 91159,
		txCounter:    90567,
		totalAmount:  4500000, // 450.00 × 10000
		millis:       uint64(time.Date(2026, 11, 25, 18, 30, 52, 0, time.UTC).UnixMilli()),
		encryptedLen: 256,
		signatureLen: 256,
	}
}

func (v vp) build() []byte {
	b := []byte{v.version}
	b = append(b, v.requestedBy...)
	b = append(b, v.signedBy...)
	b = binary.LittleEndian.AppendUint32(b, v.totalCounter)
	b = binary.LittleEndian.AppendUint32(b, v.txCounter)
	b = binary.LittleEndian.AppendUint64(b, v.totalAmount)
	b = binary.BigEndian.AppendUint64(b, v.millis)
	b = append(b, v.invoiceType, v.transactionType, byte(len(v.buyerID)))
	b = append(b, v.buyerID...)
	b = append(b, bytes.Repeat([]byte{0xEE}, v.encryptedLen)...)
	b = append(b, bytes.Repeat([]byte{0x5A}, v.signatureLen)...)

	sum := md5.Sum(b)
	if v.badChecksum {
		sum[0] ^= 0xFF
	}

	return append(b, sum[:]...)
}

func TestVerificationPayloadDecodes(t *testing.T) {
	v := validVP()
	raw := v.build()
	if len(raw) != 572 {
		t.Fatalf("test payload is %d bytes, want the minimum 572", len(raw))
	}

	p, err := NewVerificationPayload(raw)
	if err != nil {
		t.Fatal(err)
	}

	if p.Version != 3 || p.RequestedBy != "AB12CD34" || p.SignedBy != "EF56GH78" ||
		p.TotalCounter != 91159 || p.TransactionTypeCounter != 90567 || p.TotalAmount != 4500000 ||
		p.InvoiceType != 0 || p.TransactionType != 0 || p.BuyerID != "" {
		t.Fatalf("payload %+v", p)
	}

	if want := time.Date(2026, 11, 25, 18, 30, 52, 0, time.UTC); !p.DateAndTime.Equal(want) {
		t.Fatalf("DateAndTime %v, want %v", p.DateAndTime, want)
	}

	// Decoded as UTC whatever the server's time zone.
	if p.DateAndTime.Location() != time.UTC {
		t.Fatalf("DateAndTime in %v, want UTC", p.DateAndTime.Location())
	}

	if len(p.EncryptedInternalData) != 256 || p.EncryptedInternalData[0] != 0xEE || p.EncryptedInternalData[255] != 0xEE {
		t.Fatalf("encrypted internal data: %d bytes", len(p.EncryptedInternalData))
	}

	if len(p.Signature) != 256 || p.Signature[0] != 0x5A || p.Signature[255] != 0x5A {
		t.Fatalf("signature: %d bytes", len(p.Signature))
	}

	if !p.Checksum.Valid || len(p.Checksum.Data) != 16 || !bytes.Equal(p.Checksum.Data, raw[556:]) {
		t.Fatalf("checksum %+v", p.Checksum)
	}
}

func TestVerificationPayloadVariants(t *testing.T) {
	cases := map[string]func(*vp){
		"buyer ID":                 func(v *vp) { v.buyerID = "10:123456789" },
		"20-byte buyer ID":         func(v *vp) { v.buyerID = "12345678901234567890" },
		"512-byte encrypted data":  func(v *vp) { v.encryptedLen = 512 },
		"maximum length (848)":     func(v *vp) { v.encryptedLen, v.buyerID = 512, "12345678901234567890" },
		"refund":                   func(v *vp) { v.transactionType = 1 },
		"advance invoice":          func(v *vp) { v.invoiceType = 4 },
		"counter above int32 sign": func(v *vp) { v.totalCounter = 0x7FFFFFFF },
	}

	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			v := validVP()
			change(&v)
			raw := v.build()

			p, err := NewVerificationPayload(raw)
			if err != nil {
				t.Fatalf("%d bytes: %v", len(raw), err)
			}

			if p.BuyerID != v.buyerID || len(p.EncryptedInternalData) != v.encryptedLen || len(p.Signature) != 256 ||
				uint8(p.InvoiceType) != v.invoiceType || uint8(p.TransactionType) != v.transactionType ||
				uint32(p.TotalCounter) != v.totalCounter || !p.Checksum.Valid {
				t.Fatalf("payload %+v", p)
			}
		})
	}
}

func TestVerificationPayloadBadChecksum(t *testing.T) {
	v := validVP()
	v.badChecksum = true

	p, err := NewVerificationPayload(v.build())
	if err != nil {
		t.Fatal(err)
	}

	if p.Checksum.Valid {
		t.Fatal("a wrong checksum was reported valid")
	}

	// One flipped data byte also invalidates it.
	raw := validVP().build()
	raw[30] ^= 1
	if p, _ := NewVerificationPayload(raw); p.Checksum.Valid {
		t.Fatal("corrupted data passed the checksum")
	}
}

func TestVerificationPayloadErrors(t *testing.T) {
	cases := []struct {
		name string
		raw  func() []byte
		want error
	}{
		{"empty", func() []byte { return nil }, ErrVPLength},
		{"version 2", func() []byte { v := validVP(); v.version = 2; return v.build() }, ErrVPVersion},
		{"too short", func() []byte { return validVP().build()[:571] }, ErrVPLength},
		{"too long", func() []byte { return append(validVP().build(), make([]byte, 849-572)...) }, ErrVPLength},
		{"buyer ID over 20", func() []byte {
			v := validVP()
			v.buyerID = "123456789012345678901"
			return v.build()
		}, ErrVPBuyerIDLength},
		{"encrypted data 300", func() []byte { v := validVP(); v.encryptedLen = 300; return v.build() }, ErrVPEncryptedDataLength},
		{"buyer ID length doesn't fit", func() []byte {
			raw := validVP().build()
			raw[43] = 10 // claims a buyer ID the payload doesn't have room for
			return raw
		}, ErrVPEncryptedDataLength},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, err := NewVerificationPayload(c.raw())
			if !errors.Is(err, c.want) {
				t.Fatalf("error %v, want %v", err, c.want)
			}

			if p.Version != 0 || p.Signature != nil {
				t.Fatalf("a partial payload came back with the error: %+v", p)
			}
		})
	}
}

// The names follow the byte values in the specification's table, and
// values past the known ones are "Unknown" (every uint8 is safe).
func TestVerificationPayloadTypeNames(t *testing.T) {
	invoice := map[VPInvoiceType]string{0x00: "Normal", 0x01: "Pro Forma", 0x02: "Copy", 0x03: "Training", 0x04: "Advance"}
	transaction := map[VPTransactionType]string{0x00: "Sale", 0x01: "Refund"}

	for v := range 256 {
		want, ok := invoice[VPInvoiceType(v)]
		if !ok {
			want = "Unknown"
		}

		if got := VPInvoiceType(v).String(); got != want {
			t.Errorf("VPInvoiceType(%d) = %q, want %q", v, got, want)
		}

		want, ok = transaction[VPTransactionType(v)]
		if !ok {
			want = "Unknown"
		}

		if got := VPTransactionType(v).String(); got != want {
			t.Errorf("VPTransactionType(%d) = %q, want %q", v, got, want)
		}
	}
}

// The constants have the specification's byte values and names; this
// catches the iota order and the name tables drifting apart.
func TestVerificationPayloadTypeConstants(t *testing.T) {
	invoices := []struct {
		c    VPInvoiceType
		b    byte
		name string
	}{
		{VPInvoiceNormal, 0x00, "Normal"},
		{VPInvoiceProForma, 0x01, "Pro Forma"},
		{VPInvoiceCopy, 0x02, "Copy"},
		{VPInvoiceTraining, 0x03, "Training"},
		{VPInvoiceAdvance, 0x04, "Advance"},
	}
	for _, c := range invoices {
		if byte(c.c) != c.b || c.c.String() != c.name {
			t.Errorf("%s = %#02x, want %#02x %q", c.c, byte(c.c), c.b, c.name)
		}
	}

	transactions := []struct {
		c    VPTransactionType
		b    byte
		name string
	}{
		{VPTransactionSale, 0x00, "Sale"},
		{VPTransactionRefund, 0x01, "Refund"},
	}
	for _, c := range transactions {
		if byte(c.c) != c.b || c.c.String() != c.name {
			t.Errorf("%s = %#02x, want %#02x %q", c.c, byte(c.c), c.b, c.name)
		}
	}

	// Every name in the tables has a constant.
	if len(vpInvoiceTypes) != len(invoices) || len(vpTransactionTypes) != len(transactions) {
		t.Fatalf("%d invoice and %d transaction names, but %d and %d constants",
			len(vpInvoiceTypes), len(vpTransactionTypes), len(invoices), len(transactions))
	}
}

// Logs and %v print the names, not the numbers.
func TestVerificationPayloadTypesFormat(t *testing.T) {
	v := validVP()
	v.invoiceType, v.transactionType = byte(VPInvoiceAdvance), byte(VPTransactionRefund)

	p, err := NewVerificationPayload(v.build())
	if err != nil {
		t.Fatal(err)
	}

	if p.InvoiceType != VPInvoiceAdvance || p.TransactionType != VPTransactionRefund {
		t.Fatalf("decoded %d/%d", p.InvoiceType, p.TransactionType)
	}

	if got := fmt.Sprintf("%v/%v", p.InvoiceType, p.TransactionType); got != "Advance/Refund" {
		t.Fatalf("formatted as %q", got)
	}

	if got := fmt.Sprintf("%d", p.InvoiceType); got != "4" {
		t.Fatalf("%%d gives %q; the number must stay available", got)
	}
}

func FuzzVerificationPayload(f *testing.F) {
	f.Add(validVP().build())
	f.Add([]byte{3})
	f.Add(bytes.Repeat([]byte{3}, 848))

	f.Fuzz(func(t *testing.T, raw []byte) {
		p, err := NewVerificationPayload(raw)
		if err != nil {
			return
		}

		if len(p.Signature) != 256 || len(p.Checksum.Data) != 16 ||
			(len(p.EncryptedInternalData) != 256 && len(p.EncryptedInternalData) != 512) {
			t.Fatalf("inconsistent payload from %d bytes", len(raw))
		}
	})
}
