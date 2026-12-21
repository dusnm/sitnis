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
	// Journal is the receipt as printed, line by line ("\n"), the QR code
	// left out; "" when the portal sends none.
	Journal string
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
// ReceiptState is what's stored of a receipt expense's fetched details.
type ReceiptState struct {
	// Link is the verification link; "" for an expense entered by hand.
	Link string
	// Fetched is whether its items are stored.
	Fetched bool
	// Journal is the receipt as printed; nil until fetched (and for
	// receipts fetched before 1.6.0, until the jobs catch up), "" when
	// the portal had none.
	Journal *string
}

type ReceiptRef struct {
	HouseholdID pgtype.UUID
	ExpenseID   pgtype.UUID
}
