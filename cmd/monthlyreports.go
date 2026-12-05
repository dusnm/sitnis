package cmd

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/SherClockHolmes/webpush-go"

	"sitnis/pkg/container"
	"sitnis/pkg/services/monthlyreports"
)

// MonthlyReports makes the monthly reports for a month that has ended
// (last month by default), for users who have none yet: what serve does
// on the 1st, by hand, e.g. to backfill a month or remake one.
func MonthlyReports(res container.Resources, args []string) int {
	fs := flag.NewFlagSet("monthly-reports", flag.ContinueOnError)
	month := fs.String("month", "", "the month, YYYY-MM (default: last month)")
	email := fs.String("user", "", "only this user's report (their email)")
	force := fs.Bool("force", false, "replace reports already made for the month")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	var opt monthlyreports.Options
	opt.Force = *force
	if *month != "" {
		m, err := time.Parse("2006-01", *month)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error: -month must be YYYY-MM")
			return 2
		}

		// Mid-month, so the time zone can't move it into another one.
		opt.Month = m.AddDate(0, 0, 14)
	}

	c, err := load(res)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer c.Close()

	if err := pingDB(c); err != nil {
		fmt.Fprintln(os.Stderr, "error: connecting to the database:", err)
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()

	if *email != "" {
		u, err := c.UsersRepository().GetByEmail(ctx, *email)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: no user %s: %v\n", *email, err)
			return 1
		}

		opt.User = u.ID
	}

	sum, err := c.MonthlyReportsService().Generate(ctx, opt)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	fmt.Printf("%s: %d made, %d without expenses, %d failed\n", sum.Month.Format("2006-01"), sum.Made, sum.Empty, sum.Failed)
	if sum.Failed > 0 {
		return 1
	}

	return 0
}

// VAPIDKeys prints a new VAPID key pair for Web Push, as .env lines.
func VAPIDKeys(_ container.Resources, _ []string) int {
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	fmt.Printf("APP_VAPID_PUBLIC_KEY=%s\nAPP_VAPID_PRIVATE_KEY=%s\n", public, private)

	return 0
}
