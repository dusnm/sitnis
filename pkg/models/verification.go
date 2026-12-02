package models

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// Errors from NewVerificationPayload; each wraps the detail (the version
// or length found).
var (
	// ErrVPVersion means the payload's format version isn't 3.
	ErrVPVersion = errors.New("verification payload: unsupported version")

	// ErrVPLength means the payload is shorter than 572 or longer than
	// 848 bytes, the limits the format allows.
	ErrVPLength = errors.New("verification payload: invalid length")

	// ErrVPBuyerIDLength means the buyer ID length byte exceeds 20.
	ErrVPBuyerIDLength = errors.New("verification payload: buyer ID longer than 20 bytes")

	// ErrVPEncryptedDataLength means what's left for the encrypted
	// internal data is neither 256 nor 512 bytes.
	ErrVPEncryptedDataLength = errors.New("verification payload: encrypted internal data is neither 256 nor 512 bytes")
)

// Names of the transaction and invoice types, indexed by the byte value
// the format uses ("Create Verification URL"): the transaction type at
// offset 42, the invoice type at offset 41. Values past the end of a table
// are reported as "Unknown".
var (
	vpTransactionTypes = []string{"Sale", "Refund"}
	vpInvoiceTypes     = []string{"Normal", "Pro Forma", "Copy", "Training", "Advance"}
)

// VPTransactionType is a receipt's transaction type: 0 is a sale, 1 a
// refund. It prints by name (fmt.Stringer), so logs show "Refund" rather
// than 1.
type VPTransactionType uint8

// Transaction types, with the byte values the format uses.
const (
	VPTransactionSale   VPTransactionType = iota // 0x00
	VPTransactionRefund                          // 0x01
)

// String implements fmt.Stringer; an unknown value is "Unknown".
func (v VPTransactionType) String() string {
	idx := int(v)
	if idx >= len(vpTransactionTypes) {
		return "Unknown"
	}

	return vpTransactionTypes[idx]
}

// VPInvoiceType is a receipt's invoice type: 0 normal, 1 pro forma,
// 2 copy, 3 training, 4 advance. Only normal invoices (and advances) are
// real purchases; pro forma, copy and training invoices aren't. It prints
// by name (fmt.Stringer).
type VPInvoiceType uint8

// Invoice types, with the byte values the format uses.
const (
	VPInvoiceNormal   VPInvoiceType = iota // 0x00
	VPInvoiceProForma                      // 0x01, not a purchase
	VPInvoiceCopy                          // 0x02, not a purchase
	VPInvoiceTraining                      // 0x03, not a purchase
	VPInvoiceAdvance                       // 0x04
)

// String implements fmt.Stringer; an unknown value is "Unknown".
func (v VPInvoiceType) String() string {
	idx := int(v)
	if idx >= len(vpInvoiceTypes) {
		return "Unknown"
	}

	return vpInvoiceTypes[idx]
}

// VPChecksum is the MD5 hash that ends a payload. It only detects
// corruption: anyone can compute it, so a valid checksum doesn't prove the
// receipt is genuine (the portal fetch does).
type VPChecksum struct {
	// Data is the hash as found in the payload (16 bytes).
	Data []byte
	// Valid reports whether Data is the MD5 of all the bytes before it.
	Valid bool
}

// VerificationPayload is the decoded binary payload (the "vl" query
// parameter) of a fiscal receipt's verification URL, the link in its QR
// code. Its format is specified in "Create Verification URL":
// https://tap.suf.purs.gov.rs/help/view/1920647237/Create-Verification-URL/en-US
type VerificationPayload struct {
	// Version of the binary format, currently 3
	Version uint8
	// UID, ASCII encoding (e.g. JKGB3K14)
	RequestedBy string
	// UID, ASCII encoding (e.g. JKGB3K14)
	SignedBy string
	// Int32 Little Endian
	TotalCounter int32
	// Int32 Little Endian
	TransactionTypeCounter int32
	// TotalInvoiceAmount * 10000 as UInt64 Little Endian
	TotalAmount uint64
	// Unix Timestamp (number of milliseconds), UInt64 Big Endian
	DateAndTime time.Time
	// 0x00 (Normal), 0x01 (Pro Forma), 0x02 (Copy), 0x03(Training),0x04(Advance)
	InvoiceType VPInvoiceType
	// 0x00 (Sale), 0x01 (Refund)
	TransactionType VPTransactionType
	// ASCII Encoded value, 0-20 bytes
	BuyerID string
	// Encrypted internal data received from SE after
	// Invoice Sign APDU command, 256 or 512 bytes
	EncryptedInternalData []byte
	// Signature received from SE after
	// Invoice Sign APDU command, 256 bytes
	Signature []byte
	// MD5 hash of all previous bytes
	Checksum VPChecksum
}

