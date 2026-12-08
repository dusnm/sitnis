package dataexport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	repo "sitnis/pkg/repositories/dataexports"
	"sitnis/pkg/services/email"
	"sitnis/pkg/services/notifications"
)

// BuildTimeout bounds building one export.
const BuildTimeout = 10 * time.Minute

// Start runs the worker in the background: it builds pending exports
// when poked, at start and every Interval (so a restart loses nothing),
// and purges expired ones with their files. It returns at once; Close
// stops it.
func (s *Service) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.started || s.closed {
		return
	}

	s.started = true
	go s.loop()
}

// Poke wakes the worker to build pending exports now.
func (s *Service) Poke() {
	select {
	case s.poke <- struct{}{}:
	default:
	}
}

// Close stops the worker and waits for it. An export being built stays
// pending, to be built after the next start. It implements io.Closer.
func (s *Service) Close() error {
	s.mu.Lock()
	started := s.started
	s.closed = true
	s.mu.Unlock()

	s.cancel()
	if started {
		<-s.done
	}

	return nil
}

func (s *Service) loop() {
	defer close(s.done)

	t := time.NewTicker(s.interval)
	defer t.Stop()

	s.purge()
	s.drain()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.poke:
			s.drain()
		case <-t.C:
			s.purge()
			s.drain()
		}
	}
}

// drain builds pending exports until none is left.
func (s *Service) drain() {
	for s.ctx.Err() == nil {
		if !s.BuildNext(s.ctx) {
			return
		}
	}
}

// BuildNext builds the oldest pending export, and announces it when it
// is ready; false when there was none, or it couldn't be recorded (it
// is tried again later). A failed build is logged and recorded.
func (s *Service) BuildNext(ctx context.Context) bool {
	var stored string
	e, found, err := s.d.Store.Claim(ctx, models.DataExportTTL, func(ctx context.Context, e models.DataExport) (repo.Built, error) {
		ctx, cancel := context.WithTimeout(ctx, BuildTimeout)
		defer cancel()

		b, err := s.build(ctx, e)
		if err == nil {
			stored = b.StorageKey
		}

		return b, err
	})
	if err != nil {
		if stored != "" {
			if derr := s.d.Files.Delete(context.WithoutCancel(ctx), stored); derr != nil {
				s.d.Logger.Warn("deleting an unrecorded export", slog.String("key", stored), slog.Any("error", derr))
			}
		}

		if ctx.Err() == nil {
			s.d.Logger.Error("building a data export", slog.Any("error", err))
		}

		return false
	}

	if !found {
		return false
	}

	attrs := []any{slog.String("user", e.UserID.String()), slog.String("export", e.ID.String())}
	if e.Status != models.DataExportReady {
		s.d.Logger.Error("data export failed", append(attrs, slog.String("error", e.Error))...)
		return true
	}

	s.d.Logger.Info("data export ready", append(attrs, slog.Int64("size", e.Size))...)

	ctx = context.WithoutCancel(ctx)
	if s.d.Notifier != nil {
		s.d.Notifier.DataExportReady(ctx, e)
	}

	s.mail(ctx, e)

	return true
}

// mail queues the "your data is ready" email; failures are logged.
func (s *Service) mail(ctx context.Context, e models.DataExport) {
	if s.d.Mailer == nil || s.d.Users == nil || !s.d.Mailer.Enabled() {
		return
	}

	u, err := s.d.Users.GetByID(ctx, e.UserID)
	if err != nil {
		s.d.Logger.Warn("emailing a data export: reading the user", slog.String("user", e.UserID.String()), slog.Any("error", err))
		return
	}

	m := email.Mail{Kind: models.EmailDataExport, Data: &mailer.DataExportData{
		Expires:  notifications.LongDate(e.ExpiresAt),
		FilesURL: s.d.Mailer.Link("/files#podaci"),
	}}
	if err := s.d.Mailer.Enqueue(ctx, u, m); err != nil && !errors.Is(err, email.ErrDisabled) {
		s.d.Logger.Warn("emailing a data export", slog.String("user", e.UserID.String()), slog.Any("error", err))
	}
}

// purge deletes expired exports and their files.
func (s *Service) purge() {
	ctx, cancel := context.WithTimeout(s.ctx, time.Minute)
	defer cancel()

	keys, err := s.d.Store.Purge(ctx, models.DataExportTTL)
	if err != nil {
		if s.ctx.Err() == nil {
			s.d.Logger.Warn("purging expired data exports", slog.Any("error", err))
		}

		return
	}

	for _, k := range keys {
		if err := s.d.Files.Delete(ctx, k); err != nil {
			s.d.Logger.Warn("deleting an expired data export", slog.String("key", k), slog.Any("error", err))
		}
	}

	if len(keys) > 0 {
		s.d.Logger.Info("purged expired data exports", slog.Int("count", len(keys)))
	}
}

// storageKey is where an export's ZIP is kept.
func storageKey(e models.DataExport) string {
	return fmt.Sprintf("exports/%s/%s.zip", e.UserID.String(), e.ID.String())
}
