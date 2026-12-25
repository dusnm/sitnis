package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"sitnis/pkg/container"
	"sitnis/pkg/services/pricerefresh"
)

// RefreshPrices runs the daily price list refresh once, now: it downloads
// the lists that changed from data.gov.rs, imports them and categorizes
// items again, then fetches the logos of new shops. It exits with 1 when
// any list failed.
func RefreshPrices(res container.Resources, args []string) int {
	flags := flag.NewFlagSet("refresh-prices", flag.ContinueOnError)
	register := flags.Bool("register", false, "also download the business register now, even if it was imported this week")
	if err := flags.Parse(args); err != nil {
		return 2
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sum, err := c.PriceRefresher().RunWith(ctx, pricerefresh.Options{ForceRegister: *register})
	if errors.Is(err, pricerefresh.ErrLocked) {
		fmt.Fprintln(os.Stderr, "another refresh is running; try again later")
		return 1
	}

	fmt.Printf("%d checked: %d unchanged, %d imported, %d skipped, %d failed; %d companies; %d items categorized\n",
		sum.Checked, sum.Unchanged, sum.Imported, sum.Skipped, sum.Failed, sum.Companies, sum.Categorized)

	if sum.RegisterFailed {
		fmt.Fprintln(os.Stderr, "the business register couldn't be refreshed; see the log")
	}

	// The shops' logos, which serve fetches in the background.
	if err == nil {
		c.ShopLogos().Work(ctx)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	if sum.Failed > 0 || sum.RegisterFailed {
		return 1
	}

	return 0
}
