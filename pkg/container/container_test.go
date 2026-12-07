package container_test

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"sitnis/pkg/config"
	"sitnis/pkg/container"
)

func newContainer() *container.Container {
	cfg := &config.Config{
		// Never dialed: the pool connects on first use.
		DatabaseURL: "postgres://sitnis:sitnis@127.0.0.1:1/sitnis?sslmode=disable",
	}

	return container.New(cfg, container.Resources{})
}

// services calls every getter and returns what each one produced.
func services(t *testing.T, c *container.Container) []any {
	db, err := c.DB()
	if err != nil {
		t.Errorf("DB: %v", err)
	}

	return []any{
		c.Logger(),
		c.AuditLogger(),
		c.Signer(),
		c.TOTPKeys(),
		c.AuthLimiter(),
		c.SessionAuthenticator(),
		c.SessionsRepository(),
		c.AccountsRepository(),
		db,
		c.UsersRepository(),
		c.AuthRepository(),
		c.ExpensesRepository(),
		c.CategoriesRepository(),
		c.AuthService(),
		c.UsersService(),
		c.ExpensesService(),
		c.ReceiptsService(),
		c.ReportsService(),
	}
}

// Without a database URL, repositories and services still build (for
// `routes` and tests); queries fail with the reason.
func TestServicesWithoutDatabase(t *testing.T) {
	c := container.New(&config.Config{}, container.Resources{})
	defer c.Close()

	if c.ExpensesService() == nil || c.ReportsService() == nil {
		t.Fatal("services not built")
	}

	if c.CreateExpenseHandler() == nil || c.MeHandler() == nil {
		t.Fatal("handlers not built")
	}
}

func TestDBRequiresURL(t *testing.T) {
	c := container.New(&config.Config{}, container.Resources{})
	defer c.Close()

	db, err := c.DB()
	if err == nil || db != nil {
		t.Fatalf("DB() = %v, %v; want an error without a database URL", db, err)
	}
}

func TestDBInvalidURLHidesSecret(t *testing.T) {
	c := container.New(&config.Config{DatabaseURL: "postgres://u:s3cret@host:notaport/db"}, container.Resources{})
	defer c.Close()

	_, err := c.DB()
	if err == nil {
		t.Fatal("DB() accepted an invalid URL")
	}

	if strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("error leaks the password: %v", err)
	}
}

func TestDBClosedWithContainer(t *testing.T) {
	c := newContainer()

	db, err := c.DB()
	if err != nil {
		t.Fatal(err)
	}

	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	// A closed pool refuses new work.
	if _, err := db.Acquire(t.Context()); err == nil {
		t.Fatal("pool still usable after Close")
	}
}

// Run with -race: concurrent first use must construct each service once.
func TestGettersConcurrent(t *testing.T) {
	c := newContainer()
	const n = 64

	start := make(chan struct{})
	results := make([][]any, n)

	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			results[i] = services(t, c)
		})
	}

	close(start)
	wg.Wait()

	for i := 1; i < n; i++ {
		for j, svc := range results[i] {
			if svc != results[0][j] {
				t.Fatalf("goroutine %d got a different instance of service %d (%T)", i, j, svc)
			}
		}
	}
}

type closer struct {
	calls *atomic.Int32
	err   error
}

func (c closer) Close() error {
	c.calls.Add(1)
	return c.err
}

func TestCloseOnce(t *testing.T) {
	c := newContainer()
	errBoom := errors.New("boom")

	var calls atomic.Int32
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			var err error
			if i == 0 {
				err = errBoom
			}

			c.OnClose(closer{calls: &calls, err: err})
		})
	}

	wg.Wait()

	var errs [2]error
	for i := range errs {
		wg.Go(func() { errs[i] = c.Close() })
	}

	wg.Wait()

	if got := calls.Load(); got != 32 {
		t.Fatalf("closers ran %d times, want 32", got)
	}

	if !errors.Is(errs[0], errBoom) || !errors.Is(errs[1], errBoom) {
		t.Fatalf("Close errors %v, %v", errs[0], errs[1])
	}

	// Registered after shutdown: closed right away.
	c.OnClose(closer{calls: &calls})
	if got := calls.Load(); got != 33 {
		t.Fatalf("late closer not closed: %d", got)
	}
}

func TestUserAgent(t *testing.T) {
	for version, want := range map[string]string{
		"v0.0.13":            "sitnis/0.0.13",
		"v0.0.13-3-g15e6b13": "sitnis/0.0.13-3-g15e6b13",
		"dev":                "sitnis/dev",
		"":                   "sitnis/dev",
	} {
		c := container.New(&config.Config{}, container.Resources{Version: version})
		if got := c.UserAgent(); got != want {
			t.Errorf("version %q: UserAgent = %q, want %q", version, got, want)
		}
	}
}
