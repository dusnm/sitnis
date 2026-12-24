package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"sitnis/pkg/container"
	"sitnis/pkg/repositories"
)

// Admin lists, grants and revokes administrators: users who may open the
// Administracija page. Only this command, on the server, makes one.
func Admin(res container.Resources, args []string) int {
	usage := func() int {
		fmt.Fprintln(os.Stderr, "usage: sitnis admin list | grant EMAIL | revoke EMAIL")
		return 2
	}

	if len(args) == 0 {
		return usage()
	}

	verb := args[0]
	switch {
	case verb == "list" && len(args) == 1:
	case (verb == "grant" || verb == "revoke") && len(args) == 2:
	default:
		return usage()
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

	repo := c.AdminRepository()
	if verb == "list" {
		admins, err := repo.Admins(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error: listing the administrators:", err)
			return 1
		}

		if len(admins) == 0 {
			fmt.Println("no administrators (sitnis admin grant EMAIL)")
		}

		for _, a := range admins {
			totp := ""
			if !a.TOTP {
				totp = "  (no two-factor sign-in)"
			}

			fmt.Printf("%s\t%s%s\n", a.Email, a.DisplayName, totp)
		}

		return 0
	}

	a, err := repo.SetAdmin(ctx, args[1], verb == "grant")
	if errors.Is(err, repositories.ErrNotFound) {
		fmt.Fprintf(os.Stderr, "error: no user with the address %s\n", args[1])
		return 1
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	if verb == "revoke" {
		fmt.Printf("%s is no longer an administrator\n", a.Email)
		return 0
	}

	fmt.Printf("%s is an administrator: Administracija is in their menu, above Podešavanja\n", a.Email)
	if !a.TOTP {
		fmt.Fprintln(os.Stderr, "warning: they haven't turned on two-factor sign-in; an administrator should (Podešavanja → Bezbednost)")
	}

	return 0
}
