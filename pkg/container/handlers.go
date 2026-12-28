package container

import (
	"sitnis/pkg/handlers/budgets"

	"github.com/dusnm/sienna"

	"sitnis/pkg/handlers/auth"
	"sitnis/pkg/handlers/categories"
	"sitnis/pkg/handlers/dataexports"
	"sitnis/pkg/handlers/expenses"
	"sitnis/pkg/handlers/households"
	"sitnis/pkg/handlers/invites"
	"sitnis/pkg/handlers/notifications"
	"sitnis/pkg/handlers/privacy"
	"sitnis/pkg/handlers/profile"
	"sitnis/pkg/handlers/receipts"
	"sitnis/pkg/handlers/settings"
	shoplogoshandler "sitnis/pkg/handlers/shoplogos"
	"sitnis/pkg/handlers/stats"
	"sitnis/pkg/handlers/subscriptions"
)

// Handlers are cheap closures, built when routes are registered.

// CreateExpenseHandler handles POST /api/v1/expenses.
func (c *Container) CreateExpenseHandler() sienna.HandlerFunc {
	return expenses.Create(c.ExpensesService())
}

// ListExpensesHandler handles GET /api/v1/expenses.
func (c *Container) ListExpensesHandler() sienna.HandlerFunc {
	return expenses.List(c.ExpensesService())
}

// GetExpenseHandler handles GET /api/v1/expenses/{id}.
func (c *Container) GetExpenseHandler() sienna.HandlerFunc {
	return expenses.Get(c.ExpensesService())
}

// UpdateExpenseHandler handles PUT /api/v1/expenses/{id}.
func (c *Container) UpdateExpenseHandler() sienna.HandlerFunc {
	return expenses.Update(c.ExpensesService())
}

// DeleteExpenseHandler handles DELETE /api/v1/expenses/{id}.
func (c *Container) DeleteExpenseHandler() sienna.HandlerFunc {
	return expenses.Delete(c.ExpensesService())
}

// ExportItemsHandler handles GET /api/v1/items/export.
func (c *Container) ExportItemsHandler() sienna.HandlerFunc {
	return expenses.ExportItems(c.ItemExportService())
}

// ListItemsHandler handles GET /api/v1/items.
func (c *Container) ListItemsHandler() sienna.HandlerFunc {
	return expenses.ListItems(c.ExpensesService())
}

// SearchHandler handles GET /api/v1/search.
func (c *Container) SearchHandler() sienna.HandlerFunc {
	return expenses.Search(c.ExpensesService())
}

// ItemPricesHandler handles GET /api/v1/items/{id}/prices.
func (c *Container) ItemPricesHandler() sienna.HandlerFunc {
	return expenses.ItemPrices(c.ExpensesService())
}

// GetItemHandler handles GET /api/v1/items/{id}.
func (c *Container) GetItemHandler() sienna.HandlerFunc {
	return expenses.GetItem(c.ExpensesService())
}

// SetExpenseGroupHandler handles PUT /api/v1/expenses/{id}/group.
func (c *Container) SetExpenseGroupHandler() sienna.HandlerFunc {
	return expenses.SetGroup(c.ExpensesService())
}

// SetExpenseOwnerHandler handles PUT /api/v1/expenses/{id}/owner.
func (c *Container) SetExpenseOwnerHandler() sienna.HandlerFunc {
	return expenses.SetOwner(c.ExpensesService())
}

// SetExpenseSplitHandler handles PUT /api/v1/expenses/{id}/split.
func (c *Container) SetExpenseSplitHandler() sienna.HandlerFunc {
	return expenses.SetSplit(c.ExpensesService())
}

// DeleteExpenseSplitHandler handles DELETE /api/v1/expenses/{id}/split.
func (c *Container) DeleteExpenseSplitHandler() sienna.HandlerFunc {
	return expenses.DeleteSplit(c.ExpensesService())
}

// SetExpenseOutsideHandler handles PUT /api/v1/expenses/{id}/outside.
func (c *Container) SetExpenseOutsideHandler() sienna.HandlerFunc {
	return expenses.SetOutside(c.ExpensesService())
}

// DeleteExpenseOutsideHandler handles DELETE /api/v1/expenses/{id}/outside.
func (c *Container) DeleteExpenseOutsideHandler() sienna.HandlerFunc {
	return expenses.DeleteOutside(c.ExpensesService())
}

