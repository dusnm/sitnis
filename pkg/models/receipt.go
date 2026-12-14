package models

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Receipt is what the Tax Administration portal says about a fiscal
// receipt: the seller and the items. It fills in an expense that was
// created from the receipt's QR code.
type Receipt struct {
	InvoiceNumber string
	IssuedAt      time.Time
	// Total is in para; negative for a refund.
	Total Amount
	// TaxID is the seller's PIB.
	TaxID    string
	Merchant string
	Location string
	// Items have Name, Quantity and Total set; names exactly as printed.
	Items []Item
	// PaymentMethods are how it was paid (PaymentCard, PaymentCash, …),
	// each once, in the receipt's order; nil when the portal names none.
	PaymentMethods []string
}

// How a receipt was paid, as stored in expenses.payment_methods.
const (
	PaymentCard     = "card"
	PaymentCheque   = "cheque"
	PaymentCash     = "cash"
	PaymentInstant  = "instant"
	PaymentTransfer = "transfer"
	PaymentVoucher  = "voucher"
	PaymentOther    = "other"
)

// ReceiptRef names an expense whose receipt details are still to be
// fetched.
type ReceiptRef struct {
	HouseholdID pgtype.UUID
	ExpenseID   pgtype.UUID
}
