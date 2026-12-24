// Package logfile keeps the application log in files of its own, in a
// directory that outlives the container (APP_LOG_DIR), and reads them
// back for the admin page: Docker's log goes with the container on every
// upgrade, and the app can't read it.
//
// A log has a name: the application log is "app", the audit log
// "audit". Its current file is <name>.jsonl, one JSON record (log/slog's
// JSONHandler) a line. When it would grow past MaxBytes it is renamed
// <name>-<UTC time>.jsonl and a new one is started; only the newest Keep
// rotated files are kept, and none older than MaxAge. Both logs hold IP
// addresses and user IDs, so that bounds how long the server keeps them.
package logfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// The logs' names.
const (
	App   = "app"
	Audit = "audit"
)

// Current is the application log's file being written.
const Current = App + suffix

const (
	suffix = ".jsonl"
	// stamp names rotated files; it sorts as it reads.
	stamp = "20060102T150405.000000000Z"
)

// Options bound the files; DefaultOptions gives the defaults.
type Options struct {
	// Name is the log's name (App when empty): its files are
	// <name>.jsonl and <name>-<time>.jsonl.
	Name string
	// MaxBytes is how large a file may grow before it is rotated.
	MaxBytes int64
	// Keep is how many rotated files are kept, besides the current one.
	Keep int
	// MaxAge is how long a rotated file is kept at most, counted from
	// its last write.
	MaxAge time.Duration
}

// DefaultOptions keeps 5 rotated files of up to 10 MiB, for up to 14
// days.
func DefaultOptions() Options {
	return Options{MaxBytes: 10 << 20, Keep: 5, MaxAge: 14 * 24 * time.Hour}
}

// Writer appends to the current file, rotating it as it fills. Give it
// whole records (slog handlers write one record per Write). It is safe
// for concurrent use.
type Writer struct {
	dir  string
	opts Options
	now  func() time.Time

	mu   sync.Mutex
	f    *os.File
	size int64

	stop chan struct{}
	done chan struct{}
}

// Open opens (or creates) the current file in dir, which it creates if
// needed, and deletes rotated files past the limits. Close it on
// shutdown; until then it also deletes files that grow too old, hourly.
func Open(dir string, opts Options) (*Writer, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("log directory: %w", err)
	}

	opts.Name = nameOr(opts.Name)
	w := &Writer{dir: dir, opts: opts, now: time.Now, stop: make(chan struct{}), done: make(chan struct{})}
	if err := w.open(); err != nil {
		return nil, err
	}

	w.prune()
	go w.loop()

	return w, nil
}

func (w *Writer) open() error {
	f, err := os.OpenFile(filepath.Join(w.dir, w.opts.Name+suffix), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o640)
	if err != nil {
		return fmt.Errorf("opening the log file: %w", err)
	}

	st, err := f.Stat()
	if err != nil {
		f.Close()
		return fmt.Errorf("opening the log file: %w", err)
	}

	w.f, w.size = f, st.Size()

	return nil
}

// Write implements io.Writer: it appends p, rotating first when p would
// take the file past MaxBytes.
func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.f == nil {
		return 0, os.ErrClosed
	}

	if w.size > 0 && w.size+int64(len(p)) > w.opts.MaxBytes {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}

	n, err := w.f.Write(p)
	w.size += int64(n)

	return n, err
}

// rotate renames the current file and starts a new one; w.mu is held.
func (w *Writer) rotate() error {
	if err := w.f.Close(); err != nil {
		return err
	}

	w.f = nil
	name := w.opts.Name + "-" + w.now().UTC().Format(stamp) + suffix
	if err := os.Rename(filepath.Join(w.dir, w.opts.Name+suffix), filepath.Join(w.dir, name)); err != nil {
		return errors.Join(fmt.Errorf("rotating the log file: %w", err), w.open())
	}

	if err := w.open(); err != nil {
		return err
	}

	w.prune()

	return nil
}

// prune deletes the rotated files past Keep or MaxAge.
func (w *Writer) prune() {
	files, err := rotated(w.dir, w.opts.Name)
	if err != nil {
		return
	}

	cutoff := w.now().Add(-w.opts.MaxAge)
	for i, name := range files {
		path := filepath.Join(w.dir, name)
		if i >= w.opts.Keep {
			os.Remove(path)
			continue
		}

		if st, err := os.Stat(path); err == nil && st.ModTime().Before(cutoff) {
			os.Remove(path)
		}
	}
}

func (w *Writer) loop() {
	defer close(w.done)

	t := time.NewTicker(time.Hour)
	defer t.Stop()

	for {
		select {
		case <-w.stop:
			return
		case <-t.C:
			w.prune()
		}
	}
}

// Close stops writing. It implements io.Closer.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.f == nil {
		return nil
	}

	close(w.stop)
	<-w.done
	err := w.f.Close()
	w.f = nil

	return err
}

// nameOr is name, or App when empty.
func nameOr(name string) string {
	if name == "" {
		return App
	}

	return name
}

// rotated lists the named log's rotated files in dir, newest first.
func rotated(dir, name string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var names []string
	for _, e := range entries {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasPrefix(n, name+"-") && strings.HasSuffix(n, suffix) {
			names = append(names, n)
		}
	}

	slices.Sort(names)
	slices.Reverse(names)

	return names, nil
}

// files lists the named log's files in dir, newest first: the current
// one, then the rotated ones. A missing directory has none.
func files(dir, name string) ([]string, error) {
	names, err := rotated(dir, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	if _, err := os.Stat(filepath.Join(dir, name+suffix)); err == nil {
		names = append([]string{name + suffix}, names...)
	}

	return names, nil
}
