package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/config"
	"sitnis/pkg/container"
	"sitnis/pkg/models"
	"sitnis/pkg/security/totp"
	"sitnis/pkg/seeds"
	authsvc "sitnis/pkg/services/auth"
)

// seedUsersFile holds the demo accounts, inside the seed directory.
// Accounts can't be seeded with SQL: passwords are hashed and TOTP keys
// sealed with the app's own settings, so the seeded credentials work.
const seedUsersFile = "users.json"

type (
	seedUsers struct {
		Users []seedUser `json:"users"`
	}

	seedUser struct {
		ID          string `json:"id"`
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
		// TOTPSecret is base32 without padding, as authenticator apps
		// show it; empty for an account without TOTP.
		TOTPSecret string `json:"totp_secret"`
		// TOTPAlgorithm is SHA1 (the default) or SHA256.
		TOTPAlgorithm string `json:"totp_algorithm"`
	}

	// seedCount tallies one kind of seed item for the summary line.
	seedCount struct {
		total, failed int
	}
)

func (s seedCount) String() string {
	return fmt.Sprintf("%d/%d", s.total-s.failed, s.total)
}

// Seed loads the development demo data in -dir: the accounts in
// users.json, then the .sql files in name order. Only when all of it
// succeeded does it mark the database as seeded, so with -if-empty a run
// that failed partway seeds again next time. It refuses to run without
// APP_DEV=1.
func Seed(res container.Resources, args []string) int {
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	dir := fs.String("dir", "", "directory containing users.json and the .sql seed files, run in filename order (required)")
	ifEmpty := fs.Bool("if-empty", false, "only seed a database that hasn't finished seeding yet")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *dir == "" {
		fmt.Fprintln(os.Stderr, "error: seed requires -dir")
		fs.Usage()

		return 2
	}

	c, err := load(res)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	defer c.Close()

	if !c.Config.Dev {
		fmt.Fprintf(os.Stderr, "error: seed loads demo accounts with known passwords; it only runs with %s=1\n", config.EnvDev)
		return 1
	}

	// A generated key would differ from the server's, and seeded TOTP
	// keys could never be opened.
	if os.Getenv(config.EnvTOTPKey) == "" {
		fmt.Fprintf(os.Stderr, "error: set %s (as the server uses) before seeding TOTP keys\n", config.EnvTOTPKey)
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if err := pingDB(c); err != nil {
		fmt.Fprintln(os.Stderr, "error: connecting to the database:", err)
		return 1
	}

	db, _ := c.DB()

	if *ifEmpty {
		seeded, err := seeds.Seeded(ctx, db)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error: checking whether the database was seeded:", err)
			return 1
		}

		if seeded {
			fmt.Println("seed: the database was already seeded, skipping")
			return 0
		}
	}

	var users seedCount
	var userErrs []error
	users.total, userErrs = seedDemoUsers(ctx, c.AuthService(), *dir)
	users.failed = len(userErrs)

	for _, err := range userErrs {
		fmt.Printf("FAIL %s: %s\n", seedUsersFile, err)
	}

	var files seedCount
	result, err := seeds.Run(ctx, db, *dir, os.Stdout)
	files.total, files.failed = result.Files, result.Failed

	// A directory with only users.json needs no .sql files.
	if err != nil && (!errors.Is(err, seeds.ErrNoFiles) || users.total == 0) {
		files.total, files.failed = 1, 1
		fmt.Printf("FAIL %s: %s\n", *dir, err)
	}

	fmt.Printf("seeded users %s, sql files %s\n", users, files)

	if users.failed+files.failed > 0 {
		return 1
	}

	if err := seeds.MarkSeeded(ctx, db); err != nil {
		fmt.Printf("FAIL marking the database as seeded: %s\n", err)
		return 1
	}

	return 0
}

// seedDemoUsers creates or resets the accounts in users.json and reports
// how many it holds and the problems it found. A missing file means there
// are no users to seed; one that can't be read or parsed counts as one
// failed user.
func seedDemoUsers(ctx context.Context, svc *authsvc.Service, dir string) (int, []error) {
	raw, err := os.ReadFile(filepath.Join(dir, seedUsersFile))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}

	if err != nil {
		return 1, []error{err}
	}

	var file seedUsers
	if err := json.Unmarshal(raw, &file); err != nil {
		return 1, []error{err}
	}

	var errs []error
	for _, u := range file.Users {
		uri, err := seedDemoUser(ctx, svc, u)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", u.Email, err))
			continue
		}

		fmt.Printf("ok   %s (%s)%s\n", u.Email, u.ID, uri)
	}

	return len(file.Users), errs
}

// seedDemoUser seeds one account and returns its TOTP link, if any, for
// adding it to an authenticator app.
func seedDemoUser(ctx context.Context, svc *authsvc.Service, u seedUser) (string, error) {
	var id pgtype.UUID
	if err := id.Scan(u.ID); err != nil || !id.Valid {
		return "", fmt.Errorf("id %q is not a UUID", u.ID)
	}

	if u.Email == "" || u.DisplayName == "" {
		return "", errors.New("email and display_name are required")
	}

	var key []byte
	alg, err := totp.ParseAlgorithm(u.TOTPAlgorithm)
	if err != nil {
		return "", err
	}

	if u.TOTPSecret != "" {
		if key, err = totp.ParseSecret(u.TOTPSecret); err != nil {
			return "", fmt.Errorf("totp_secret is not unpadded base32: %w", err)
		}
	}

	user := models.User{ID: id, Email: u.Email, DisplayName: u.DisplayName}
	if err := svc.SeedUser(ctx, user, u.Password, key, alg); err != nil {
		return "", err
	}

	if key == nil {
		return "", nil
	}

	return ": " + totp.URI(authsvc.Issuer, u.Email, key, alg), nil
}
