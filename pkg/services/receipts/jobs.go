package receipts

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/services/httpclient"
)

// Pending lists receipt expenses still waiting for their details;
// *repositories/expenses.Repository implements it.
type Pending interface {
	PendingReceipts(ctx context.Context, limit int) ([]models.ReceiptRef, error)
}

// ItemFetcher fetches one receipt's details; *Service implements it.
type ItemFetcher interface {
	FetchItems(ctx context.Context, householdID, expenseID pgtype.UUID) error
}

// JobsConfig tunes the background jobs; DefaultJobsConfig gives sane
// values.
type JobsConfig struct {
	// Workers is how many receipts are fetched at once; it bounds the
	// load on the portal.
	Workers int
	// QueueSize bounds the in-memory queue. When it's full, Enqueue
	// drops the job and the next sweep picks the receipt up again.
	QueueSize int
	// MaxAttempts is how many times a job is tried while the portal is
	// unavailable before it's left for the next sweep.
	MaxAttempts int
	// RetryBase is the wait before the first retry; it doubles each time.
	RetryBase time.Duration
	// JobTimeout bounds one attempt.
	JobTimeout time.Duration
	// SweepInterval is how often receipts still missing their details
	// are queued again (also at start); SweepBatch caps each sweep.
	SweepInterval time.Duration
	SweepBatch    int
	// WaitRetries are the waits before each retry of a receipt that
	// isn't on the portal yet, or is without its items: most arrive at
	// once, late ones within minutes. After the last one, sweeps retry it.
	WaitRetries []time.Duration
	// WaitLimit is how long after its import a receipt may stay off the
	// portal; after that it's skipped until the next restart.
	WaitLimit time.Duration
	// ThrottlePause is how long every job waits after the portal answers
	// 429 Too Many Requests without a Retry-After. With one, its wait
	// is used instead.
	ThrottlePause time.Duration
}

// DefaultJobsConfig returns gentle defaults: two workers; retries after
// 30 s, 1, 2 and 4 minutes while the portal is down; for a receipt not on
// it yet, retries over its first quarter of an hour (from 15 s apart to
// 5 minutes), then every sweep, 10 minutes apart, for up to a week.
func DefaultJobsConfig() JobsConfig {
	return JobsConfig{
		Workers:       2,
		QueueSize:     256,
		MaxAttempts:   5,
		RetryBase:     30 * time.Second,
		JobTimeout:    30 * time.Second,
		SweepInterval: 10 * time.Minute,
		SweepBatch:    500,
		WaitRetries: []time.Duration{
			15 * time.Second, 30 * time.Second, 45 * time.Second, time.Minute, time.Minute,
			2 * time.Minute, 2 * time.Minute, 3 * time.Minute, 5 * time.Minute,
		},
		WaitLimit:     7 * 24 * time.Hour,
		ThrottlePause: time.Minute,
	}
}

type job struct {
	ref models.ReceiptRef
	// attempt counts tries while the portal is unavailable, waits those
	// while the receipt isn't on it yet.
	attempt int
	waits   int
}

// Jobs fetches receipt details in the background. The queue lives in
// memory; the database is the record of what's left to do (receipt
// expenses without items), so a restart loses nothing: the first sweep
// queues the rest again.
//
// A job that fails because the portal is unavailable is retried with
// backoff. When the portal asks to slow down (429 Too Many Requests, or
// a Retry-After), every job pauses for as long as it asks, or for
// ThrottlePause. One for a receipt the portal doesn't have yet, or has without
// its items, is retried on WaitRetries, then by sweeps until WaitLimit.
// One that fails for good (a QR link that doesn't decode, an answer that
// doesn't match the QR code, or a receipt still not on the portal after
// WaitLimit) is logged and skipped until the next restart, so it doesn't
// hammer the portal.
type Jobs struct {
	fetcher ItemFetcher
	pending Pending
	cfg     JobsConfig
	logger  *slog.Logger

	queue  chan job
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu sync.Mutex
	// active holds expenses queued, running or waiting for a retry.
	active map[pgtype.UUID]bool
	// failed holds expenses that failed for good, skipped by sweeps.
	failed  map[pgtype.UUID]bool
	timers  map[*time.Timer]bool
	started bool
	closed  bool
	// pausedUntil holds every job back after the portal asked for a
	// pause (429, or a Retry-After).
	pausedUntil time.Time
}

