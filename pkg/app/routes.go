// Package app wires middleware and routes.
package app

import (
	"net/http"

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
			ContentSecurityPolicy: "default-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'",
		}),
		csrf,
		bodyLimit,
		auth.Identify(c.SessionAuthenticator()),
	)

	r.Health("/healthz", sienna.HealthCheck{Name: "database", Check: dbCheck(c)})

	r.Get("/.well-known/jwks.json", c.JWKSHandler())
	r.Mount("/swagger", apidocs.Handler(c.APIDocs()))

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

	r.Route("/api/v1", func(api *sienna.Router) {
		api.API()
		api.Get("/me", c.MeHandler(), auth.Require())
		api.Get("/settings", c.SettingsHandler(), auth.Require())
		api.Put("/settings", c.PutSettingsHandler(), auth.Require())
		api.Get("/stats", c.StatsHandler(), auth.Require())
		api.Get("/exchange-rates", c.ExchangeRatesHandler(), auth.Require())
		api.Get("/profile", c.ProfileHandler(), auth.Require())
		api.Put("/profile", c.PutProfileHandler(), auth.Require())
		api.Put("/profile/photo", c.PutPhotoHandler(), auth.Require(), limited)
		api.Delete("/profile/photo", c.DeletePhotoHandler(), auth.Require())
		api.Get("/users/{id}/photo", c.UserPhotoHandler(), auth.Require())
		api.Get("/invites", c.InvitesHandler(), auth.Require())
		api.Post("/invites", c.CreateRegistrationInviteHandler(), auth.Require(), limited)
		api.Delete("/invites/{id}", c.RevokeInviteHandler(), auth.Require())
		api.Get("/auth/invites/{code}", c.InviterHandler(), limited)
		api.Get("/expenses", c.ListExpensesHandler(), auth.Require())
		api.Post("/expenses", c.CreateExpenseHandler(), auth.Require())
		api.Get("/expenses/{id}", c.GetExpenseHandler(), auth.Require())
		api.Put("/expenses/{id}", c.UpdateExpenseHandler(), auth.Require())
		api.Delete("/expenses/{id}", c.DeleteExpenseHandler(), auth.Require())
		api.Put("/expenses/{id}/group", c.SetExpenseGroupHandler(), auth.Require())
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
		api.Put("/items/{id}/category", c.SetItemCategoryHandler(), auth.Require())
		api.Post("/receipts", c.ImportReceiptHandler(), auth.Require())

		api.Get("/household", c.HouseholdHandler(), auth.Require())
		api.Put("/household", c.PutHouseholdHandler(), auth.Require())
		api.Post("/household/invites", c.CreateInviteHandler(), auth.Require())
		api.Post("/household/join", c.JoinHouseholdHandler(), auth.Require(), limited)
		api.Post("/household/leave", c.LeaveHouseholdHandler(), auth.Require())
		api.Delete("/household/members/{user_id}", c.RemoveMemberHandler(), auth.Require())

		api.Post("/auth/register", c.RegisterHandler(), limited)
		api.Post("/auth/login", c.LoginHandler(), limited)
		api.Post("/auth/login/totp", c.LoginTOTPHandler(), limited)
		api.Post("/auth/refresh", c.RefreshHandler(), limited)
		api.Post("/auth/logout", c.LogoutHandler(), auth.Require())
		api.Get("/auth/sessions", c.SessionsHandler(), auth.Require())
		api.Delete("/auth/sessions", c.RevokeOtherSessionsHandler(), auth.Require())
		api.Delete("/auth/sessions/{id}", c.RevokeSessionHandler(), auth.Require())
		api.Post("/auth/password", c.ChangePasswordHandler(), auth.Require(), limited)
		api.Post("/auth/totp/setup", c.StartTOTPHandler(), auth.Require())
		api.Post("/auth/totp/confirm", c.ConfirmTOTPHandler(), auth.Require(), limited)
		api.Post("/auth/totp/disable", c.DisableTOTPHandler(), auth.Require(), limited)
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
