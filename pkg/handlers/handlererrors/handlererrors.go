// Package handlererrors turns domain errors from services and
// repositories into HTTP errors, in one place.
package handlererrors

import (
	"errors"
	"net/http"

	"github.com/dusnm/sienna"

	"sitnis/pkg/repositories"
	categoriesrepo "sitnis/pkg/repositories/categories"
	expensesrepo "sitnis/pkg/repositories/expenses"
	invitesrepo "sitnis/pkg/repositories/invites"
	adminsvc "sitnis/pkg/services/admin"
	"sitnis/pkg/services/auth"
	"sitnis/pkg/services/budgets"
	categorysvc "sitnis/pkg/services/categories"
	"sitnis/pkg/services/dataexport"
	"sitnis/pkg/services/expenses"
	"sitnis/pkg/services/households"
	invitesvc "sitnis/pkg/services/invites"
	"sitnis/pkg/services/itemexport"
	"sitnis/pkg/services/monthlyreports"
	"sitnis/pkg/services/notifications"
	ratesvc "sitnis/pkg/services/rates"
	"sitnis/pkg/services/receipts"
	"sitnis/pkg/services/reports"
	"sitnis/pkg/services/shoplogos"
	"sitnis/pkg/services/subscriptions"
	"sitnis/pkg/services/users"
)

type rule struct {
	err     error
	status  int
	message string
	// code is a machine-readable code for clients; optional.
	code string
}

