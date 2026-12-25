package container

import (
	"time"

	"context"

	"sitnis/pkg/favicon"
	"sitnis/pkg/jobs"
	"sitnis/pkg/models"
	"sitnis/pkg/pricelists/fetch"
	"sitnis/pkg/rates/nbs"
	"sitnis/pkg/repositories"
	reportsrepo "sitnis/pkg/repositories/monthlyreports"
	noticesrepo "sitnis/pkg/repositories/notifications"
	"sitnis/pkg/repositories/pricedownloads"
	subsrepo "sitnis/pkg/repositories/subscriptions"
	"sitnis/pkg/services/auth"
	"sitnis/pkg/services/budgets"
	categorysvc "sitnis/pkg/services/categories"
	"sitnis/pkg/services/categorize"
	"sitnis/pkg/services/chequereminders"
	"sitnis/pkg/services/dataexport"
	"sitnis/pkg/services/expenses"
	"sitnis/pkg/services/households"
	"sitnis/pkg/services/httpclient"
	invitesvc "sitnis/pkg/services/invites"
	"sitnis/pkg/services/itemexport"
	"sitnis/pkg/services/monthlyreports"
	"sitnis/pkg/services/notifications"
	"sitnis/pkg/services/pricerefresh"
	ratesvc "sitnis/pkg/services/rates"
	"sitnis/pkg/services/receipts"
	"sitnis/pkg/services/reports"
	"sitnis/pkg/services/shoplogos"
	"sitnis/pkg/services/subscriptions"
	"sitnis/pkg/services/users"
	"sitnis/pkg/shops"
	"sitnis/pkg/storage"
	"sitnis/pkg/storage/local"
)

type serviceGetters struct {
	auth             lazy[*auth.Service]
	sessionPurger    lazy[*auth.SessionPurger]
	expenses         lazy[*expenses.Service]
	receipts         lazy[*receipts.Service]
	reports          lazy[*reports.Service]
	budgets          lazy[*budgets.Service]
	users            lazy[*users.Service]
	httpClient       lazy[*httpclient.Service]
	httpCachedClient lazy[*httpclient.Cached]
	receiptJobs      lazy[*receipts.Jobs]
	classifier       lazy[*categorize.Classifier]
	shopResolver     lazy[*shops.Resolver]
	households       lazy[*households.Service]
	categories       lazy[*categorysvc.Service]
	invites          lazy[*invitesvc.Service]
	files            lazy[storage.Storage]
	rates            lazy[*ratesvc.Service]
	itemExport       lazy[*itemexport.Service]
	ratesFetcher     lazy[*fetch.Fetcher]
	priceFetcher     lazy[*fetch.Fetcher]
	priceRefresher   lazy[*pricerefresh.Refresher]
	priceScheduler   lazy[*pricerefresh.Scheduler]
	notifications    lazy[*notifications.Service]
	monthlyReports   lazy[*monthlyreports.Service]
	dataExports      lazy[*dataexport.Service]
	reportScheduler  lazy[*monthlyreports.Scheduler]
	chequeReminders  lazy[*chequereminders.Service]
	chequeScheduler  lazy[*chequereminders.Scheduler]
	subscriptions    lazy[*subscriptions.Service]
	subCharger       lazy[*subscriptions.Charger]
	subScheduler     lazy[*subscriptions.Scheduler]
	subIcons         lazy[*subscriptions.Icons]
	shopLogos        lazy[*shoplogos.Logos]
}

// SubscriptionsService manages households' subscriptions.
func (c *Container) SubscriptionsService() *subscriptions.Service {
	return c.services.subscriptions.get(func() *subscriptions.Service {
		s := subscriptions.New(c.SubscriptionsRepository(), c.Files(), subscriptions.Belgrade(), c.Logger())
		s.Icons = c.SubscriptionIcons()

		return s
	})
}

// SubscriptionCharger makes subscriptions' due charges into expenses.
func (c *Container) SubscriptionCharger() *subscriptions.Charger {
	return c.services.subCharger.get(func() *subscriptions.Charger {
		return subscriptions.NewCharger(c.SubscriptionsRepository(), c.subscriptionsLocker(), subscriptions.Belgrade(), c.Logger())
	})
}

