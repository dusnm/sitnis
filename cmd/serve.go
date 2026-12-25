package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dusnm/sienna/server"

	"sitnis/pkg/app"
	"sitnis/pkg/container"
	"sitnis/pkg/productname"
)

// Serve runs the HTTP server until SIGINT or SIGTERM, then shuts down
// gracefully.
func Serve(res container.Resources, version string, _ []string) int {
	c, err := load(res)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	c.WriteLogFile()
	logger := c.Logger()
	for _, w := range c.Config.Warnings {
		logger.Warn(w)
	}

	if err := c.Config.CheckServe(); err != nil {
		logger.Error("configuration", slog.Any("error", err))
		_ = c.Close()

		return 1
	}

	if err := pingDB(c); err != nil {
		logger.Error("connecting to the database", slog.Any("error", err))
		_ = c.Close()

		return 1
	}

	if err := schemaReady(c); err != nil {
		logger.Error("checking the database's schema", slog.Any("error", err))
		_ = c.Close()

		return 1
	}

	router, err := app.New(c)
	if err != nil {
		logger.Error("building the router", slog.Any("error", err))
		_ = c.Close()

		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := server.New(server.Config{
		Network:     c.Config.Network,
		Addr:        c.Config.Addr,
		SocketPath:  c.Config.SocketPath,
		TLSCertFile: c.Config.TLSCert,
		TLSKeyFile:  c.Config.TLSKey,
		Logger:      logger,
	}, router)
	srv.OnShutdown(c)

	// Fetch receipt details in the background; they stop with the
	// container on shutdown.
	c.ReceiptJobs().Start()

	// Count the category choices members made before they were kept,
	// for learning (only what's missing; nothing on later starts).
	if n, err := c.ChoicesRepository().Backfill(ctx, func(name string) string { return productname.Normalize(name).Key }); err != nil {
		logger.Error("recording earlier category choices", slog.Any("error", err))
	} else if n > 0 {
		logger.Info("recorded earlier category choices", slog.Int("items", n))
	}

	// Compile requested copies of users' data, and delete expired ones.
	c.DataExportService().Start()

	// Delete expired sessions (at start, then hourly).
	c.SessionPurger().Start()

	// Keep the NBS exchange rates current (daily, 08:05 Belgrade).
	c.RatesService().Start()

	// Refresh the retail price lists (item categories) daily.
	if c.Config.PriceRefresh {
		c.PriceScheduler().Start()
	}

	// Make everyone's monthly report on the 1st (and what's missing of
	// last month's, soon after start).
	if c.Config.MonthlyReports {
		c.MonthlyReportsScheduler().Start()
	}

	// Remind users the day before their cheques can be cashed (daily,
	// 09:00 Belgrade, and soon after a start later in the day).
	c.ChequeRemindersScheduler().Start()

	// Make subscriptions' charges into expenses (daily, 06:00 Belgrade,
	// and soon after a start later in the day), and fetch their icons.
	c.SubscriptionScheduler().Start()
	c.SubscriptionIcons().Start()

	// Fetch the logos of the shops on the price lists.
	c.ShopLogos().Start()

	// Send queued email (verification links, notifications).
	if c.Config.SMTP.Enabled() {
		c.EmailWorker().Start()
	} else {
		logger.Info("APP_SMTP_* not set; no email is sent and addresses are not verified")
	}

	// Tell everyone about a new release, once: an inbox entry and a push.
	go c.NotificationsService().AnnounceRelease(ctx, version)

	if !c.Config.VAPID.Enabled() {
		logger.Info("APP_VAPID_* not set; notifications stay in the app's inbox (no push)")
	}

	logger.Info("starting sitnis", slog.String("version", version))
	if err := srv.Run(ctx); err != nil {
		logger.Error("server stopped", slog.Any("error", err))
		return 1
	}

	return 0
}

// pingDB fails fast when the database is missing or unreachable, rather
// than serving requests that cannot succeed.
// schemaReady checks that the database has had every upgrade script.
func schemaReady(c *container.Container) error {
	pool, err := c.DB()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return checkSchema(ctx, pool, c)
}

func pingDB(c *container.Container) error {
	pool, err := c.DB()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return pool.Ping(ctx)
}