// rules are checked in order with errors.Is; the message is what the
// client sees, the original error is kept as the cause for logs.
var rules = []rule{

	{repositories.ErrNotFound, http.StatusNotFound, "The resource was not found.", ""},
	{expenses.ErrNotFound, http.StatusNotFound, "The expense was not found.", ""},
	{users.ErrNotFound, http.StatusNotFound, "The user was not found.", ""},
	{users.ErrNoPhoto, http.StatusNotFound, "The user has no photo.", "no_photo"},
	{households.ErrNotFound, http.StatusNotFound, "The household was not found.", ""},
	{households.ErrInviteNotFound, http.StatusNotFound, "The invite code is unknown, already used or expired.", "invite_not_found"},
	{households.ErrNotMember, http.StatusNotFound, "That user isn't a member of your household.", "not_a_member"},
	{households.ErrAlreadyMember, http.StatusConflict, "You're already a member of this household.", "already_member"},
	{invitesrepo.ErrExhausted, http.StatusConflict, "You have no invites left.", "invites_exhausted"},
	{invitesrepo.ErrUsed, http.StatusConflict, "The invite was already used.", "invite_used"},
	{invitesvc.ErrNotFound, http.StatusNotFound, "The invite is unknown, used or revoked.", "invalid_invite"},
	{auth.ErrInvalidInvite, http.StatusUnprocessableEntity, "Registration needs a valid invite.", "invalid_invite"},
	{auth.ErrTOTPRequired, http.StatusUnprocessableEntity, "Two-factor authentication is on: enter a code from your authenticator app.", "totp_required"},
	{reports.ErrPeriod, http.StatusUnprocessableEntity, "The report period is not valid.", "invalid_period"},
	{ratesvc.ErrNoRates, http.StatusServiceUnavailable, "No exchange rates have been fetched yet; try again later.", "no_rates"},
	{households.ErrLastMember, http.StatusConflict, "You're the household's only member, so you can't leave it.", "last_member"},
	{households.ErrRemoveSelf, http.StatusConflict, "To leave the household, use leave instead of removing yourself.", "remove_self"},
	{households.ErrInvalidName, http.StatusUnprocessableEntity, "The household name must be 1 to 100 characters.", "invalid_household_name"},

	{categoriesrepo.ErrNameTaken, http.StatusConflict, "A category with this name already exists.", "category_exists"},
	{categoriesrepo.ErrDefault, http.StatusConflict, "Default categories can be renamed but not deleted.", "category_default"},
	{categorysvc.ErrInvalidName, http.StatusUnprocessableEntity, "The category name must be 1 to 60 characters.", "invalid_category_name"},
	{itemexport.ErrTooMany, http.StatusUnprocessableEntity, "Too many items to export; narrow the filters.", "too_many_items"},
	{categoriesrepo.ErrGroupNameTaken, http.StatusConflict, "A category group with this name already exists.", "group_exists"},
	{categoriesrepo.ErrGroupDefault, http.StatusConflict, "The Ostalo group can't be deleted.", "group_default"},
	{categoriesrepo.ErrGroupNotFound, http.StatusUnprocessableEntity, "The category group does not exist.", "group_not_found"},
	{categorysvc.ErrInvalidGroupName, http.StatusUnprocessableEntity, "The group name must be 1 to 60 characters.", "invalid_group_name"},

	{expenses.ErrDuplicateInvoice, http.StatusConflict, "This receipt was already imported.", "duplicate_receipt"},
	{expensesrepo.ErrDuplicateInvoice, http.StatusConflict, "This receipt was already imported.", "duplicate_receipt"},
	{expenses.ErrReceiptReadOnly, http.StatusConflict, "Receipt expenses can't be edited; their details come from the receipt.", "receipt_read_only"},
	{expenses.ErrIDTaken, http.StatusConflict, "An expense or item with this ID already exists.", "id_taken"},
	{expenses.ErrHasItems, http.StatusConflict, "An expense with items can't be put in a group; categorize its items instead.", "has_items"},
	{expensesrepo.ErrIDTaken, http.StatusConflict, "An expense with this ID already exists.", "id_taken"},
	{auth.ErrEmailTaken, http.StatusConflict, "An account with this email already exists.", "email_taken"},

	{adminsvc.ErrNotRetryable, http.StatusConflict, "The mail can't be sent again: it wasn't given up on, or its link no longer works.", "not_retryable"},
	{adminsvc.ErrJobRunning, http.StatusConflict, "The job is running.", "job_running"},
	{adminsvc.ErrJobNotRunnable, http.StatusConflict, "This job can't be started by hand.", "job_not_runnable"},
	{adminsvc.ErrUnknownJob, http.StatusNotFound, "There is no such job.", ""},

	{auth.ErrInvalidCredentials, http.StatusUnauthorized, "The email, password or code is incorrect.", "invalid_credentials"},
	{auth.ErrPendingToken, http.StatusUnauthorized, "Complete the TOTP step first.", "totp_required"},
	{auth.ErrInvalidToken, http.StatusUnauthorized, "The session has ended; sign in again.", "invalid_token"},
	{auth.ErrTooManyAttempts, http.StatusTooManyRequests, "Too many failed attempts; try again later.", "rate_limited"},
	{auth.ErrEmailRateLimited, http.StatusTooManyRequests, "Too many emails asked for; try again later.", "rate_limited"},

	{auth.ErrDisposableEmail, http.StatusUnprocessableEntity, "Addresses at disposable-mail services aren't accepted; use your own address.", "disposable_email"},
	{auth.ErrEmailUnverified, http.StatusForbidden, "Confirm your email address first: open the link we sent you.", "email_unverified"},
	{auth.ErrInvalidEmailToken, http.StatusUnprocessableEntity, "The link is invalid, expired or already used.", "invalid_link"},
	{auth.ErrEmailDisabled, http.StatusConflict, "Email is not set up on this server.", "email_disabled"},
	{auth.ErrSameEmail, http.StatusUnprocessableEntity, "That is already your address.", "same_email"},

	{auth.ErrSessionNotFound, http.StatusNotFound, "The session was not found.", "session_not_found"},
	{auth.ErrTOTPAlreadyEnabled, http.StatusConflict, "Two-factor authentication is already on.", "totp_already_enabled"},
	{auth.ErrTOTPNotEnabled, http.StatusConflict, "Two-factor authentication is off.", "totp_not_enabled"},
	{auth.ErrInvalidTOTPCode, http.StatusUnprocessableEntity, "The code is not valid. Check that your device's clock is correct; if you chose SHA-256, your authenticator app may not support it.", "invalid_totp_code"},
	{auth.ErrInvalidTOTPSetup, http.StatusUnprocessableEntity, "The secret or algorithm is not valid; start the setup again.", "invalid_totp_setup"},
	{auth.ErrPasswordLength, http.StatusUnprocessableEntity, "The password must be 8 to 1024 bytes long.", "password_length"},

	{expenses.ErrCategoryNotOwned, http.StatusUnprocessableEntity, "The category does not exist.", "category_not_found"},
	{expenses.ErrGroupNotOwned, http.StatusUnprocessableEntity, "The category group does not exist.", "group_not_found"},
	{expenses.ErrOwnerNotMember, http.StatusUnprocessableEntity, "The expense's owner must be a member of your household.", "owner_not_member"},
	{expensesrepo.ErrNotMember, http.StatusUnprocessableEntity, "The expense's owner must be a member of your household.", "owner_not_member"},
	{expenses.ErrSplitNotMember, http.StatusUnprocessableEntity, "A bill can only be split among members of your household.", "split_not_member"},
	{expenses.ErrSplitInvalid, http.StatusUnprocessableEntity, "Name each member once, with values that add up.", "split_invalid"},
	{expenses.ErrSplitNotAllowed, http.StatusUnprocessableEntity, "A refund can't be split.", "split_not_allowed"},
	{expenses.ErrPlanInvalid, http.StatusUnprocessableEntity, "Give 1 to 36 installments, with amounts that add up to the total or none.", "plan_invalid"},
	{expenses.ErrPlanNotAllowed, http.StatusUnprocessableEntity, "A refund, or a bill others paid part of, can't be paid in installments.", "plan_not_allowed"},
	{expenses.ErrOutsideNotAllowed, http.StatusConflict, "Only a bill paid at once can have a part others paid.", "outside_not_allowed"},
	{expenses.ErrOutsideInvalid, http.StatusUnprocessableEntity, "Give the bill's items once each, at most their quantity, less than the whole bill.", "outside_invalid"},
	{subscriptions.ErrNotFound, http.StatusNotFound, "The subscription was not found.", "subscription_not_found"},
	{subscriptions.ErrNoIcon, http.StatusNotFound, "The subscription has no icon.", "no_icon"},
	{shoplogos.ErrNotFound, http.StatusNotFound, "There is no logo for that shop.", "no_shop_logo"},
	{subscriptions.ErrInvalid, http.StatusUnprocessableEntity, "Give the subscription a name, a positive amount, a display currency and a period.", "validation_error"},
	{subscriptions.ErrPastDate, http.StatusUnprocessableEntity, "The next charge must be today or later.", "past_date"},
	{subscriptions.ErrOwnerNotMember, http.StatusUnprocessableEntity, "The subscription's owner must be a member of your household.", "owner_not_member"},
	{subscriptions.ErrCancelled, http.StatusConflict, "The subscription is cancelled; resume it first.", "subscription_cancelled"},
	{subscriptions.ErrNotCancelled, http.StatusConflict, "The subscription isn't cancelled.", "subscription_active"},
	{auth.ErrConfirmationRequired, http.StatusUnprocessableEntity, "To delete the account, type the confirmation phrase exactly.", "confirmation_required"},
	{auth.ErrExportPending, http.StatusConflict, "Your data is still being prepared; you can delete the account once it's ready.", "export_pending"},
	{auth.ErrGiveToNotMember, http.StatusUnprocessableEntity, "Expenses can only be given to another member of your household.", "owner_not_member"},
	{dataexport.ErrNotFound, http.StatusNotFound, "The data export was not found.", ""},
	{dataexport.ErrNotReady, http.StatusConflict, "The data export isn't ready, or has expired.", "export_not_ready"},
	{dataexport.ErrTooSoon, http.StatusTooManyRequests, "You can ask for a copy of your data once a day.", "export_too_soon"},
	{users.ErrSameCurrency, http.StatusUnprocessableEntity, "The secondary currency must differ from the display currency.", "same_currency"},
	{users.ErrInvalidPhoto, http.StatusUnprocessableEntity, "The photo must be a JPEG, PNG, WebP or HEIF (HEIC) image.", "invalid_photo"},
	{users.ErrPhotoTooLarge, http.StatusRequestEntityTooLarge, "The photo must be at most 15 MiB and 40 megapixels.", "photo_too_large"},
	{receipts.ErrInvalidQR, http.StatusUnprocessableEntity, "The link is not a valid fiscal receipt.", "invalid_receipt_link"},
	{receipts.ErrNotAPurchase, http.StatusUnprocessableEntity, "This receipt records no purchase (a training, pro forma or copy receipt).", "not_a_purchase"},

	{notifications.ErrNotFound, http.StatusNotFound, "The notification was not found.", ""},
	{monthlyreports.ErrNotFound, http.StatusNotFound, "The report was not found.", ""},
	{notifications.ErrSubscription, http.StatusUnprocessableEntity, "The push subscription is not valid or not from a known push service.", "invalid_subscription"},
	{notifications.ErrPushDisabled, http.StatusConflict, "Push notifications are not set up on this server.", "push_disabled"},

	{budgets.ErrNotFound, http.StatusNotFound, "The household has no budget.", "no_budget"},
	{budgets.ErrInvalidShares, http.StatusUnprocessableEntity, "The budget's split must give each of the household's category groups a share, adding up to 10000.", "invalid_budget_shares"},

	{receipts.ErrPortalUnavailable, http.StatusServiceUnavailable, "The Tax Administration portal is unavailable; try again later.", "portal_unavailable"},
	{receipts.ErrNotFound, http.StatusNotFound, "The expense was not found.", ""},
	{receipts.ErrNotAReceipt, http.StatusUnprocessableEntity, "The expense was entered by hand; it has no fiscal receipt.", "not_a_receipt"},
	{receipts.ErrReceiptNotFound, http.StatusNotFound, "The Tax Administration portal doesn't have this receipt yet.", "receipt_not_on_portal"},
	{receipts.ErrNoJournal, http.StatusNotFound, "The Tax Administration portal has no text for this receipt.", "no_journal"},
	{receipts.ErrInvalidReceipt, http.StatusBadGateway, "The Tax Administration portal's copy of this receipt can't be used.", "invalid_portal_receipt"},
}

// Map converts err to a sienna HTTP error. nil, errors that already are
// HTTP errors, and unknown errors (sienna answers 500) pass through.
func Map(err error) error {
	if err == nil {
		return nil
	}

	if _, ok := errors.AsType[*sienna.HTTPError](err); ok {
		return err
	}

	for _, r := range rules {
		if errors.Is(err, r.err) {
			he := sienna.Wrap(err, r.status, r.message)
			if r.code != "" {
				he = he.WithCode(r.code)
			}

			return he
		}
	}

	return err
}
