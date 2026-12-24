// Package cmd implements the sitnis command line.
package cmd

import (
	"fmt"
	"io"
	"os"

	"sitnis/pkg/config"
	"sitnis/pkg/container"
)

// Command is a subcommand.
type Command string

const (
	serve         Command = "serve"
	seed          Command = "seed"
	migrateCmd    Command = "migrate"
	invite        Command = "invite"
	adminCmd      Command = "admin"
	refreshPrices Command = "refresh-prices"
	refreshRates  Command = "refresh-rates"
	monthly       Command = "monthly-reports"
	cheques       Command = "cheque-reminders"
	charge        Command = "charge-subscriptions"
	vapidKeys     Command = "vapid-keys"
	mailTest      Command = "mail-test"
	verifyEmail   Command = "verify-email"
	storageCmd    Command = "storage"
	routes        Command = "routes"
	versionCmd    Command = "version"
	help          Command = "help"
)

var commands = []Command{serve, migrateCmd, seed, invite, adminCmd, refreshPrices, refreshRates, monthly, cheques, charge, vapidKeys, mailTest, verifyEmail, storageCmd, routes, versionCmd, help}

func (c Command) description() string {
	switch c {
	case serve:
		return "start the HTTP server"
	case migrateCmd:
		return "apply the schema upgrade scripts the database hasn't had (-status, -dry-run, -baseline X.Y.Z)"
	case seed:
		return "load development demo data (-dir docker/seeds; needs APP_DEV=1)"
	case invite:
		return "print registration invite links outside any user's limit (-n 1, -url https://…)"
	case adminCmd:
		return "administrators, who may open the Administracija page: list | grant EMAIL | revoke EMAIL"
	case refreshPrices:
		return "download the price lists that changed from data.gov.rs and import them now"
	case refreshRates:
		return "fetch the NBS official middle exchange rates (-date YYYY-MM-DD; default today)"
	case monthly:
		return "make the monthly reports now (-month YYYY-MM, default last month; -user email; -force remakes)"
	case cheques:
		return "send the reminders for cheques that can be cashed tomorrow now (each is sent once)"
	case charge:
		return "make subscriptions' charges due today or earlier into expenses now (each is made once)"
	case vapidKeys:
		return "print a new VAPID key pair for Web Push (APP_VAPID_*)"
	case mailTest:
		return "send a test email now through APP_SMTP_* (-to address) and print the server's error, if any"
	case verifyEmail:
		return "mark a user's email address verified (-email address), e.g. when mail can't reach them"
	case storageCmd:
		return "storage check: list stored files no row refers to (-delete deletes them; -min-age 1h)"
	case routes:
		return "print the registered routes (--json for machine-readable output)"
	case versionCmd:
		return "print the version"
	case help:
		return "print this help"
	}

	return ""
}

func usage(w io.Writer) {
	fmt.Fprintf(w, "Usage: %s COMMAND [FLAGS]\n\nCommands:\n", os.Args[0])
	for _, c := range commands {
		fmt.Fprintf(w, "  %-19s %s\n", c, c.description())
	}

	fmt.Fprintln(w, "\nConfiguration is read from the environment; see .env.example.")
}

// Run dispatches to a command and returns the process exit code.
func Run(args []string, version string, res container.Resources) int {
	res.Version = version

	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "error: no command given")
		usage(os.Stderr)

		return 2
	}

	if err := config.LoadEnvFile(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	switch Command(args[0]) {
	case serve:
		return Serve(res, version, args[1:])
	case migrateCmd:
		return Migrate(res, args[1:])
	case seed:
		return Seed(res, args[1:])
	case invite:
		return Invite(res, args[1:])
	case adminCmd:
		return Admin(res, args[1:])
	case refreshPrices:
		return RefreshPrices(res, args[1:])
	case refreshRates:
		return RefreshRates(res, args[1:])
	case monthly:
		return MonthlyReports(res, args[1:])
	case cheques:
		return ChequeReminders(res, args[1:])
	case charge:
		return ChargeSubscriptions(res, args[1:])
	case vapidKeys:
		return VAPIDKeys(res, args[1:])
	case mailTest:
		return MailTest(res, args[1:])
	case verifyEmail:
		return VerifyEmail(res, args[1:])
	case storageCmd:
		return StorageCheck(res, args[1:])
	case routes:
		return Routes(res, args[1:])
	case versionCmd:
		fmt.Println(version)
		return 0
	case help, "-h", "--help":
		usage(os.Stdout)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "error: unknown command %q\n", args[0])
		usage(os.Stderr)

		return 2
	}
}

func load(res container.Resources) (*container.Container, error) {
	cfg, err := config.New()
	if err != nil {
		return nil, fmt.Errorf("configuration: %w", err)
	}

	return container.New(cfg, res), nil
}