// SetExpenseBookmarkHandler handles PUT /api/v1/expenses/{id}/bookmark.
func (c *Container) SetExpenseBookmarkHandler() sienna.HandlerFunc {
	return expenses.SetBookmark(c.ExpensesService())
}

// DeleteExpenseBookmarkHandler handles DELETE /api/v1/expenses/{id}/bookmark.
func (c *Container) DeleteExpenseBookmarkHandler() sienna.HandlerFunc {
	return expenses.DeleteBookmark(c.ExpensesService())
}

// SetExpensePlanHandler handles PUT /api/v1/expenses/{id}/plan.
func (c *Container) SetExpensePlanHandler() sienna.HandlerFunc {
	return expenses.SetPlan(c.ExpensesService())
}

// DeleteExpensePlanHandler handles DELETE /api/v1/expenses/{id}/plan.
func (c *Container) DeleteExpensePlanHandler() sienna.HandlerFunc {
	return expenses.DeletePlan(c.ExpensesService())
}

// SetExpenseInstallmentHandler handles PATCH
// /api/v1/expenses/{id}/plan/installments/{n}.
func (c *Container) SetExpenseInstallmentHandler() sienna.HandlerFunc {
	return expenses.SetInstallment(c.ExpensesService())
}

// ObligationsHandler handles GET /api/v1/obligations.
func (c *Container) ObligationsHandler() sienna.HandlerFunc {
	return expenses.Obligations(c.CachedExpensesService(), c.SubscriptionsService())
}

// SubscriptionsHandler handles GET /api/v1/subscriptions.
func (c *Container) SubscriptionsHandler() sienna.HandlerFunc {
	return subscriptions.List(c.SubscriptionsService())
}

// SubscriptionHandler handles GET /api/v1/subscriptions/{id}.
func (c *Container) SubscriptionHandler() sienna.HandlerFunc {
	return subscriptions.Get(c.SubscriptionsService())
}

// CreateSubscriptionHandler handles POST /api/v1/subscriptions.
func (c *Container) CreateSubscriptionHandler() sienna.HandlerFunc {
	return subscriptions.Create(c.SubscriptionsService())
}

// UpdateSubscriptionHandler handles PATCH /api/v1/subscriptions/{id}.
func (c *Container) UpdateSubscriptionHandler() sienna.HandlerFunc {
	return subscriptions.Update(c.SubscriptionsService())
}

// CancelSubscriptionHandler handles POST /api/v1/subscriptions/{id}/cancel.
func (c *Container) CancelSubscriptionHandler() sienna.HandlerFunc {
	return subscriptions.Cancel(c.SubscriptionsService())
}

// ResumeSubscriptionHandler handles POST /api/v1/subscriptions/{id}/resume.
func (c *Container) ResumeSubscriptionHandler() sienna.HandlerFunc {
	return subscriptions.Resume(c.SubscriptionsService())
}

// DeleteSubscriptionHandler handles DELETE /api/v1/subscriptions/{id}.
func (c *Container) DeleteSubscriptionHandler() sienna.HandlerFunc {
	return subscriptions.Delete(c.SubscriptionsService())
}

// ShopLogoHandler handles GET /api/v1/shop-logos/{id}.
func (c *Container) ShopLogoHandler() sienna.HandlerFunc {
	return shoplogoshandler.Logo(c.ShopLogos())
}

// SubscriptionIconHandler handles GET /api/v1/subscriptions/{id}/icon.
func (c *Container) SubscriptionIconHandler() sienna.HandlerFunc {
	return subscriptions.Icon(c.SubscriptionsService())
}

// SetItemCategoryHandler handles PUT /api/v1/items/{id}/category.
func (c *Container) SetItemCategoryHandler() sienna.HandlerFunc {
	return expenses.SetItemCategory(c.ExpensesService())
}

// BudgetHandler handles GET /api/v1/budget.
func (c *Container) BudgetHandler() sienna.HandlerFunc { return budgets.Get(c.BudgetsService()) }

// PutBudgetHandler handles PUT /api/v1/budget.
func (c *Container) PutBudgetHandler() sienna.HandlerFunc { return budgets.Put(c.BudgetsService()) }

// DeleteBudgetHandler handles DELETE /api/v1/budget.
func (c *Container) DeleteBudgetHandler() sienna.HandlerFunc {
	return budgets.Delete(c.BudgetsService())
}

// ReceiptJournalHandler handles GET /api/v1/expenses/{id}/journal.
func (c *Container) ReceiptJournalHandler() sienna.HandlerFunc {
	return receipts.Journal(c.ReceiptsService())
}