// SubscriptionScheduler charges the subscriptions daily; serve starts it
// and it stops when the container closes.
func (c *Container) SubscriptionScheduler() *subscriptions.Scheduler {
	return c.services.subScheduler.get(func() *subscriptions.Scheduler {
		charger := bumpingCharger{Runner: c.SubscriptionCharger(), bump: c.CacheGenerations()}
		tracked := jobs.Tracked[subscriptions.Summary]{Runner: charger, Jobs: c.Jobs(), Name: JobSubscriptions}
		s := subscriptions.NewScheduler(tracked, subscriptions.DefaultSchedule(), c.Logger())
		c.OnClose(s)

		return s
	})
}

// SubscriptionIcons fetches subscriptions' icons from their websites in
// the background; serve starts it and it stops when the container
// closes. Until it is started, pending icons just wait.
func (c *Container) SubscriptionIcons() *subscriptions.Icons {
	return c.services.subIcons.get(func() *subscriptions.Icons {
		w := subscriptions.NewIcons(c.SubscriptionsRepository(), c.Files(), favicon.New(favicon.DefaultConfig()), c.Logger())
		c.OnClose(w)

		return w
	})
}

// ShopLogos fetches the price list shops' logos in the background; serve
// starts it and it stops when the container closes.
func (c *Container) ShopLogos() *shoplogos.Logos {
	return c.services.shopLogos.get(func() *shoplogos.Logos {
		cfg := favicon.DefaultConfig()
		cfg.Timeout = 20 * time.Second
		l := shoplogos.New(c.ShopLogosRepository(), c.PriceFetcher(), favicon.New(cfg), c.Files(), c.Logger())
		c.OnClose(l)

		return l
	})
}

// subscriptionsLocker holds the charge job's lock, or fails when there is
// no database.
func (c *Container) subscriptionsLocker() subscriptions.Locker {
	pool, err := c.DB()
	if err != nil {
		return failingLocker{err: err}
	}

	return repositories.NewAdvisoryLock(pool, subsrepo.LockKey)
}

// NotificationsService is the users' inbox, and Web Push when VAPID keys
// are configured.
func (c *Container) NotificationsService() *notifications.Service {
	return c.services.notifications.get(func() *notifications.Service {
		v := c.Config.VAPID
		return notifications.New(c.NotificationsRepository(),
			notifications.VAPID{PublicKey: v.PublicKey, PrivateKey: v.PrivateKey, Subject: v.Subject}, nil, c.Logger())
	})
}

// MonthlyReportsService makes and serves the users' monthly PDF reports.
func (c *Container) MonthlyReportsService() *monthlyreports.Service {
	return c.services.monthlyReports.get(func() *monthlyreports.Service {
		loc, err := time.LoadLocation("Europe/Belgrade")
		if err != nil {
			loc = time.FixedZone("CET", 3600)
		}

		return monthlyreports.New(monthlyreports.Deps{
			Store:      c.MonthlyReportsRepository(),
			Reports:    c.ReportsService(),
			Expenses:   c.ExpensesRepository(),
			Plans:      c.StatsRepository(),
			Households: c.HouseholdsRepository(),
			Groups:     c.CategoriesRepository(),
			Rates:      c.RatesService(),
			Files:      c.Files(),
			Pusher:     c.NotificationsService(),
			Mailer:     c.EmailService(),
			Users:      c.UsersRepository(),
			Locker:     c.reportsLocker(),
			Location:   loc,
			Logger:     c.Logger(),
		})
	})
}

// MonthlyReportsScheduler makes the monthly reports on the 1st; serve
// starts it and it stops when the container closes.
func (c *Container) MonthlyReportsScheduler() *monthlyreports.Scheduler {
	return c.services.reportScheduler.get(func() *monthlyreports.Scheduler {
		gen := trackedReports{Generator: c.MonthlyReportsService(), jobs: c.Jobs()}
		s := monthlyreports.NewScheduler(gen, monthlyreports.DefaultSchedule(), c.Logger())
		c.OnClose(s)

		return s
	})
}

// reportsLocker holds the monthly reports' lock, or fails when there is
// no database.
func (c *Container) reportsLocker() monthlyreports.Locker {
	pool, err := c.DB()
	if err != nil {
		return failingLocker{err: err}
	}

	return repositories.NewAdvisoryLock(pool, reportsrepo.LockKey)
}

