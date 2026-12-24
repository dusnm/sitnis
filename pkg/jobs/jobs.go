// Package jobs keeps, in memory, how the server's background jobs last
// went (when each started and finished, and its error), for the admin
// page, and runs the ones an administrator may start by hand. It is lost
// on restart; what the jobs wrote to the database tells the longer story.
package jobs

import (
	"context"
	"errors"
	"sync"
	"time"
)

var (
	// ErrUnknown means no job has the name.
	ErrUnknown = errors.New("jobs: unknown job")
	// ErrNotRunnable means the job can't be started by hand.
	ErrNotRunnable = errors.New("jobs: this job can't be started by hand")
	// ErrRunning means the job is running already.
	ErrRunning = errors.New("jobs: the job is running")
)

// State is how a job last went.
type State struct {
	Running bool
	// LastStart and LastFinish are zero until it started or finished.
	LastStart, LastFinish time.Time
	// LastError is the last finished run's error; empty when it worked.
	LastError string
	// Runs and Failures count finished runs since the server started.
	Runs, Failures int
	// Runnable is whether Run can start it.
	Runnable bool
}

type job struct {
	State
	run func(context.Context) error
}

// Registry tracks the jobs. The zero value is not usable; use New.
type Registry struct {
	mu   sync.Mutex
	jobs map[string]*job
	now  func() time.Time

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New creates a registry.
func New() *Registry {
	ctx, cancel := context.WithCancel(context.Background())

	return &Registry{jobs: map[string]*job{}, now: time.Now, ctx: ctx, cancel: cancel}
}

func (r *Registry) get(name string) *job {
	j, ok := r.jobs[name]
	if !ok {
		j = &job{}
		r.jobs[name] = j
	}

	return j
}

// Begin records that the job started and returns what to call with its
// outcome when it finishes. A nil Registry records nothing.
func (r *Registry) Begin(name string) func(error) {
	if r == nil {
		return func(error) {}
	}

	r.mu.Lock()
	j := r.get(name)
	j.Running, j.LastStart = true, r.now()
	r.mu.Unlock()

	var once sync.Once

	return func(err error) {
		once.Do(func() {
			r.mu.Lock()
			defer r.mu.Unlock()

			j.Running, j.LastFinish = false, r.now()
			j.Runs++
			j.LastError = ""
			if err != nil {
				j.LastError = err.Error()
				j.Failures++
			}
		})
	}
}

// Runnable lets Run start the job with fn.
func (r *Registry) Runnable(name string, fn func(context.Context) error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	j := r.get(name)
	j.run, j.Runnable = fn, true
}

// Run starts a runnable job in the background, recording it like Begin.
// It refuses one that is running already, however it was started.
func (r *Registry) Run(name string) error {
	r.mu.Lock()
	j, ok := r.jobs[name]
	switch {
	case !ok:
		r.mu.Unlock()
		return ErrUnknown
	case j.run == nil:
		r.mu.Unlock()
		return ErrNotRunnable
	case j.Running:
		r.mu.Unlock()
		return ErrRunning
	case r.ctx.Err() != nil:
		r.mu.Unlock()
		return context.Canceled
	}

	run := j.run
	r.mu.Unlock()

	done := r.Begin(name)
	r.wg.Go(func() { done(run(r.ctx)) })

	return nil
}

// State returns a job's state; the zero State for one that never ran
// and isn't runnable.
func (r *Registry) State(name string) State {
	r.mu.Lock()
	defer r.mu.Unlock()

	if j, ok := r.jobs[name]; ok {
		return j.State
	}

	return State{}
}

// Close cancels the runs Run started and waits for them. It implements
// io.Closer.
func (r *Registry) Close() error {
	r.cancel()
	r.wg.Wait()

	return nil
}

// Runner is a job run that returns a summary, as the schedulers' runners.
type Runner[S any] interface {
	Run(ctx context.Context) (S, error)
}

// Tracked wraps a runner so each run is recorded under name.
type Tracked[S any] struct {
	Runner[S]
	Jobs *Registry
	Name string
}

// Run implements Runner.
func (t Tracked[S]) Run(ctx context.Context) (S, error) {
	done := t.Jobs.Begin(t.Name)
	s, err := t.Runner.Run(ctx)
	done(err)

	return s, err
}
