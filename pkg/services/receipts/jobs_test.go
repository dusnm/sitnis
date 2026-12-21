package receipts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/services/httpclient"
)

// fakeStore is the expenses repository for Import and FetchItems.
type fakeStore struct {
	link      string
	fetched   bool
	journal   *string
	err       error
	applied   *models.Receipt
	journaled *string
	inserted  []models.Expense
	insertErr error
}

func (f *fakeStore) Insert(_ context.Context, _ models.Scope, e models.Expense) error {
	if f.insertErr != nil {
		return f.insertErr
	}

	f.inserted = append(f.inserted, e)

	return nil
}

func (f *fakeStore) ReceiptState(context.Context, pgtype.UUID, pgtype.UUID) (models.ReceiptState, error) {
	return models.ReceiptState{Link: f.link, Fetched: f.fetched, Journal: f.journal}, f.err
}

func (f *fakeStore) SetJournal(_ context.Context, _, _ pgtype.UUID, journal string) error {
	f.journaled = &journal
	return nil
}

func ptr(s string) *string { return &s }

func (f *fakeStore) ApplyReceipt(_ context.Context, _, _ pgtype.UUID, rc models.Receipt) error {
	f.applied = &rc
	return nil
}

type fakePortal struct {
	rc    models.Receipt
	err   error
	calls int
}

func (f *fakePortal) CheckLink(link string) error { return NewPortal(nil).CheckLink(link) }

func (f *fakePortal) Fetch(context.Context, string) (models.Receipt, error) {
	f.calls++
	return f.rc, f.err
}

func TestFetchItems(t *testing.T) {
	ctx := t.Context()
	owner, id := models.NewID(), models.NewID()
	p := validPayload()
	link, rc := p.link(), p.receipt()

	rc.Journal = "=== ФИСКАЛНИ РАЧУН ==="
	store, portal := &fakeStore{link: link}, &fakePortal{rc: rc}
	if err := New(nil, store, portal, nil, nil, nil).FetchItems(ctx, owner, id); err != nil || store.applied == nil || store.applied.Merchant != "P" ||
		store.applied.Journal != rc.Journal {
		t.Fatalf("FetchItems = %v, applied %+v", err, store.applied)
	}

	// Already fetched, journal and all: nothing to do, the portal isn't
	// called. A journal the portal didn't have ("") counts.
	for _, j := range []string{rc.Journal, ""} {
		store, portal = &fakeStore{link: link, fetched: true, journal: ptr(j)}, &fakePortal{rc: rc}
		if err := New(nil, store, portal, nil, nil, nil).FetchItems(ctx, owner, id); err != nil || portal.calls != 0 {
			t.Fatalf("already fetched: %v, %d calls", err, portal.calls)
		}
	}

	// Fetched before journals were stored: the journal alone is, the
	// items (and their categories) left as they are.
	store, portal = &fakeStore{link: link, fetched: true}, &fakePortal{rc: rc}
	if err := New(nil, store, portal, nil, nil, nil).FetchItems(ctx, owner, id); err != nil || store.applied != nil ||
		store.journaled == nil || *store.journaled != rc.Journal {
		t.Fatalf("catching up: %v, applied %+v, journal %v", err, store.applied, store.journaled)
	}

	for name, c := range map[string]struct {
		store  *fakeStore
		portal *fakePortal
		want   error
	}{
		"manual expense": {&fakeStore{}, &fakePortal{}, ErrNotAReceipt},
		"unknown":        {&fakeStore{err: repositories.ErrNotFound}, &fakePortal{}, ErrNotFound},
		"portal down":    {&fakeStore{link: link}, &fakePortal{err: ErrPortalUnavailable}, ErrPortalUnavailable},
		"not on portal":  {&fakeStore{link: link}, &fakePortal{err: ErrReceiptNotFound}, ErrReceiptNotFound},
	} {
		if err := New(nil, c.store, c.portal, nil, nil, nil).FetchItems(ctx, owner, id); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}

	// On the portal without its items yet: the merchant is stored, and
	// ErrNotReady asks for a retry.
	empty := rc
	empty.Items = nil
	store, portal = &fakeStore{link: link}, &fakePortal{rc: empty}
	err := New(nil, store, portal, nil, nil, nil).FetchItems(ctx, owner, id)
	if !errors.Is(err, ErrNotReady) || store.applied == nil || store.applied.Merchant != "P" || len(store.applied.Items) != 0 {
		t.Fatalf("no items yet: %v, applied %+v", err, store.applied)
	}
}

