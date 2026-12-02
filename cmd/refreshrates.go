package cmd

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"sitnis/pkg/container"
)

// RefreshRates fetches the NBS official middle exchange rate list for a
// date (today by default) and stores it.
func RefreshRates(res container.Resources, args []string) int {
	fs := flag.NewFlagSet("refresh-rates", flag.ContinueOnError)
	day := fs.String("date", "", "the list's date, YYYY-MM-DD (default: today in Belgrade)")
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

	loc, _ := time.LoadLocation("Europe/Belgrade")
	y, m, d := time.Now().In(loc).Date()
	date := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if *day != "" {
		if date, err = time.Parse(time.DateOnly, *day); err != nil {
			fmt.Fprintln(os.Stderr, "error: -date must be YYYY-MM-DD")
			return 2
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	list, err := c.RatesService().Refresh(ctx, date)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	eur := list.Rates["EUR"]
	fmt.Printf("NBS list no. %d of %s: %d currencies (EUR %s)\n", list.No, list.Date.Format("02.01.2006"), len(list.Rates), eur.Middle.FloatString(4))

	return 0
}
