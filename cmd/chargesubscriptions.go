package cmd

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"sitnis/pkg/container"
)

// ChargeSubscriptions makes the subscriptions' charges due today or
// earlier into expenses, as serve does daily at 06:00, by hand. Each
// charge is made once, so running it again makes nothing twice.
func ChargeSubscriptions(res container.Resources, args []string) int {
	fs := flag.NewFlagSet("charge-subscriptions", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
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

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	sum, err := c.SubscriptionCharger().Run(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	fmt.Printf("subscriptions due by %s: %d, expenses made: %d\n", sum.Day.Format("02.01.2006"), sum.Due, sum.Charges)

	return 0
}
