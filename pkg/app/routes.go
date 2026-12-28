// Package app wires middleware and routes.
package app

import (
	"net/http"
	"strings"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/audit"
	"github.com/dusnm/sienna/auth"
	"github.com/dusnm/sienna/middleware"

	"sitnis/pkg/container"
	"sitnis/pkg/handlers/apidocs"
	"sitnis/pkg/ratelimit"
	"sitnis/pkg/ui"
)

// Handlers are built by container getters (pkg/container/handlers.go).
// Routes added by `sienna new` at the markers below call the handler
// package directly; add a getter and use it instead.

// New builds the application router.
func New(c *container.Container) (*sienna.Router, error) {
	// Rejects cross-origin, state-changing browser requests except from
	// APP_TRUSTED_ORIGINS. Non-browser clients (the mobile apps, curl)
	// send no Origin or Sec-Fetch-Site and are not affected.
	csrf, err := middleware.CSRF(c.Config.TrustedOrigins...)
	if err != nil {
		return nil, err
	}

	r := sienna.New(
		sienna.WithLogger(c.Logger()),
	)

	r.Use(
		middleware.Recover(),
		middleware.RequestID(c.Config.RequestIDHeader),
		audit.Middleware(audit.NewSlogSink(c.AuditLogger())),
		middleware.RealIP(c.Config.TrustedProxies...),
		middleware.AccessLog(nil),
		middleware.SecureHeaders(middleware.SecureHeadersConfig{
			// connect-src also lets the Sitniš desktop app (Tauri) reach
			// its commands; see pkg/ui.
			ContentSecurityPolicy: "default-src 'self'; connect-src 'self' ipc: http://ipc.localhost; frame-ancestors 'none'; base-uri 'self'; form-action 'self'",
		}),
		exceptUnsubscribe(csrf),
		bodyLimit,
		auth.Identify(c.SessionAuthenticator()),
	)

	r.Health("/healthz", sienna.HealthCheck{Name: "database", Check: dbCheck(c)})

	r.Get("/.well-known/jwks.json", c.JWKSHandler())
	// The API docs (Swagger UI) only in development; elsewhere a plain
	// 404, never the app's page. docs/api/swagger.yaml is the reference.
	if c.Config.Dev {
		r.Mount("/swagger", apidocs.Handler(c.APIDocs()))
	} else {
		r.Get("/swagger", func(http.ResponseWriter, *http.Request) error { return sienna.ErrNotFound })
		r.Mount("/swagger", http.NotFoundHandler())
	}

	// The web UI on /: in development proxied to Vite for hot reload, or
	// the built files (APP_UI_DIR; the Docker image carries them).
	uiDir := c.Config.UIDir
	if uiDir == "" && c.Config.Dev {
		uiDir = "ui/build"
	}

	switch {
	case c.Config.Dev && c.Config.UIDevURL != nil:
		r.Mount("/", ui.Proxy(c.Config.UIDevURL))
	case uiDir != "":
		r.Mount("/", ui.Files(uiDir))
	}

	limited := ratelimit.PerIP(c.AuthLimiter())

	// The links in every email (no sign-in: the token is the authority).
	// Server-rendered pages, not part of the web UI.
	r.Get("/email/unsubscribe/{token}", c.UnsubscribePageHandler(), limited)
	r.Post("/email/unsubscribe/{token}", c.UnsubscribeHandler(), limited)
	r.Post("/email/resubscribe/{token}", c.ResubscribeHandler(), limited)

	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		// While the server sends email, users must confirm their address
		// before anything else.
		api.Use(Gate(c.Config.SMTP.Enabled()))
		// Writes make the cached reads of the household stale.
		api.Use(BumpCache(c.CacheGenerations()))
		api.Get("/me", c.MeHandler(), auth.Require())
		api.Post("/me/delete", c.DeleteAccountHandler(), auth.Require(), audit.Action("account.delete"), limited)
		api.Post("/me/exports", c.RequestDataExportHandler(), auth.Require(), audit.Action("account.export"))
		api.Get("/me/exports", c.DataExportsHandler(), auth.Require())
		api.Get("/me/exports/{id}/zip", c.DataExportZIPHandler(), auth.Require())
		api.Get("/privacy", c.PrivacyHandler())
		api.Get("/settings", c.SettingsHandler(), auth.Require())
		api.Put("/settings", c.PutSettingsHandler(), auth.Require())
		api.Get("/stats", c.StatsHandler(), auth.Require())
		api.Get("/exchange-rates", c.ExchangeRatesHandler(), auth.Require())
		api.Get("/exchange-rates/days", c.ExchangeRatesOnHandler(), auth.Require())
		api.Get("/profile", c.ProfileHandler(), auth.Require())
		api.Put("/profile", c.PutProfileHandler(), auth.Require())
		api.Put("/profile/photo", c.PutPhotoHandler(), auth.Require(), limited)
		api.Delete("/profile/photo", c.DeletePhotoHandler(), auth.Require())
		api.Get("/users/{id}/photo", c.UserPhotoHandler(), auth.Require())
		api.Get("/invites", c.InvitesHandler(), auth.Require())
		api.Post("/invites", c.CreateRegistrationInviteHandler(), auth.Require(), audit.Action("invites.create"), limited)
		api.Delete("/invites/{id}", c.RevokeInviteHandler(), auth.Require(), audit.Action("invites.revoke"))
		api.Get("/auth/invites/{code}", c.InviterHandler(), limited)
		api.Put("/profile/email", c.ChangeEmailHandler(), auth.Require(), audit.Action("account.email_change"), limited)
		api.Get("/auth/options", c.AuthOptionsHandler(), limited)
		api.Post("/auth/email/verify", c.VerifyEmailHandler(), audit.Action("auth.email_verify"), limited)
		api.Post("/auth/email/resend", c.ResendVerificationHandler(), auth.Require(), limited)
		api.Post("/auth/email/confirm", c.ConfirmEmailHandler(), audit.Action("account.email_confirm"), limited)
		api.Post("/auth/password/forgot", c.ForgotPasswordHandler(), audit.Action("auth.password_forgot"), limited)
		api.Post("/auth/password/reset", c.ResetPasswordHandler(), audit.Action("auth.password_reset"), limited)
		api.Get("/expenses", c.ListExpensesHandler(), auth.Require())
		api.Post("/expenses", c.CreateExpenseHandler(), auth.Require())
		api.Get("/expenses/{id}", c.GetExpenseHandler(), auth.Require())
		api.Put("/expenses/{id}", c.UpdateExpenseHandler(), auth.Require())
		api.Delete("/expenses/{id}", c.DeleteExpenseHandler(), auth.Require())
		api.Get("/budget", c.BudgetHandler(), auth.Require())
		api.Put("/budget", c.PutBudgetHandler(), auth.Require())
		api.Delete("/budget", c.DeleteBudgetHandler(), auth.Require())
		api.Get("/expenses/{id}/journal", c.ReceiptJournalHandler(), auth.Require())
		api.Get("/expenses/{id}/journal.pdf", c.ReceiptPDFHandler(), auth.Require())
		api.Put("/expenses/{id}/group", c.SetExpenseGroupHandler(), auth.Require())
		api.Put("/expenses/{id}/owner", c.SetExpenseOwnerHandler(), auth.Require())
		api.Put("/expenses/{id}/split", c.SetExpenseSplitHandler(), auth.Require())
		api.Delete("/expenses/{id}/split", c.DeleteExpenseSplitHandler(), auth.Require())
		api.Put("/expenses/{id}/outside", c.SetExpenseOutsideHandler(), auth.Require())
		api.Delete("/expenses/{id}/outside", c.DeleteExpenseOutsideHandler(), auth.Require())
		api.Put("/expenses/{id}/bookmark", c.SetExpenseBookmarkHandler(), auth.Require())
		api.Delete("/expenses/{id}/bookmark", c.DeleteExpenseBookmarkHandler(), auth.Require())
		api.Put("/expenses/{id}/plan", c.SetExpensePlanHandler(), auth.Require())
		api.Delete("/expenses/{id}/plan", c.DeleteExpensePlanHandler(), auth.Require())
		api.Patch("/expenses/{id}/plan/installments/{n}", c.SetExpenseInstallmentHandler(), auth.Require())
		api.Get("/obligations", c.ObligationsHandler(), auth.Require())
		api.Get("/subscriptions", c.SubscriptionsHandler(), auth.Require())
		api.Post("/subscriptions", c.CreateSubscriptionHandler(), auth.Require())
		api.Get("/subscriptions/{id}", c.SubscriptionHandler(), auth.Require())
		api.Patch("/subscriptions/{id}", c.UpdateSubscriptionHandler(), auth.Require())
		api.Delete("/subscriptions/{id}", c.DeleteSubscriptionHandler(), auth.Require())
		api.Post("/subscriptions/{id}/cancel", c.CancelSubscriptionHandler(), auth.Require())
		api.Post("/subscriptions/{id}/resume", c.ResumeSubscriptionHandler(), auth.Require())
		api.Get("/subscriptions/{id}/icon", c.SubscriptionIconHandler(), auth.Require())
		api.Get("/shop-logos/{id}", c.ShopLogoHandler(), auth.Require())
		api.Get("/categories", c.CategoriesHandler(), auth.Require())
		api.Post("/categories", c.CreateCategoryHandler(), auth.Require())
		api.Put("/categories/{id}", c.UpdateCategoryHandler(), auth.Require())
		api.Delete("/categories/{id}", c.DeleteCategoryHandler(), auth.Require())
		api.Get("/category-groups", c.CategoryGroupsHandler(), auth.Require())
		api.Post("/category-groups", c.CreateCategoryGroupHandler(), auth.Require())
		api.Put("/category-groups/{id}", c.RenameCategoryGroupHandler(), auth.Require())
		api.Delete("/category-groups/{id}", c.DeleteCategoryGroupHandler(), auth.Require())
		api.Get("/items", c.ListItemsHandler(), auth.Require())
		api.Get("/items/export", c.ExportItemsHandler(), auth.Require(), audit.Action("items.export"))
		api.Get("/items/{id}", c.GetItemHandler(), auth.Require())
		api.Get("/items/{id}/prices", c.ItemPricesHandler(), auth.Require())
		api.Put("/items/{id}/category", c.SetItemCategoryHandler(), auth.Require())
		api.Get("/search", c.SearchHandler(), auth.Require())
		api.Post("/receipts", c.ImportReceiptHandler(), auth.Require())

		api.Get("/household", c.HouseholdHandler(), auth.Require())
		api.Put("/household", c.PutHouseholdHandler(), auth.Require())
		api.Post("/household/invites", c.CreateInviteHandler(), auth.Require(), audit.Action("household.invite"))
		api.Post("/household/join", c.JoinHouseholdHandler(), auth.Require(), audit.Action("household.join"), limited)
		api.Post("/household/leave", c.LeaveHouseholdHandler(), auth.Require(), audit.Action("household.leave"))
		api.Delete("/household/members/{user_id}", c.RemoveMemberHandler(), auth.Require(), audit.Action("household.remove_member"))

		api.Post("/auth/register", c.RegisterHandler(), audit.Action("auth.register"), limited)
		api.Post("/auth/login", c.LoginHandler(), audit.Action("auth.login"), limited)
		api.Post("/auth/login/totp", c.LoginTOTPHandler(), audit.Action("auth.login_totp"), limited)
		api.Post("/auth/refresh", c.RefreshHandler(), limited)
		api.Post("/auth/logout", c.LogoutHandler(), auth.Require(), audit.Action("auth.logout"))
		api.Get("/auth/sessions", c.SessionsHandler(), auth.Require())
		api.Delete("/auth/sessions", c.RevokeOtherSessionsHandler(), auth.Require(), audit.Action("auth.sessions.revoke_others"))
		api.Delete("/auth/sessions/{id}", c.RevokeSessionHandler(), auth.Require(), audit.Action("auth.sessions.revoke"))
		api.Post("/auth/password", c.ChangePasswordHandler(), auth.Require(), audit.Action("auth.password_change"), limited)
		api.Post("/auth/totp/setup", c.StartTOTPHandler(), auth.Require(), audit.Action("auth.totp.setup"))
		api.Post("/auth/totp/confirm", c.ConfirmTOTPHandler(), auth.Require(), audit.Action("auth.totp.enable"), limited)
		api.Post("/auth/totp/disable", c.DisableTOTPHandler(), auth.Require(), audit.Action("auth.totp.disable"), limited)
		api.Get("/notifications", c.NotificationsHandler(), auth.Require())
		api.Get("/notifications/unread", c.UnreadNotificationsHandler(), auth.Require())
		api.Post("/notifications/read", c.MarkNotificationsReadHandler(), auth.Require())
		api.Post("/notifications/{id}/read", c.MarkNotificationReadHandler(), auth.Require())
		api.Delete("/notifications/{id}", c.DismissNotificationHandler(), auth.Require())
		api.Get("/monthly-reports", c.MonthlyReportsHandler(), auth.Require())
		api.Get("/monthly-reports/{id}/pdf", c.MonthlyReportPDFHandler(), auth.Require())
		api.Get("/push", c.PushHandler(), auth.Require())
		api.Put("/push/subscription", c.SubscribePushHandler(), auth.Require())
		api.Delete("/push/subscription", c.UnsubscribePushHandler(), auth.Require())

		// The admin page: administrators only (users.is_admin, set with
		// `sitnis admin grant`). Every request is audited but the memory
		// poll.
		admin := func(action string) []sienna.Middleware {
			return []sienna.Middleware{auth.Require(), RequireAdmin(), audit.Action("admin." + action)}
		}
		api.Get("/admin/overview", c.AdminOverviewHandler(), admin("overview")...)
		api.Get("/admin/users", c.AdminUsersHandler(), admin("users")...)
		api.Post("/admin/users/{id}/sign-out", c.AdminSignOutHandler(), admin("users.sign_out")...)
		api.Get("/admin/households", c.AdminHouseholdsHandler(), admin("households")...)
		api.Get("/admin/invites", c.AdminInvitesHandler(), admin("invites")...)
		api.Get("/admin/email", c.AdminMailHandler(), admin("email")...)
		api.Post("/admin/email/retry", c.AdminRetryAllMailHandler(), admin("email.retry_all")...)
		api.Post("/admin/email/{id}/retry", c.AdminRetryMailHandler(), admin("email.retry")...)
		api.Get("/admin/push", c.AdminPushHandler(), admin("push")...)
		api.Get("/admin/jobs", c.AdminJobsHandler(), admin("jobs")...)
		api.Post("/admin/jobs/{name}/run", c.AdminRunJobHandler(), admin("jobs.run")...)
		api.Get("/admin/logs", c.AdminLogsHandler(), admin("logs")...)
		api.Get("/admin/backups", c.AdminBackupsHandler(), admin("backups")...)
		api.Get("/admin/audit", c.AdminAuditHandler(), admin("audit")...)
		// Polled every few seconds by the open page, so not audited: it
		// only reads the process's own memory figures.
		api.Get("/admin/memory", c.AdminMemoryHandler(), auth.Require(), RequireAdmin())
		// sienna:api-routes
	})

	// sienna:routes

	return r, nil
}