// NewJobs creates the jobs; Start runs them.
func NewJobs(fetcher ItemFetcher, pending Pending, cfg JobsConfig, logger *slog.Logger) *Jobs {
	ctx, cancel := context.WithCancel(context.Background())

	return &Jobs{
		fetcher: fetcher,
		pending: pending,
		cfg:     cfg,
		logger:  logger.With("component", "receipt-jobs"),
		queue:   make(chan job, cfg.QueueSize),
		ctx:     ctx,
		cancel:  cancel,
		active:  map[pgtype.UUID]bool{},
		failed:  map[pgtype.UUID]bool{},
		timers:  map[*time.Timer]bool{},
	}
}

// Start runs the workers and the sweeper, beginning with a sweep. It
// returns at once; Close stops everything.
func (j *Jobs) Start() {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.started || j.closed {
		return
	}

	j.started = true

	for range j.cfg.Workers {
		j.wg.Go(j.work)
	}

	j.wg.Go(j.sweeper)
}

// Enqueue queues fetching an expense's receipt details, e.g. right after
// it was imported. It reports false when the expense is already queued,
// failed for good, or the queue is full (a later sweep retries it).
func (j *Jobs) Enqueue(ref models.ReceiptRef) bool {
	return j.push(job{ref: ref}, false)
}

// push queues a job. A retry is already marked active.
func (j *Jobs) push(jb job, retry bool) bool {
	j.mu.Lock()
	defer j.mu.Unlock()

	id := jb.ref.ExpenseID
	if j.closed || (!retry && (j.active[id] || j.failed[id])) {
		return false
	}

	select {
	case j.queue <- jb:
		j.active[id] = true
		return true
	default:
		delete(j.active, id)
		j.logger.Warn("receipt queue full; the next sweep will retry", slog.String("expense", id.String()))

		return false
	}
}

func (j *Jobs) work() {
	for {
		select {
		case <-j.ctx.Done():
			return
		case jb := <-j.queue:
			if !j.waitForPortal() {
				j.done(jb.ref.ExpenseID, false)
				return
			}

			j.run(jb)
		}
	}
}

// waitForPortal waits out a pause the portal asked for; false when the
// jobs stop meanwhile.
func (j *Jobs) waitForPortal() bool {
	for {
		j.mu.Lock()
		wait := time.Until(j.pausedUntil)
		j.mu.Unlock()

		if wait <= 0 {
			return true
		}

		timer := time.NewTimer(wait)
		select {
		case <-j.ctx.Done():
			timer.Stop()
			return false
		case <-timer.C:
		}
	}
}

// throttle pauses every job when the portal asks for it: a 429, or a
// Retry-After on another answer. It returns the pause, zero for none.
func (j *Jobs) throttle(err error) time.Duration {
	wait, ok := httpclient.RetryAfter(err)
	if !ok {
		return 0
	}

	if wait <= 0 {
		wait = j.cfg.ThrottlePause
	}

	j.mu.Lock()
	if until := time.Now().Add(wait); until.After(j.pausedUntil) {
		j.pausedUntil = until
	}
	j.mu.Unlock()

	j.logger.Warn("the portal asked to slow down; pausing receipt fetching", slog.Duration("for", wait))

	return wait
}

