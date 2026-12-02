package cmd

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/container"
	invitesvc "sitnis/pkg/services/invites"
)

// Invite prints new registration invites made by the server's
// administrator: they have no creator, so no user's limit applies. This is
// how the first account is made.
func Invite(res container.Resources, args []string) int {
	fs := flag.NewFlagSet("invite", flag.ContinueOnError)
	n := fs.Int("n", 1, "how many invites to make (1–100)")
	base := fs.String("url", "", "the site's address, e.g. https://sitnis.example.com, to print full links instead of paths")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *n < 1 || *n > 100 {
		fmt.Fprintln(os.Stderr, "error: -n must be 1 to 100")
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

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	prefix := strings.TrimRight(*base, "/")
	for range *n {
		code, _, err := c.InvitesService().Create(ctx, pgtype.UUID{})
		if err != nil {
			fmt.Fprintln(os.Stderr, "error: making an invite:", err)
			return 1
		}

		fmt.Println(prefix + invitesvc.Path(code))
	}

	return 0
}