// ChequeRemindersService tells users the day before one of their
// cheques can be cashed.
func (c *Container) ChequeRemindersService() *chequereminders.Service {
	return c.services.chequeReminders.get(func() *chequereminders.Service {
		return chequereminders.New(c.NotificationsRepository(), c.NotificationsService(), c.chequesLocker(),
			chequereminders.DefaultSchedule().Location, c.Logger())
	})
}

// ChequeRemindersScheduler sends the cheque reminders daily; serve starts
// it and it stops when the container closes.
func (c *Container) ChequeRemindersScheduler() *chequereminders.Scheduler {
	return c.services.chequeScheduler.get(func() *chequereminders.Scheduler {
		run := jobs.Tracked[chequereminders.Summary]{Runner: c.ChequeRemindersService(), Jobs: c.Jobs(), Name: JobCheques}
		s := chequereminders.NewScheduler(run, chequereminders.DefaultSchedule(), c.Logger())
		c.OnClose(s)

		return s
	})
}

// chequesLocker holds the cheque reminders' lock, or fails when there is
// no database.
func (c *Container) chequesLocker() chequereminders.Locker {
	pool, err := c.DB()
	if err != nil {
		return failingLocker{err: err}
	}

	return repositories.NewAdvisoryLock(pool, noticesrepo.ChequesLockKey)
}

// SessionPurger deletes expired sessions hourly; serve starts it and it
// stops with the container.
func (c *Container) SessionPurger() *auth.SessionPurger {
	return c.services.sessionPurger.get(func() *auth.SessionPurger {
		all := purger{auth: c.AuthService(), email: c.EmailService(), jobs: c.Jobs(), logger: c.Logger()}
		p := auth.NewSessionPurger(all, auth.PurgeInterval, c.Logger())
		c.OnClose(p)

		return p
	})
}

// AuthService manages accounts, credentials and sessions.
func (c *Container) AuthService() *auth.Service {
	return c.services.auth.get(func() *auth.Service {
		return auth.New(auth.Deps{
			Users:       c.UsersRepository(),
			Accounts:    c.AccountsRepository(),
			Invites:     c.InvitesRepository(),
			Credentials: c.AuthRepository(),
			Sessions:    c.SessionsRepository(),
			Tokens:      c.Signer(),
			TOTPKeys:    c.TOTPKeys(),
			Email:       c.EmailService(),
			EmailTokens: c.EmailTokensRepository(),
			EmailUsers:  c.UsersRepository(),
			Domains:     c.EmailDomains(),
			Logger:      c.Logger(),
			// Account deletion: the row, its files, a last email.
			Deleter:      c.UsersRepository(),
			Files:        c.Files(),
			Mail:         c.EmailService(),
			MailRenderer: c.MailRenderer(),
		})
	})
}

// UsersService manages profiles, photos and interface settings.
func (c *Container) UsersService() *users.Service {
	return c.services.users.get(func() *users.Service {
		return users.New(users.Deps{
			Users:       c.UsersRepository(),
			Settings:    c.SettingsRepository(),
			Credentials: c.AuthRepository(),
			Invites:     c.InvitesRepository(),
			Files:       c.Files(),
		})
	})
}

// InvitesService issues registration invites.
func (c *Container) InvitesService() *invitesvc.Service {
	return c.services.invites.get(func() *invitesvc.Service {
		return invitesvc.New(c.InvitesRepository())
	})
}

// Files stores files such as profile photos, on the local disk under
// APP_STORAGE_DIR.
func (c *Container) Files() storage.Storage {
	return c.services.files.get(func() storage.Storage {
		return local.New(c.Config.StorageDir)
	})
}

// ExpensesService records and edits expenses.
func (c *Container) ExpensesService() *expenses.Service {
	return c.services.expenses.get(func() *expenses.Service {
		svc := expenses.New(c.ExpensesRepository(), c.CategoriesRepository())
		svc.Learner = c.Classifier()
		svc.Notifier = c.NotificationsService()
		svc.Rates = c.RatesService()
		svc.DayRates = c.RatesService()
		svc.Users = c.UsersRepository()
		svc.Waker = c.RatesService()

		return svc
	})
}