// ReceiptPDFHandler handles GET /api/v1/expenses/{id}/journal.pdf.
func (c *Container) ReceiptPDFHandler() sienna.HandlerFunc {
	return receipts.JournalPDF(c.ReceiptsService())
}

// ImportReceiptHandler handles POST /api/v1/receipts.
func (c *Container) ImportReceiptHandler() sienna.HandlerFunc {
	return receipts.Import(c.ReceiptsService())
}

// ProfileHandler handles GET /api/v1/profile.
func (c *Container) ProfileHandler() sienna.HandlerFunc { return profile.Get(c.UsersService()) }

// PutProfileHandler handles PUT /api/v1/profile.
func (c *Container) PutProfileHandler() sienna.HandlerFunc { return profile.Put(c.UsersService()) }

// PutPhotoHandler handles PUT /api/v1/profile/photo.
func (c *Container) PutPhotoHandler() sienna.HandlerFunc { return profile.PutPhoto(c.UsersService()) }

// DeletePhotoHandler handles DELETE /api/v1/profile/photo.
func (c *Container) DeletePhotoHandler() sienna.HandlerFunc {
	return profile.DeletePhoto(c.UsersService())
}

// UserPhotoHandler handles GET /api/v1/users/{id}/photo.
func (c *Container) UserPhotoHandler() sienna.HandlerFunc { return profile.Photo(c.UsersService()) }

// InvitesHandler handles GET /api/v1/invites.
func (c *Container) InvitesHandler() sienna.HandlerFunc { return invites.List(c.InvitesService()) }

// CreateRegistrationInviteHandler handles POST /api/v1/invites.
func (c *Container) CreateRegistrationInviteHandler() sienna.HandlerFunc {
	return invites.Create(c.InvitesService())
}

// RevokeInviteHandler handles DELETE /api/v1/invites/{id}.
func (c *Container) RevokeInviteHandler() sienna.HandlerFunc {
	return invites.Revoke(c.InvitesService())
}

// InviterHandler handles GET /api/v1/auth/invites/{code}.
func (c *Container) InviterHandler() sienna.HandlerFunc { return invites.Inviter(c.InvitesService()) }

// StatsHandler handles GET /api/v1/stats.
func (c *Container) StatsHandler() sienna.HandlerFunc { return stats.Get(c.CachedReportsService()) }

// ExchangeRatesHandler handles GET /api/v1/exchange-rates.
func (c *Container) ExchangeRatesHandler() sienna.HandlerFunc {
	return stats.ExchangeRates(c.RatesService())
}

// ExchangeRatesOnHandler handles GET /api/v1/exchange-rates/days.
func (c *Container) ExchangeRatesOnHandler() sienna.HandlerFunc {
	return stats.ExchangeRatesOn(c.RatesService())
}

// SettingsHandler handles GET /api/v1/settings.
func (c *Container) SettingsHandler() sienna.HandlerFunc {
	return settings.Get(c.UsersService())
}

// PutSettingsHandler handles PUT /api/v1/settings.
func (c *Container) PutSettingsHandler() sienna.HandlerFunc {
	return settings.Put(c.UsersService())
}

// MeHandler handles GET /api/v1/me.
func (c *Container) MeHandler() sienna.HandlerFunc {
	return auth.Me(c.AuthService())
}

// AuthOptionsHandler handles GET /api/v1/auth/options.
func (c *Container) AuthOptionsHandler() sienna.HandlerFunc {
	return auth.Options(c.AuthService())
}

// VerifyEmailHandler handles POST /api/v1/auth/email/verify.
func (c *Container) VerifyEmailHandler() sienna.HandlerFunc {
	return auth.VerifyEmail(c.AuthService())
}

// ResendVerificationHandler handles POST /api/v1/auth/email/resend.
func (c *Container) ResendVerificationHandler() sienna.HandlerFunc {
	return auth.ResendVerification(c.AuthService())
}

// ConfirmEmailHandler handles POST /api/v1/auth/email/confirm.
func (c *Container) ConfirmEmailHandler() sienna.HandlerFunc {
	return auth.ConfirmEmail(c.AuthService())
}

// ForgotPasswordHandler handles POST /api/v1/auth/password/forgot.
func (c *Container) ForgotPasswordHandler() sienna.HandlerFunc {
	return auth.ForgotPassword(c.AuthService())
}

// ResetPasswordHandler handles POST /api/v1/auth/password/reset.
func (c *Container) ResetPasswordHandler() sienna.HandlerFunc {
	return auth.ResetPassword(c.AuthService())
}

