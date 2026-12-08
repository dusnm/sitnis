package cmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"sitnis/pkg/container"
	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// MailTest sends one email (the verification email, with a link that
// does nothing) straight through the configured mail server, bypassing
// the queue, and prints the server's answer when it fails. It needs no
// database.
func MailTest(res container.Resources, args []string) int {
	fs := flag.NewFlagSet(string(mailTest), flag.ContinueOnError)
	to := fs.String("to", "", "the address to send the test email to")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *to == "" {
		fmt.Fprintln(os.Stderr, "error: -to is required")
		return 2
	}

	c, err := load(res)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer c.Close()

	svc := c.EmailService()
	if !svc.Enabled() {
		fmt.Fprintln(os.Stderr, "error: email is off: set APP_SMTP_HOST, APP_SMTP_FROM and APP_PUBLIC_URL")
		return 1
	}

	data := &mailer.VerifyData{
		Common: mailer.Common{
			Name:           "Sitniš",
			SiteURL:        svc.Link(""),
			UnsubscribeURL: svc.Link("/email/unsubscribe/test"),
			SettingsURL:    svc.Link("/settings#obavestenja"),
		},
		URL:      svc.Link("/verify-email?token=test"),
		ValidFor: "48 sati",
	}

	r, err := c.MailRenderer().Render(models.EmailVerify, data)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: rendering:", err)
		return 1
	}

	r.Subject = "[Test] " + r.Subject

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	if err := svc.SendNow(ctx, mailer.Address{Address: *to}, r); err != nil {
		fmt.Fprintln(os.Stderr, "error: sending:", err)
		return 1
	}

	fmt.Printf("sent a test email to %s through %s\n", *to, c.Config.SMTP.Addr())

	return 0
}

// VerifyEmail marks a user's address verified without the mailed link:
// the administrator's way past the verification gate when mail can't
// reach the user.
func VerifyEmail(res container.Resources, args []string) int {
	fs := flag.NewFlagSet(string(verifyEmail), flag.ContinueOnError)
	email := fs.String("email", "", "the user's email address")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *email == "" {
		fmt.Fprintln(os.Stderr, "error: -email is required")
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

	users := c.UsersRepository()
	u, err := users.GetByEmail(ctx, *email)
	if errors.Is(err, repositories.ErrNotFound) {
		fmt.Fprintf(os.Stderr, "error: no user with the address %s\n", *email)
		return 1
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "error: finding the user:", err)
		return 1
	}

	if u.EmailVerified() {
		fmt.Printf("%s is already verified\n", u.Email)
		return 0
	}

	if err := users.MarkVerified(ctx, u.ID, u.Email); err != nil {
		fmt.Fprintln(os.Stderr, "error: marking the address verified:", err)
		return 1
	}

	fmt.Printf("%s is verified\n", u.Email)

	return 0
}