// ReceiptsService imports fiscal receipts. It reaches the Tax
// Administration portal through the cached HTTP client: a receipt never
// changes once issued. Imported receipts go to ReceiptJobs, looked up when
// the first one is queued (the jobs are built from this service).
func (c *Container) ReceiptsService() *receipts.Service {
	return c.services.receipts.get(func() *receipts.Service {
		svc := receipts.New(
			c.ExpensesService(),
			c.ExpensesRepository(),
			receipts.NewPortal(c.CachedHTTPClientService()),
			receipts.QueueFunc(func(ref models.ReceiptRef) bool {
				return c.ReceiptJobs().Enqueue(ref)
			}),
			c.Classifier(),
			c.Logger(),
		)
		svc.Notifier = c.NotificationsService()

		return svc
	})
}

// ReceiptJobs fetches receipt details in the background. serve starts
// them; they stop when the container closes.
func (c *Container) ReceiptJobs() *receipts.Jobs {
	return c.services.receiptJobs.get(func() *receipts.Jobs {
		fetcher := bumpingFetcher{ItemFetcher: c.ReceiptsService(), bump: c.CacheGenerations()}
		jobs := receipts.NewJobs(fetcher, c.ExpensesRepository(), receipts.DefaultJobsConfig(), c.Logger())
		c.OnClose(jobs)

		return jobs
	})
}

// ItemExportService exports the household's items to spreadsheets.
func (c *Container) ItemExportService() *itemexport.Service {
	return c.services.itemExport.get(func() *itemexport.Service {
		loc, err := time.LoadLocation("Europe/Belgrade")
		if err != nil {
			loc = time.FixedZone("CET", 3600)
		}

		return itemexport.New(c.ExpensesRepository(), c.CategoriesRepository(), c.HouseholdsRepository(), c.UsersRepository(), c.RatesService(), loc)
	})
}

// ReportsService summarizes spending, converted at the NBS middle rate.
func (c *Container) ReportsService() *reports.Service {
	return c.services.reports.get(func() *reports.Service {
		loc, err := time.LoadLocation("Europe/Belgrade")
		if err != nil {
			loc = time.FixedZone("CET", 3600)
		}

		return reports.New(c.StatsRepository(), c.RatesService(), c.UsersRepository(), loc)
	})
}

// BudgetsService keeps households' budgets.
func (c *Container) BudgetsService() *budgets.Service {
	return c.services.budgets.get(func() *budgets.Service {
		loc, err := time.LoadLocation("Europe/Belgrade")
		if err != nil {
			loc = time.FixedZone("CET", 3600)
		}

		return budgets.New(c.BudgetsRepository(), c.CategoriesRepository(), c.CachedReportsService(), loc)
	})
}

// HTTPClientService calls third-party HTTP APIs.
func (c *Container) HTTPClientService() httpclient.Client {
	return c.services.httpClient.get(func() *httpclient.Service {
		cfg := httpclient.DefaultConfig()
		cfg.UserAgent = c.UserAgent()

		client := httpclient.New(cfg, c.Logger())
		c.OnClose(closerFunc(client.Close))

		return client
	})
}

// CachedHTTPClientService is HTTPClientService with an in-process cache of
// GET responses. Closing it closes HTTPClientService, which the container
// already does.
func (c *Container) CachedHTTPClientService() httpclient.Client {
	return c.services.httpCachedClient.get(func() *httpclient.Cached {
		return httpclient.NewCached(
			c.HTTPClientService(),
			httpclient.DefaultCacheConfig(),
			c.Logger(),
		)
	})
}

// Classifier sets expense items' categories automatically from the
// imported retail price lists.
func (c *Container) Classifier() *categorize.Classifier {
	return c.services.classifier.get(func() *categorize.Classifier {
		cl := categorize.New(c.ProductsRepository(), c.ChoicesRepository(), c.CategoriesRepository(), c.ExpensesRepository(), c.ShopResolver())
		cl.Logger = c.Logger()

		return cl
	})
}

// PriceFetcher reads the price list catalog on data.gov.rs (through the
// JSON client) and downloads the chains' files (with its own limited
// client).
func (c *Container) PriceFetcher() *fetch.Fetcher {
	return c.services.priceFetcher.get(func() *fetch.Fetcher {
		f := fetch.New(c.HTTPClientService(), fetch.DefaultConfig())
		c.OnClose(f)

		return f
	})
}