// MaxBody caps request bodies, which are small JSON documents.
const MaxBody = 1 << 20

// photoPath is the one upload larger than MaxBody: a profile photo, which
// its handler caps itself (users.MaxPhotoSize).
const photoPath = "/api/v1/profile/photo"

// bodyLimit applies MaxBody to every request but photo uploads.
func bodyLimit(next sienna.HandlerFunc) sienna.HandlerFunc {
	limited := middleware.BodyLimit(MaxBody)(next)

	return func(w http.ResponseWriter, r *http.Request) error {
		if r.Method == http.MethodPut && r.URL.Path == photoPath {
			return next(w, r)
		}

		return limited(w, r)
	}
}

// exceptUnsubscribe applies csrf to every request but the unsubscribe
// links' POSTs. Mail clients may send the one-click unsubscribe (RFC 8058)
// from a page on their own site, which cross-origin protection would
// refuse; the link's token is the only authority (no cookies), and the
// change is harmless and undone in one click.
func exceptUnsubscribe(csrf sienna.Middleware) sienna.Middleware {
	return func(next sienna.HandlerFunc) sienna.HandlerFunc {
		guarded := csrf(next)

		return func(w http.ResponseWriter, r *http.Request) error {
			if r.Method == http.MethodPost && unsubscribePath(r.URL.Path) {
				return next(w, r)
			}

			return guarded(w, r)
		}
	}
}

// unsubscribePath reports whether path is /email/unsubscribe/{token} or
// /email/resubscribe/{token}.
func unsubscribePath(path string) bool {
	for _, prefix := range []string{"/email/unsubscribe/", "/email/resubscribe/"} {
		if token, ok := strings.CutPrefix(path, prefix); ok {
			return token != "" && !strings.Contains(token, "/")
		}
	}

	return false
}