// NewVerificationPayload decodes a payload: the bytes of the "vl" query
// parameter after base64 decoding. It checks the structure only. A wrong
// checksum is not an error but reported in Checksum.Valid, so callers
// decide what to do with a corrupted payload.
//
// Errors are ErrVPVersion, ErrVPLength, ErrVPBuyerIDLength and
// ErrVPEncryptedDataLength, each wrapping the value found. The byte slices
// in the result share memory with payload.
func NewVerificationPayload(payload []byte) (VerificationPayload, error) {
	// Wrong magic number for this format
	if len(payload) > 0 && payload[0] != 0x03 {
		return VerificationPayload{}, fmt.Errorf("%w: %d", ErrVPVersion, payload[0])
	}

	const (
		minLen          = 572
		maxLen          = 848
		maxBuyerIDLen   = 20
		signatureLength = 256
		checksumLength  = 16
	)

	// Invalid payload length, as can be inferred in the docs.
	if len(payload) < minLen || len(payload) > maxLen {
		return VerificationPayload{}, fmt.Errorf("%w: %d bytes", ErrVPLength, len(payload))
	}

	var (
		version                     uint8  = payload[0]
		requestedBy                 string = string(payload[1 : 1+8])
		signedBy                    string = string(payload[9 : 9+8])
		totalCounter                uint32 = binary.LittleEndian.Uint32(payload[17 : 17+4])
		transactionTypeCounter      uint32 = binary.LittleEndian.Uint32(payload[21 : 21+4])
		totalAmount                 uint64 = binary.LittleEndian.Uint64(payload[25 : 25+8])
		dateAndTime                 uint64 = binary.BigEndian.Uint64(payload[33 : 33+8])
		invoiceType                 uint8  = payload[41]
		transactionType             uint8  = payload[42]
		buyerIDLength               int    = int(payload[43])
		buyerID                     string
		encryptedInternalDataOffset int = 44 + buyerIDLength
		encryptedInternalDataLength int = len(payload) - 44 - buyerIDLength - signatureLength - checksumLength
		encryptedInternalData       []byte
		signatureOffset             int = encryptedInternalDataOffset + encryptedInternalDataLength
		signature                   []byte
		checksum                    []byte
	)

	if buyerIDLength > maxBuyerIDLen {
		return VerificationPayload{}, fmt.Errorf("%w: %d bytes", ErrVPBuyerIDLength, buyerIDLength)
	}

	if buyerIDLength > 0 {
		buyerID = string(payload[44 : 44+buyerIDLength])
	}

	// Invalid length of the variable encrypted data
	if encryptedInternalDataLength != 256 && encryptedInternalDataLength != 512 {
		return VerificationPayload{}, fmt.Errorf("%w: %d bytes", ErrVPEncryptedDataLength, encryptedInternalDataLength)
	}

	encryptedInternalData = payload[encryptedInternalDataOffset : encryptedInternalDataOffset+encryptedInternalDataLength]
	signature = payload[signatureOffset : signatureOffset+signatureLength]
	checksum = payload[signatureOffset+signatureLength:]
	calculatedChecksum := md5.Sum(payload[:len(payload)-16])

	return VerificationPayload{
		Version:                version,
		RequestedBy:            requestedBy,
		SignedBy:               signedBy,
		TotalCounter:           int32(totalCounter),
		TransactionTypeCounter: int32(transactionTypeCounter),
		TotalAmount:            totalAmount,
		DateAndTime:            time.UnixMilli(int64(dateAndTime)).UTC(),
		InvoiceType:            VPInvoiceType(invoiceType),
		TransactionType:        VPTransactionType(transactionType),
		BuyerID:                buyerID,
		EncryptedInternalData:  encryptedInternalData,
		Signature:              signature,
		Checksum: VPChecksum{
			Data:  checksum,
			Valid: bytes.Equal(checksum, calculatedChecksum[:]),
		},
	}, nil
}