// ChangeEmailHandler handles PUT /api/v1/profile/email.
func (c *Container) ChangeEmailHandler() sienna.HandlerFunc {
	return profile.ChangeEmail(c.AuthService())
}

// RegisterHandler handles POST /api/v1/auth/register.
func (c *Container) RegisterHandler() sienna.HandlerFunc {
	return auth.Register(c.AuthService())
}

// LoginHandler handles POST /api/v1/auth/login.
func (c *Container) LoginHandler() sienna.HandlerFunc {
	return auth.Login(c.AuthService())
}

// LoginTOTPHandler handles POST /api/v1/auth/login/totp.
func (c *Container) LoginTOTPHandler() sienna.HandlerFunc {
	return auth.LoginTOTP(c.AuthService())
}

// RefreshHandler handles POST /api/v1/auth/refresh.
func (c *Container) RefreshHandler() sienna.HandlerFunc {
	return auth.Refresh(c.AuthService())
}

// LogoutHandler handles POST /api/v1/auth/logout.
func (c *Container) LogoutHandler() sienna.HandlerFunc {
	return auth.Logout(c.AuthService())
}

// SessionsHandler handles GET /api/v1/auth/sessions.
func (c *Container) SessionsHandler() sienna.HandlerFunc {
	return auth.Sessions(c.AuthService())
}

// RevokeSessionHandler handles DELETE /api/v1/auth/sessions/{id}.
func (c *Container) RevokeSessionHandler() sienna.HandlerFunc {
	return auth.RevokeSession(c.AuthService())
}

// RevokeOtherSessionsHandler handles DELETE /api/v1/auth/sessions.
func (c *Container) RevokeOtherSessionsHandler() sienna.HandlerFunc {
	return auth.RevokeOtherSessions(c.AuthService())
}

// ChangePasswordHandler handles POST /api/v1/auth/password.
func (c *Container) ChangePasswordHandler() sienna.HandlerFunc {
	return auth.ChangePassword(c.AuthService())
}

// StartTOTPHandler handles POST /api/v1/auth/totp/setup.
func (c *Container) StartTOTPHandler() sienna.HandlerFunc {
	return auth.StartTOTP(c.AuthService())
}

// ConfirmTOTPHandler handles POST /api/v1/auth/totp/confirm.
func (c *Container) ConfirmTOTPHandler() sienna.HandlerFunc {
	return auth.ConfirmTOTP(c.AuthService())
}

// DisableTOTPHandler handles POST /api/v1/auth/totp/disable.
func (c *Container) DisableTOTPHandler() sienna.HandlerFunc {
	return auth.DisableTOTP(c.AuthService())
}

// DeleteAccountHandler handles POST /api/v1/me/delete.
func (c *Container) DeleteAccountHandler() sienna.HandlerFunc {
	return auth.DeleteAccount(c.AuthService())
}

// RequestDataExportHandler handles POST /api/v1/me/exports.
func (c *Container) RequestDataExportHandler() sienna.HandlerFunc {
	return dataexports.Request(c.DataExportService())
}

// DataExportsHandler handles GET /api/v1/me/exports.
func (c *Container) DataExportsHandler() sienna.HandlerFunc {
	return dataexports.List(c.DataExportService())
}

// DataExportZIPHandler handles GET /api/v1/me/exports/{id}/zip.
func (c *Container) DataExportZIPHandler() sienna.HandlerFunc {
	return dataexports.ZIP(c.DataExportService())
}

// PrivacyHandler handles GET /api/v1/privacy.
func (c *Container) PrivacyHandler() sienna.HandlerFunc {
	return privacy.Get(privacy.Operator(c.Config.Operator))
}

// JWKSHandler handles GET /.well-known/jwks.json.
func (c *Container) JWKSHandler() sienna.HandlerFunc {
	return auth.JWKS(c.Signer())
}

// HouseholdHandler handles GET /api/v1/household.
func (c *Container) HouseholdHandler() sienna.HandlerFunc {
	return households.Get(c.HouseholdsService())
}

// PutHouseholdHandler handles PUT /api/v1/household.
func (c *Container) PutHouseholdHandler() sienna.HandlerFunc {
	return households.Put(c.HouseholdsService())
}

// CreateInviteHandler handles POST /api/v1/household/invites.
func (c *Container) CreateInviteHandler() sienna.HandlerFunc {
	return households.CreateInvite(c.HouseholdsService())
}