func (j *Jobs) run(jb job) {
	ctx, cancel := context.WithTimeout(j.ctx, j.cfg.JobTimeout)
	err := j.fetcher.FetchItems(ctx, jb.ref.HouseholdID, jb.ref.ExpenseID)
	cancel()

	id := jb.ref.ExpenseID
	attrs := []any{slog.String("expense", id.String()), slog.Int("attempt", jb.attempt+1)}

	switch {
	case err == nil:
		j.done(id, false)
		j.logger.Info("receipt details fetched", attrs...)
	case j.ctx.Err() != nil:
		// Shutting down: the next start's sweep picks it up again.
		j.done(id, false)
	case errors.Is(err, ErrPortalUnavailable) && jb.attempt+1 < j.cfg.MaxAttempts:
		delay := max(j.cfg.RetryBase<<jb.attempt, j.throttle(err))
		j.logger.Warn("portal unavailable; retrying", append(attrs, slog.Duration("in", delay), slog.Any("error", err))...)
		j.retryAfter(job{ref: jb.ref, attempt: jb.attempt + 1, waits: jb.waits}, delay)
	case errors.Is(err, ErrReceiptNotFound) || errors.Is(err, ErrNotReady):
		j.wait(jb, err, attrs)
	case errors.Is(err, ErrNotFound):
		// Deleted, or moved with its owner to another household: the
		// next sweep finds it again if it still waits for its items.
		j.done(id, false)
		j.logger.Info("receipt expense not found in its household; left for the next sweep", attrs...)
	case errors.Is(err, ErrPortalUnavailable):
		// Out of attempts for now; not a permanent failure, so the next
		// sweep tries again.
		j.throttle(err)
		j.done(id, false)
		j.logger.Warn("portal still unavailable; leaving it for the next sweep", append(attrs, slog.Any("error", err))...)
	default:
		j.done(id, true)
		j.logger.Error("receipt details can't be fetched; skipped until restart", append(attrs, slog.Any("error", err))...)
	}
}

// wait handles a receipt that isn't on the portal yet, or is without its
// items: retried soon while it's fresh (WaitRetries, counted from its
// import, so a sweep doesn't start them over), then left for sweeps,
// until WaitLimit.
func (j *Jobs) wait(jb job, err error, attrs []any) {
	id := jb.ref.ExpenseID
	made, known := models.IDTime(id)
	age := time.Since(made)

	if known && age > j.cfg.WaitLimit {
		j.done(id, true)
		j.logger.Error("receipt still not on the portal; skipped until restart", append(attrs, slog.Any("error", err))...)

		return
	}

	var window time.Duration
	for _, d := range j.cfg.WaitRetries {
		window += d
	}

	if jb.waits < len(j.cfg.WaitRetries) && (!known || age < window) {
		delay := j.cfg.WaitRetries[jb.waits]
		j.logger.Info("receipt not on the portal yet; retrying", append(attrs, slog.Duration("in", delay), slog.Any("error", err))...)
		j.retryAfter(job{ref: jb.ref, attempt: jb.attempt, waits: jb.waits + 1}, delay)

		return
	}

	j.done(id, false)
	j.logger.Info("receipt still not on the portal; leaving it for the next sweep", append(attrs, slog.Any("error", err))...)
}

// done marks a job finished; permanently failed ones are skipped by sweeps.
func (j *Jobs) done(id pgtype.UUID, failed bool) {
	j.mu.Lock()
	defer j.mu.Unlock()

	delete(j.active, id)
	if failed {
		j.failed[id] = true
	}
}

func (j *Jobs) retryAfter(jb job, delay time.Duration) {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.closed {
		delete(j.active, jb.ref.ExpenseID)
		return
	}

	var t *time.Timer
	t = time.AfterFunc(delay, func() {
		j.mu.Lock()
		delete(j.timers, t)
		j.mu.Unlock()

		j.push(jb, true)
	})
	j.timers[t] = true
}

func (j *Jobs) sweeper() {
	j.sweep()

	ticker := time.NewTicker(j.cfg.SweepInterval)
	defer ticker.Stop()

	for {
		select {
		case <-j.ctx.Done():
			return
		case <-ticker.C:
			j.sweep()
		}
	}
}

// sweep queues receipts still missing their details.
func (j *Jobs) sweep() {
	refs, err := j.pending.PendingReceipts(j.ctx, j.cfg.SweepBatch)
	if err != nil {
		if j.ctx.Err() == nil {
			j.logger.Error("listing pending receipts", slog.Any("error", err))
		}

		return
	}

	queued := 0
	for _, ref := range refs {
		if j.Enqueue(ref) {
			queued++
		}
	}

	if queued > 0 {
		j.logger.Info("queued pending receipts", slog.Int("count", queued))
	}
}

// Close stops the workers, the sweeper and pending retries, and waits for
// running jobs to stop. Unfinished receipts are picked up after the next
// start. It implements io.Closer.
func (j *Jobs) Close() error {
	j.mu.Lock()
	j.closed = true
	for t := range j.timers {
		t.Stop()
	}
	j.timers = map[*time.Timer]bool{}
	j.mu.Unlock()

	j.cancel()
	j.wg.Wait()

	return nil
}