func TestJournal(t *testing.T) {
	ctx := t.Context()
	household, id := models.NewID(), models.NewID()
	p := validPayload()
	link, rc := p.link(), p.receipt()
	rc.Journal = "=== ФИСКАЛНИ РАЧУН ===\n=== КРАЈ ФИСКАЛНОГ РАЧУНА ==="

	// Stored: the portal isn't asked.
	store, portal := &fakeStore{link: link, fetched: true, journal: ptr("stored")}, &fakePortal{rc: rc}
	if journal, got, err := New(nil, store, portal, nil, nil, nil).Journal(ctx, household, id); err != nil || journal != "stored" || got != link || portal.calls != 0 {
		t.Fatalf("stored: %q, %q, %v, %d calls", journal, got, err, portal.calls)
	}

	// Not stored yet: from the portal, and stored for next time once the
	// items are (FetchItems stores it with them otherwise).
	for _, fetched := range []bool{false, true} {
		store := &fakeStore{link: link, fetched: fetched}
		journal, got, err := New(nil, store, &fakePortal{rc: rc}, nil, nil, nil).Journal(ctx, household, id)
		if err != nil || journal != rc.Journal || got != link || (store.journaled != nil) != fetched {
			t.Fatalf("fetched %v: %q, %q, %v, stored %v", fetched, journal, got, err, store.journaled)
		}
	}

	// The portal's answer must be this receipt's.
	other := rc
	other.Total++
	if _, _, err := New(nil, &fakeStore{link: link}, &fakePortal{rc: other}, nil, nil, nil).Journal(ctx, household, id); !errors.Is(err, ErrInvalidReceipt) {
		t.Errorf("another receipt: %v", err)
	}

	bare := rc
	bare.Journal = ""
	for name, c := range map[string]struct {
		store  *fakeStore
		portal *fakePortal
		want   error
	}{
		"manual expense": {&fakeStore{}, &fakePortal{}, ErrNotAReceipt},
		"unknown":        {&fakeStore{err: repositories.ErrNotFound}, &fakePortal{}, ErrNotFound},
		"portal down":    {&fakeStore{link: link}, &fakePortal{err: ErrPortalUnavailable}, ErrPortalUnavailable},
		"not on portal":  {&fakeStore{link: link}, &fakePortal{err: ErrReceiptNotFound}, ErrReceiptNotFound},
		"no text":        {&fakeStore{link: link}, &fakePortal{rc: bare}, ErrNoJournal},
	} {
		if _, _, err := New(nil, c.store, c.portal, nil, nil, nil).Journal(ctx, household, id); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// scriptedFetcher answers each expense's attempts from a script; the last
// answer repeats.
type scriptedFetcher struct {
	mu      sync.Mutex
	script  map[pgtype.UUID][]error
	calls   map[pgtype.UUID]int
	done    chan pgtype.UUID
	blocked chan struct{} // if set, FetchItems waits for it or ctx
}

func newScripted() *scriptedFetcher {
	return &scriptedFetcher{script: map[pgtype.UUID][]error{}, calls: map[pgtype.UUID]int{}, done: make(chan pgtype.UUID, 64)}
}

func (f *scriptedFetcher) FetchItems(ctx context.Context, _, id pgtype.UUID) error {
	if f.blocked != nil {
		select {
		case <-f.blocked:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	f.mu.Lock()
	n := f.calls[id]
	f.calls[id]++
	answers := f.script[id]
	f.mu.Unlock()

	var err error
	if len(answers) > 0 {
		err = answers[min(n, len(answers)-1)]
	}

	f.done <- id

	return err
}

func (f *scriptedFetcher) callsFor(id pgtype.UUID) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls[id]
}

type fakePending struct{ refs []models.ReceiptRef }

func (f fakePending) PendingReceipts(context.Context, int) ([]models.ReceiptRef, error) {
	return f.refs, nil
}

func testConfig() JobsConfig {
	cfg := DefaultJobsConfig()
	cfg.RetryBase = time.Millisecond
	cfg.SweepInterval = time.Hour
	cfg.WaitRetries = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}

	return cfg
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func ref() models.ReceiptRef {
	return models.ReceiptRef{HouseholdID: models.NewID(), ExpenseID: models.NewID()}
}

// fresh is a receipt imported in a minute: within the quick retries'
// window (a few milliseconds in testConfig) however slow the test runs.
func fresh() models.ReceiptRef { return refAt(time.Now().Add(time.Minute)) }

// refAt is a receipt imported at t (its UUIDv7 says so).
func refAt(t time.Time) models.ReceiptRef {
	r := ref()
	ms := uint64(t.UnixMilli())
	for i := range 6 {
		r.ExpenseID.Bytes[i] = byte(ms >> (8 * (5 - i)))
	}

	return r
}

func waitCalls(t *testing.T, f *scriptedFetcher, n int) {
	t.Helper()

	for range n {
		select {
		case <-f.done:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for jobs")
		}
	}
}

func TestJobsRetryThenSucceed(t *testing.T) {
	f := newScripted()
	r := ref()
	f.script[r.ExpenseID] = []error{ErrPortalUnavailable, ErrPortalUnavailable, nil}

	jobs := NewJobs(f, fakePending{}, testConfig(), quiet())
	jobs.Start()
	defer jobs.Close()

	if !jobs.Enqueue(r) {
		t.Fatal("not queued")
	}

	waitCalls(t, f, 3)
	if got := f.callsFor(r.ExpenseID); got != 3 {
		t.Fatalf("%d attempts, want 3", got)
	}
}

func TestJobsGiveUpAfterMaxAttempts(t *testing.T) {
	f := newScripted()
	r := ref()
	f.script[r.ExpenseID] = []error{ErrPortalUnavailable}

	cfg := testConfig()
	cfg.MaxAttempts = 3
	jobs := NewJobs(f, fakePending{}, cfg, quiet())
	jobs.Start()
	defer jobs.Close()

	jobs.Enqueue(r)
	waitCalls(t, f, 3)
	time.Sleep(50 * time.Millisecond)

	if got := f.callsFor(r.ExpenseID); got != 3 {
		t.Fatalf("%d attempts, want 3", got)
	}

	// Not a permanent failure: it can be queued again (e.g. by a sweep).
	if !jobs.Enqueue(r) {
		t.Fatal("could not queue again after running out of attempts")
	}
}

func TestJobsPermanentFailureIsSkipped(t *testing.T) {
	f := newScripted()
	r := ref()
	f.script[r.ExpenseID] = []error{ErrInvalidReceipt}

	jobs := NewJobs(f, fakePending{}, testConfig(), quiet())
	jobs.Start()
	defer jobs.Close()

	jobs.Enqueue(r)
	waitCalls(t, f, 1)
	time.Sleep(20 * time.Millisecond)

	if jobs.Enqueue(r) {
		t.Fatal("a permanently failed receipt was queued again")
	}

	if got := f.callsFor(r.ExpenseID); got != 1 {
		t.Fatalf("%d attempts, want 1 (no retry)", got)
	}
}

func TestJobsStartSweepsPending(t *testing.T) {
	f := newScripted()
	refs := []models.ReceiptRef{ref(), ref(), ref()}

	jobs := NewJobs(f, fakePending{refs: refs}, testConfig(), quiet())
	jobs.Start()
	defer jobs.Close()

	waitCalls(t, f, len(refs))
	for _, r := range refs {
		if f.callsFor(r.ExpenseID) != 1 {
			t.Fatalf("pending receipt %v not fetched once", r.ExpenseID)
		}
	}
}

func TestJobsDeduplicateAndFullQueue(t *testing.T) {
	f := newScripted()
	cfg := testConfig()
	cfg.QueueSize = 2

	// Not started: jobs stay in the queue.
	jobs := NewJobs(f, fakePending{}, cfg, quiet())
	defer jobs.Close()

	a, b, c := ref(), ref(), ref()
	if !jobs.Enqueue(a) || jobs.Enqueue(a) {
		t.Fatal("duplicate not refused")
	}

	if !jobs.Enqueue(b) {
		t.Fatal("second job refused")
	}

	if jobs.Enqueue(c) {
		t.Fatal("job accepted into a full queue")
	}
}

func TestJobsCloseStopsRunningJobs(t *testing.T) {
	f := newScripted()
	f.blocked = make(chan struct{}) // never released: jobs run until cancelled

	jobs := NewJobs(f, fakePending{}, testConfig(), quiet())
	jobs.Start()
	jobs.Enqueue(ref())
	time.Sleep(20 * time.Millisecond)

	closed := make(chan struct{})
	go func() { _ = jobs.Close(); close(closed) }()

	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not stop a running job")
	}

	if jobs.Enqueue(ref()) {
		t.Fatal("queued after Close")
	}
}

func TestJobsWaitForThePortal(t *testing.T) {
	f := newScripted()
	r := fresh()
	// Not on the portal yet, then on it without its items, then complete.
	f.script[r.ExpenseID] = []error{ErrReceiptNotFound, ErrNotReady, nil}

	jobs := NewJobs(f, fakePending{}, testConfig(), quiet())
	jobs.Start()
	defer jobs.Close()

	jobs.Enqueue(r)
	waitCalls(t, f, 3)

	if got := f.callsFor(r.ExpenseID); got != 3 {
		t.Fatalf("%d attempts, want 3", got)
	}
}

func TestJobsWaitThenLeaveForSweeps(t *testing.T) {
	f := newScripted()
	r := fresh()
	f.script[r.ExpenseID] = []error{ErrNotReady}

	jobs := NewJobs(f, fakePending{}, testConfig(), quiet())
	jobs.Start()
	defer jobs.Close()

	jobs.Enqueue(r)
	waitCalls(t, f, 4) // the first try and three retries
	time.Sleep(20 * time.Millisecond)

	if got := f.callsFor(r.ExpenseID); got != 4 {
		t.Fatalf("%d attempts, want 4", got)
	}

	// Not failed: a sweep queues it again.
	if !jobs.Enqueue(r) {
		t.Fatal("a receipt waiting for the portal can't be queued again")
	}
}

func TestJobsWaitRetriesOnlyWhileFresh(t *testing.T) {
	f := newScripted()
	cfg := testConfig()
	cfg.WaitRetries = []time.Duration{time.Minute}

	// Imported an hour ago: past the quick retries, so only sweeps retry it.
	r := refAt(time.Now().Add(-time.Hour))
	f.script[r.ExpenseID] = []error{ErrReceiptNotFound}

	jobs := NewJobs(f, fakePending{}, cfg, quiet())
	jobs.Start()
	defer jobs.Close()

	jobs.Enqueue(r)
	waitCalls(t, f, 1)
	time.Sleep(20 * time.Millisecond)

	if !jobs.Enqueue(r) {
		t.Fatal("not left for sweeps")
	}
}

func TestJobsWaitGivesUpAfterLimit(t *testing.T) {
	f := newScripted()
	r := refAt(time.Now().Add(-8 * 24 * time.Hour))
	f.script[r.ExpenseID] = []error{ErrReceiptNotFound}

	jobs := NewJobs(f, fakePending{}, testConfig(), quiet())
	jobs.Start()
	defer jobs.Close()

	jobs.Enqueue(r)
	waitCalls(t, f, 1)
	time.Sleep(20 * time.Millisecond)

	if jobs.Enqueue(r) {
		t.Fatal("a receipt off the portal for over a week was queued again")
	}

	if got := f.callsFor(r.ExpenseID); got != 1 {
		t.Fatalf("%d attempts, want 1", got)
	}
}

func TestJobsPauseWhenThePortalAsks(t *testing.T) {
	f := newScripted()
	first, second := ref(), ref()
	// The portal answers the first request with 429 and Retry-After.
	tooMany := fmt.Errorf("%w: %w", ErrPortalUnavailable, &httpclient.StatusError{StatusCode: http.StatusTooManyRequests, RetryAfter: 2 * time.Second})
	f.script[first.ExpenseID] = []error{tooMany, nil}

	cfg := testConfig()
	cfg.Workers = 1
	jobs := NewJobs(f, fakePending{}, cfg, quiet())
	jobs.Start()
	defer jobs.Close()

	jobs.Enqueue(first)
	waitCalls(t, f, 1)
	start := time.Now()

	// Every job waits out the pause, not only the one that was refused.
	jobs.Enqueue(second)
	waitCalls(t, f, 2)

	if waited := time.Since(start); waited < 1500*time.Millisecond {
		t.Fatalf("jobs resumed after %v, want about 2 s", waited)
	}

	if f.callsFor(first.ExpenseID) != 2 || f.callsFor(second.ExpenseID) != 1 {
		t.Fatalf("calls: first %d, second %d", f.callsFor(first.ExpenseID), f.callsFor(second.ExpenseID))
	}
}