// JoinHouseholdHandler handles POST /api/v1/household/join.
func (c *Container) JoinHouseholdHandler() sienna.HandlerFunc {
	return households.Join(c.HouseholdsService())
}

// LeaveHouseholdHandler handles POST /api/v1/household/leave.
func (c *Container) LeaveHouseholdHandler() sienna.HandlerFunc {
	return households.Leave(c.HouseholdsService())
}

// RemoveMemberHandler handles DELETE /api/v1/household/members/{user_id}.
func (c *Container) RemoveMemberHandler() sienna.HandlerFunc {
	return households.RemoveMember(c.HouseholdsService())
}

// CategoriesHandler handles GET /api/v1/categories.
func (c *Container) CategoriesHandler() sienna.HandlerFunc {
	return categories.List(c.CachedCategoriesService())
}

// CreateCategoryHandler handles POST /api/v1/categories.
func (c *Container) CreateCategoryHandler() sienna.HandlerFunc {
	return categories.Create(c.CachedCategoriesService())
}

// UpdateCategoryHandler handles PUT /api/v1/categories/{id}.
func (c *Container) UpdateCategoryHandler() sienna.HandlerFunc {
	return categories.Update(c.CachedCategoriesService())
}

// CategoryGroupsHandler handles GET /api/v1/category-groups.
func (c *Container) CategoryGroupsHandler() sienna.HandlerFunc {
	return categories.Groups(c.CachedCategoriesService())
}

// CreateCategoryGroupHandler handles POST /api/v1/category-groups.
func (c *Container) CreateCategoryGroupHandler() sienna.HandlerFunc {
	return categories.CreateGroup(c.CachedCategoriesService())
}

// RenameCategoryGroupHandler handles PUT /api/v1/category-groups/{id}.
func (c *Container) RenameCategoryGroupHandler() sienna.HandlerFunc {
	return categories.RenameGroup(c.CachedCategoriesService())
}

// DeleteCategoryGroupHandler handles DELETE /api/v1/category-groups/{id}.
func (c *Container) DeleteCategoryGroupHandler() sienna.HandlerFunc {
	return categories.DeleteGroup(c.CachedCategoriesService())
}

// DeleteCategoryHandler handles DELETE /api/v1/categories/{id}.
func (c *Container) DeleteCategoryHandler() sienna.HandlerFunc {
	return categories.Delete(c.CachedCategoriesService())
}

// NotificationsHandler handles GET /api/v1/notifications.
func (c *Container) NotificationsHandler() sienna.HandlerFunc {
	return notifications.List(c.NotificationsService())
}

// UnreadNotificationsHandler handles GET /api/v1/notifications/unread.
func (c *Container) UnreadNotificationsHandler() sienna.HandlerFunc {
	return notifications.Unread(c.NotificationsService())
}

// MarkNotificationReadHandler handles POST /api/v1/notifications/{id}/read.
func (c *Container) MarkNotificationReadHandler() sienna.HandlerFunc {
	return notifications.MarkRead(c.NotificationsService())
}

// DismissNotificationHandler handles DELETE /api/v1/notifications/{id}.
func (c *Container) DismissNotificationHandler() sienna.HandlerFunc {
	return notifications.Dismiss(c.NotificationsService())
}

// MarkNotificationsReadHandler handles POST /api/v1/notifications/read.
func (c *Container) MarkNotificationsReadHandler() sienna.HandlerFunc {
	return notifications.MarkAllRead(c.NotificationsService())
}

// MonthlyReportsHandler handles GET /api/v1/monthly-reports.
func (c *Container) MonthlyReportsHandler() sienna.HandlerFunc {
	return notifications.ListReports(c.MonthlyReportsService())
}

// MonthlyReportPDFHandler handles GET /api/v1/monthly-reports/{id}/pdf.
func (c *Container) MonthlyReportPDFHandler() sienna.HandlerFunc {
	return notifications.ReportPDF(c.MonthlyReportsService())
}

// PushHandler handles GET /api/v1/push.
func (c *Container) PushHandler() sienna.HandlerFunc {
	return notifications.Push(c.NotificationsService())
}

// SubscribePushHandler handles PUT /api/v1/push/subscription.
func (c *Container) SubscribePushHandler() sienna.HandlerFunc {
	return notifications.Subscribe(c.NotificationsService())
}

// UnsubscribePushHandler handles DELETE /api/v1/push/subscription.
func (c *Container) UnsubscribePushHandler() sienna.HandlerFunc {
	return notifications.Unsubscribe(c.NotificationsService())
}