// RatesService keeps the NBS middle exchange rates current and converts
// amounts; serve starts its daily refresh.
func (c *Container) RatesService() *ratesvc.Service {
	return c.services.rates.get(func() *ratesvc.Service {
		s := ratesvc.New(c.RatesRepository(), nbs.New(c.ratesFetcher()), ratesvc.DefaultSchedule(), c.Logger())
		// Amounts in reports are converted at the lists known.
		s.OnSave = c.CacheGenerations().BumpAll
		s.Track = func() func(error) { return c.Jobs().Begin(JobRates) }
		c.OnClose(s)

		return s
	})
}

// ratesFetcher downloads from the NBS with small limits.
func (c *Container) ratesFetcher() *fetch.Fetcher {
	return c.services.ratesFetcher.get(func() *fetch.Fetcher {
		cfg := fetch.DefaultConfig()
		cfg.MaxBytes, cfg.Timeout = nbs.MaxPage, time.Minute
		f := fetch.New(c.HTTPClientService(), cfg)
		c.OnClose(f)

		return f
	})
}

// PriceRefresher imports the price lists that changed and categorizes
// items again.
func (c *Container) PriceRefresher() *pricerefresh.Refresher {
	return c.services.priceRefresher.get(func() *pricerefresh.Refresher {
		return pricerefresh.NewRefresher(
			c.PriceFetcher(),
			c.PriceDownloadsRepository(),
			c.priceLocker(),
			c.ProductsRepository(),
			c.CompaniesRepository(),
			c.Classifier(),
			c.Logger(),
		).WithLogos(c.ShopLogos())
	})
}

// PriceScheduler runs PriceRefresher daily; serve starts it and it stops
// when the container closes.
func (c *Container) PriceScheduler() *pricerefresh.Scheduler {
	return c.services.priceScheduler.get(func() *pricerefresh.Scheduler {
		refresh := jobs.Tracked[pricerefresh.Summary]{Runner: c.priceRun(), Jobs: c.Jobs(), Name: JobPrices}
		s := pricerefresh.NewScheduler(refresh, c.PriceDownloadsRepository(), pricerefresh.DefaultSchedule(), c.Logger())
		c.OnClose(s)

		return s
	})
}

// priceLocker holds the refresh lock on a pooled connection, or fails
// when there is no database.
func (c *Container) priceLocker() pricerefresh.Locker {
	pool, err := c.DB()
	if err != nil {
		return failingLocker{err: err}
	}

	return pricedownloads.NewLocker(pool)
}

type failingLocker struct{ err error }

func (f failingLocker) TryLock(context.Context) (func(), bool, error) {
	return func() {}, false, f.err
}

// ShopResolver tells a receipt seller's specialist trade from the business
// register.
func (c *Container) ShopResolver() *shops.Resolver {
	return c.services.shopResolver.get(func() *shops.Resolver {
		return shops.NewResolver(c.CompaniesRepository())
	})
}

// CategoriesService manages the caller's household's categories.
func (c *Container) CategoriesService() *categorysvc.Service {
	return c.services.categories.get(func() *categorysvc.Service {
		return categorysvc.New(c.CategoriesRepository())
	})
}

// HouseholdsService manages the caller's household.
func (c *Container) HouseholdsService() *households.Service {
	return c.services.households.get(func() *households.Service {
		return households.NewWithDeps(households.Deps{
			Store:  c.HouseholdsRepository(),
			Mailer: c.EmailService(),
			Users:  c.UsersRepository(),
			Logger: c.Logger(),
		})
	})
}

// DataExportService compiles copies of users' data in the background and
// serves them; it is also the worker (started by serve, closed with the
// container).
func (c *Container) DataExportService() *dataexport.Service {
	return c.services.dataExports.get(func() *dataexport.Service {
		loc, err := time.LoadLocation("Europe/Belgrade")
		if err != nil {
			loc = time.FixedZone("CET", 3600)
		}

		s := dataexport.New(dataexport.Deps{
			Store: c.DataExportsRepository(), Files: c.Files(), Notifier: c.NotificationsService(),
			Mailer: c.EmailService(), Users: c.UsersRepository(), Location: loc, Logger: c.Logger(),
		})
		c.OnClose(s)

		return s
	})
}
