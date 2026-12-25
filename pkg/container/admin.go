package container

import (
	"github.com/dusnm/sienna"

	adminhandlers "sitnis/pkg/handlers/admin"
	adminrepo "sitnis/pkg/repositories/admin"
	adminsvc "sitnis/pkg/services/admin"
	"sitnis/pkg/services/auth"
)

// The admin page (/api/v1/admin/...): administrators only.

// AdminRepository reads what administrators see: accounts and counts,
// never a household's data.
func (c *Container) AdminRepository() *adminrepo.Repository {
	c.adminOnce.repo.Do(func() { c.adminRepo = adminrepo.New(c.dbtx()) })

	return c.adminRepo
}

// AdminService is the admin page.
func (c *Container) AdminService() *adminsvc.Service {
	c.adminOnce.svc.Do(func() {
		cfg := c.Config
		logDir := c.LogDir()
		c.adminSvc = adminsvc.New(adminsvc.Deps{
			Store: c.AdminRepository(),
			Jobs:  c.Jobs(),
			Cache: c.CacheGenerations(),
			Features: adminsvc.Features{
				Email: cfg.SMTP.Enabled(), Push: cfg.VAPID.Enabled(), PriceRefresh: cfg.PriceRefresh,
				MonthlyReports: cfg.MonthlyReports, Cache: cfg.Cache.Entries > 0 && cfg.Cache.TTL > 0,
				LogFile: logDir != "",
			},
			LogDir:       logDir,
			AuditDir:     c.AuditDir(),
			BackupReport: cfg.BackupReport,
			Version:      c.res.Version,
			Started:      c.started,
		})
	})

	return c.adminSvc
}

func (c *Container) adminHandlers() adminhandlers.Handlers {
	return adminhandlers.Handlers{
		Svc: c.AdminService(), SessionLifetime: auth.SessionLifetime,
		EmailOn: c.Config.SMTP.Enabled(), PushOn: c.Config.VAPID.Enabled(),
	}
}

// AdminMemoryHandler handles GET /api/v1/admin/memory.
func (c *Container) AdminMemoryHandler() sienna.HandlerFunc { return c.adminHandlers().Memory() }

// AdminOverviewHandler handles GET /api/v1/admin/overview.
func (c *Container) AdminOverviewHandler() sienna.HandlerFunc { return c.adminHandlers().Overview() }

// AdminUsersHandler handles GET /api/v1/admin/users.
func (c *Container) AdminUsersHandler() sienna.HandlerFunc { return c.adminHandlers().Users() }

// AdminHouseholdsHandler handles GET /api/v1/admin/households.
func (c *Container) AdminHouseholdsHandler() sienna.HandlerFunc {
	return c.adminHandlers().Households()
}

// AdminSignOutHandler handles POST /api/v1/admin/users/{id}/sign-out.
func (c *Container) AdminSignOutHandler() sienna.HandlerFunc { return c.adminHandlers().SignOut() }

// AdminInvitesHandler handles GET /api/v1/admin/invites.
func (c *Container) AdminInvitesHandler() sienna.HandlerFunc { return c.adminHandlers().Invites() }

// AdminMailHandler handles GET /api/v1/admin/email.
func (c *Container) AdminMailHandler() sienna.HandlerFunc { return c.adminHandlers().Mail() }

// AdminRetryMailHandler handles POST /api/v1/admin/email/{id}/retry.
func (c *Container) AdminRetryMailHandler() sienna.HandlerFunc { return c.adminHandlers().RetryMail() }

// AdminRetryAllMailHandler handles POST /api/v1/admin/email/retry.
func (c *Container) AdminRetryAllMailHandler() sienna.HandlerFunc {
	return c.adminHandlers().RetryAllMail()
}

// AdminPushHandler handles GET /api/v1/admin/push.
func (c *Container) AdminPushHandler() sienna.HandlerFunc { return c.adminHandlers().Push() }

// AdminJobsHandler handles GET /api/v1/admin/jobs.
func (c *Container) AdminJobsHandler() sienna.HandlerFunc { return c.adminHandlers().Jobs() }

// AdminRunJobHandler handles POST /api/v1/admin/jobs/{name}/run.
func (c *Container) AdminRunJobHandler() sienna.HandlerFunc { return c.adminHandlers().RunJob() }

// AdminAuditHandler handles GET /api/v1/admin/audit.
func (c *Container) AdminAuditHandler() sienna.HandlerFunc { return c.adminHandlers().Audit() }

// AdminBackupsHandler handles GET /api/v1/admin/backups.
func (c *Container) AdminBackupsHandler() sienna.HandlerFunc { return c.adminHandlers().Backups() }

// AdminLogsHandler handles GET /api/v1/admin/logs.
func (c *Container) AdminLogsHandler() sienna.HandlerFunc { return c.adminHandlers().Logs() }
