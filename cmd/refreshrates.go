package cmd

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"sitnis/pkg/container"
	ratesvc "sitnis/pkg/services/rates"
)

// RefreshRates fetches the NBS official middle exchange rate list for a
// date (today by default), or every day of a range, and stores it; with
// -backfill, the lists of past days with spending that aren't known yet
// (as the server does on its own).
func RefreshRates(res container.Resources, args []string) int {
	fs := flag.NewFlagSet("refresh-rates", flag.ContinueOnError)
	day := fs.String("date", "", "the list's date, YYYY-MM-DD (default: today in Belgrade)")
	from := fs.String("from", "", "fetch every day from this date, YYYY-MM-DD (with -to)")
	to := fs.String("to", "", "the range's last day, YYYY-MM-DD (default: yesterday in Belgrade)")
	backfill := fs.Bool("backfill", false, "fetch the missing lists of past days with spending")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	parse := func(name, v string, def time.Time) (time.Time, bool) {
		if v == "" {
			return def, true
		}
		d, err := time.Parse(time.DateOnly, v)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: -%s must be YYYY-MM-DD\n", name)
			return time.Time{}, false
		}
		return d, true
	}

	modes := 0
	for _, on := range []bool{*day != "", *from != "" || *to != "", *backfill} {
		if on {
			modes++
		}
	}
	if modes > 1 {
		fmt.Fprintln(os.Stderr, "error: use one of -date, -from/-to and -backfill")
		return 2
	}

	today := ratesvc.Day(time.Now())
	date, ok := parse("date", *day, today)
	if !ok {
		return 2
	}

	first, ok := parse("from", *from, time.Time{})
	if !ok {
		return 2
	}

	last, ok := parse("to", *to, today.AddDate(0, 0, -1))
	if !ok {
		return 2
	}

	if *to != "" && *from == "" {
		fmt.Fprintln(os.Stderr, "error: -to needs -from")
		return 2
	}

	if *from != "" && (last.Before(first) || last.Sub(first) > 3*366*24*time.Hour) {
		fmt.Fprintln(os.Stderr, "error: -from must be on or before -to, at most three years apart")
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

	svc := c.RatesService()

	switch {
	case *backfill:
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()

		n, err := svc.Backfill(ctx)
		fmt.Printf("fetched the lists of %d past days\n", n)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}

		return 0

	case *from != "":
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()

		failed := 0
		for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
			if d.After(first) {
				select {
				case <-ctx.Done():
					fmt.Fprintln(os.Stderr, "error: interrupted")
					return 1
				case <-time.After(time.Second):
				}
			}

			list, err := svc.Refresh(ctx, d)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s: error: %v\n", d.Format(time.DateOnly), err)
				failed++
				continue
			}

			fmt.Printf("%s: NBS list no. %d of %s\n", d.Format(time.DateOnly), list.No, list.Date.Format("02.01.2006"))
		}

		if failed > 0 {
			return 1
		}

		return 0
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	list, err := svc.Refresh(ctx, date)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	eur := list.Rates["EUR"]
	fmt.Printf("NBS list no. %d of %s: %d currencies (EUR %s)\n", list.No, list.Date.Format("02.01.2006"), len(list.Rates), eur.Middle.FloatString(4))

	return 0
}
