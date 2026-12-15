package subscriptions

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"sitnis/pkg/models"
	"sitnis/pkg/storage"
)

// IconTimeout bounds fetching and storing one icon.
const IconTimeout = 20 * time.Second

// iconInterval is how often the worker looks for pending icons it wasn't
// woken for: ones left pending by a restart.
const iconInterval = 10 * time.Minute

// Fetcher fetches a website's icon as a PNG; *favicon.Fetcher implements
// it.
type Fetcher interface {
	Fetch(ctx context.Context, site string) ([]byte, error)
}

// Icons fetches subscriptions' icons from their websites in the
// background: when woken (Poke), at start and every few minutes, so a
// restart loses nothing. A fetched icon is stored, and the subscription's
// icon becomes ready; one that can't be fetched becomes failed, and
// clients show a globe instead.
type Icons struct {
	store  Store
	files  storage.Storage
	fetch  Fetcher
	logger *slog.Logger

	ctx      context.Context
	cancel   context.CancelFunc
	poke     chan struct{}
	done     chan struct{}
	interval time.Duration

	mu      sync.Mutex
	started bool
	closed  bool
}

// NewIcons creates the worker.
func NewIcons(store Store, files storage.Storage, fetch Fetcher, logger *slog.Logger) *Icons {
	ctx, cancel := context.WithCancel(context.Background())

	return &Icons{
		store: store, files: files, fetch: fetch, logger: logger.With("component", "subscription-icons"),
		ctx: ctx, cancel: cancel, poke: make(chan struct{}, 1), done: make(chan struct{}), interval: iconInterval,
	}
}

// Start runs the worker in the background and returns at once; Close
// stops it.
func (w *Icons) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.started || w.closed {
		return
	}

	w.started = true
	go w.loop()
}

// Poke wakes the worker to fetch pending icons now.
func (w *Icons) Poke() {
	select {
	case w.poke <- struct{}{}:
	default:
	}
}

// Close stops the worker and waits for it. An icon being fetched stays
// pending, to be fetched after the next start. It implements io.Closer.
func (w *Icons) Close() error {
	w.mu.Lock()
	started := w.started
	w.closed = true
	w.mu.Unlock()

	w.cancel()
	if started {
		<-w.done
	}

	return nil
}

func (w *Icons) loop() {
	defer close(w.done)

	t := time.NewTicker(w.interval)
	defer t.Stop()

	w.drain()
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-w.poke:
			w.drain()
		case <-t.C:
			w.drain()
		}
	}
}

// drain fetches pending icons until none is left.
func (w *Icons) drain() {
	for w.ctx.Err() == nil {
		if !w.FetchNext(w.ctx) {
			return
		}
	}
}

// iconKey is where a subscription's icon is stored; each fetch gets a new
// key, so clients' cached copies of the old one never show.
func iconKey(sub models.Subscription) string {
	return fmt.Sprintf("households/%s/subscriptions/%s/icon-%s.png", sub.HouseholdID, sub.ID, models.NewID())
}

// FetchNext fetches the icon of the subscription waiting longest for one
// and records how it went; false when none was waiting, or it couldn't be
// recorded (it is tried again later). A website changed or removed in the
// meantime keeps its own state, and the icon fetched for the old one is
// thrown away.
func (w *Icons) FetchNext(ctx context.Context) bool {
	sub, ok, err := w.store.PendingIcon(ctx)
	if err != nil {
		w.logger.Error("finding icons to fetch", slog.Any("error", err))
		return false
	}

	if !ok {
		return false
	}

	key := w.fetchAndStore(ctx, sub)
	if ctx.Err() != nil {
		// Stopping: leave it pending for the next start.
		w.remove(key)
		return false
	}

	stored, err := w.store.SetIcon(ctx, sub.ID, sub.Website, key)
	if err != nil {
		w.logger.Error("recording an icon", slog.String("subscription", sub.ID.String()), slog.Any("error", err))
		w.remove(key)

		return false
	}

	if !stored {
		w.remove(key)
	}

	return true
}

// fetchAndStore fetches sub's icon and stores it, returning its key; ""
// when it couldn't be fetched or stored.
func (w *Icons) fetchAndStore(ctx context.Context, sub models.Subscription) string {
	ctx, cancel := context.WithTimeout(ctx, IconTimeout)
	defer cancel()

	png, err := w.fetch.Fetch(ctx, sub.Website)
	if err != nil {
		w.logger.Info("no icon for a subscription", slog.String("subscription", sub.ID.String()),
			slog.String("website", sub.Website), slog.Any("error", err))

		return ""
	}

	key := iconKey(sub)
	if err := w.files.Put(ctx, key, bytes.NewReader(png), storage.Info{ContentType: "image/png", Size: int64(len(png))}); err != nil {
		w.logger.Error("storing an icon", slog.String("subscription", sub.ID.String()), slog.Any("error", err))
		return ""
	}

	return key
}

func (w *Icons) remove(key string) {
	if key == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := w.files.Delete(ctx, key); err != nil {
		w.logger.Warn("deleting an icon", slog.String("key", key), slog.Any("error", err))
	}
}
