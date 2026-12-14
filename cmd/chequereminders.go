package cmd

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"sitnis/pkg/container"
)

// ChequeReminders tells the owners of the cheques that can be cashed
// tomorrow, as serve does daily at 09:00, by hand. A cheque already
// reminded of is skipped, so running it again tells nobody twice.
func ChequeReminders(res container.Resources, args []string) int {
	fs := flag.NewFlagSet("cheque-reminders", flag.ContinueOnError)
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

	sum, err := c.ChequeRemindersService().Run(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	fmt.Printf("cheques cashable on %s: %d, owners reminded: %d\n", sum.Day.Format("02.01.2006"), sum.Due, sum.Reminded)

	return 0
}
