package email

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"path"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	emailrepo "sitnis/pkg/repositories/email"
	"sitnis/pkg/storage"
)

// WorkerConfig tunes the worker; DefaultWorkerConfig gives the defaults.
type WorkerConfig struct {
	// Interval is how often due mail is looked for without a poke.
	Interval time.Duration
	// Batch is how many mails one claim takes.
	Batch int
	// Lease is how long claimed mail is kept from other workers. It must
	// cover sending a whole batch (Batch × SendTimeout at worst); mail
	// still unsent when it runs out may be taken by another worker.
	Lease time.Duration
	// Backoff are the waits before each retry after a temporary failure;
	// after the last retry fails too, the mail is given up on.
	Backoff []time.Duration
	// SendTimeout caps one delivery.
	SendTimeout time.Duration
	// MaxAttachment is the largest attachment sent; a larger one is left
	// out (the mail links to the app anyway).
	MaxAttachment int64
}

// DefaultWorkerConfig looks every minute, sends 10 at a time, and retries
// after 1 m, 5 m, 30 m, 2 h, 6 h and 12 h (seven attempts over about 21
// hours).
func DefaultWorkerConfig() WorkerConfig {
	return WorkerConfig{
		Interval: time.Minute,
		Batch:    10,
		Lease:    15 * time.Minute,
		Backoff: []time.Duration{
			time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour, 12 * time.Hour,
		},
		SendTimeout:   time.Minute,
		MaxAttachment: 10 << 20,
	}
}

// Worker sends the outbox's due mail in the background. Several servers
// may run one: each claims its own rows. Start it once; Close stops it.
type Worker struct {
	svc    *Service
	cfg    WorkerConfig
	logger *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	start  sync.Once
}

// NewWorker creates a worker sending svc's mail.
func NewWorker(svc *Service, cfg WorkerConfig, logger *slog.Logger) *Worker {
	ctx, cancel := context.WithCancel(context.Background())
	if logger == nil {
		logger = svc.d.Logger
	}

	return &Worker{svc: svc, cfg: cfg, logger: logger.With("component", "email"), ctx: ctx, cancel: cancel}
}

// Start sends due mail in the background, beginning at once, and
// returns. It does nothing while email is off, or after Close.
func (w *Worker) Start() {
	if !w.svc.Enabled() || w.ctx.Err() != nil {
		return
	}

	w.start.Do(func() { w.wg.Go(w.loop) })
}

// Close stops the worker, waiting for a mail being sent; claimed mail it
// didn't get to is given back. It implements io.Closer and may be called
// more than once.
func (w *Worker) Close() error {
	w.cancel()
	w.wg.Wait()

	return nil
}

func (w *Worker) loop() {
	ticker := time.NewTicker(w.cfg.Interval)
	defer ticker.Stop()

	for {
		w.RunOnce()

		select {
		case <-w.ctx.Done():
			return
		case <-ticker.C:
		case <-w.svc.poke:
		}
	}
}

// RunOnce sends what's due now, batch by batch, until nothing is left or
// the worker is closed. The loop calls it; tests and the CLI may too.
func (w *Worker) RunOnce() {
	for w.ctx.Err() == nil {
		batch, err := w.svc.d.Store.Claim(w.ctx, w.svc.d.Now(), w.cfg.Lease, w.cfg.Batch)
		if err != nil {
			if w.ctx.Err() == nil {
				w.logger.Error("claiming due email", slog.Any("error", err))
			}

			return
		}

		for i, q := range batch {
			if w.ctx.Err() != nil {
				w.release(batch[i:])
				return
			}

			w.send(q)
		}

		if len(batch) < w.cfg.Batch {
			return
		}
	}
}

// release gives back claimed mail that wasn't tried.
func (w *Worker) release(rest []emailrepo.Queued) {
	ids := make([]pgtype.UUID, len(rest))
	for i, q := range rest {
		ids[i] = q.ID
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := w.svc.d.Store.Release(ctx, ids, w.svc.d.Now()); err != nil {
		w.logger.Warn("giving back claimed email", slog.Any("error", err))
	}
}

// send tries one claimed mail and records the outcome. It runs on its own
// context, so Close waits for it rather than cutting it off.
func (w *Worker) send(q emailrepo.Queued) {
	ctx, cancel := context.WithTimeout(context.Background(), w.cfg.SendTimeout+10*time.Second)
	defer cancel()

	d := w.svc.d
	log := w.logger.With(slog.String("mail", q.ID.String()), slog.String("kind", string(q.Kind)),
		slog.String("user", q.UserID.String()))

	if q.TokenID.Valid {
		ok, err := d.Store.TokenUsable(ctx, q.TokenID, d.Now())
		if err != nil {
			// The lease runs out and it's tried again.
			log.Error("checking the mail's link", slog.Any("error", err))
			return
		}

		if !ok {
			log.Warn("not sending mail: its link expired or was used")
			w.record(log, d.Store.MarkFailed(ctx, q.ID, q.Attempts, d.Now(), errLinkExpired.Error()))

			return
		}
	}

	// Every attempt builds the same email: the date it was queued, and the
	// outbox row's UUIDv7 as its Message-ID and in its idempotency key, so
	// a retry after a lost reply isn't delivered twice.
	date := q.CreatedAt
	if date.IsZero() {
		date = d.Now()
	}

	msg := mailer.Message{
		From: d.From, To: mailer.Address{Address: q.To}, Subject: q.Subject, Text: q.Text, HTML: q.HTML,
		UnsubscribeURL: q.UnsubscribeURL, Date: date, Inline: mailer.InlineFor(q.HTML),
		ID: q.ID.String(), IdempotencyKey: idempotencyKey(q.Kind, q.ID),
	}

	if q.AttachmentKey != "" {
		a, err := w.attachment(ctx, q)
		switch {
		case errors.Is(err, storage.ErrNotFound) || errors.Is(err, errTooLarge):
			// The mail still links to the app; its text may say the
			// file is attached, which beats not sending it.
			log.Warn("sending mail without its attachment", slog.Any("error", err))
		case err != nil:
			w.retry(ctx, log, q, fmt.Errorf("reading the attachment: %w", err))
			return
		default:
			msg.Attachments = []mailer.Attachment{a}
		}
	}

	raw, err := d.Build(msg)
	if err != nil {
		w.fail(ctx, log, q, q.Attempts, fmt.Errorf("building the message: %w", err))
		return
	}

	sendCtx, cancelSend := context.WithTimeout(ctx, w.cfg.SendTimeout)
	err = d.Sender.Send(sendCtx, d.From.Address, q.To, raw)
	cancelSend()

	switch {
	case err == nil:
		w.record(log, d.Store.MarkSent(ctx, q.ID, d.Now()))
	case errors.Is(err, mailer.ErrPermanent):
		w.fail(ctx, log, q, q.Attempts+1, err)
	default:
		w.retry(ctx, log, q, err)
	}
}

// retry records a temporary failure: the mail is tried again after the
// next backoff, or given up on after the last.
func (w *Worker) retry(ctx context.Context, log *slog.Logger, q emailrepo.Queued, cause error) {
	attempts := q.Attempts + 1
	if attempts > len(w.cfg.Backoff) {
		w.fail(ctx, log, q, attempts, cause)
		return
	}

	next := w.svc.d.Now().Add(w.cfg.Backoff[attempts-1])
	log.Warn("mail not sent; will retry", slog.Int("attempts", attempts), slog.Time("next", next),
		slog.Any("error", cause))
	w.record(log, w.svc.d.Store.MarkRetry(ctx, q.ID, attempts, next, cause.Error()))
}

func (w *Worker) fail(ctx context.Context, log *slog.Logger, q emailrepo.Queued, attempts int, cause error) {
	log.Warn("mail not sent; giving up", slog.Int("attempts", attempts), slog.Any("error", cause))
	w.record(log, w.svc.d.Store.MarkFailed(ctx, q.ID, attempts, w.svc.d.Now(), cause.Error()))
}

func (w *Worker) record(log *slog.Logger, err error) {
	if err != nil {
		log.Error("recording the mail's outcome", slog.Any("error", err))
	}
}

var errTooLarge = errors.New("attachment too large")

// attachment reads a mail's attachment from file storage.
func (w *Worker) attachment(ctx context.Context, q emailrepo.Queued) (mailer.Attachment, error) {
	files := w.svc.d.Files
	if files == nil {
		return mailer.Attachment{}, storage.ErrNotFound
	}

	r, info, err := files.Get(ctx, q.AttachmentKey)
	if err != nil {
		return mailer.Attachment{}, err
	}
	defer r.Close()

	limit := w.cfg.MaxAttachment
	if limit <= 0 {
		limit = 10 << 20
	}

	if info.Size > limit {
		return mailer.Attachment{}, errTooLarge
	}

	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return mailer.Attachment{}, err
	}

	if int64(len(data)) > limit {
		return mailer.Attachment{}, errTooLarge
	}

	// Storage that doesn't know a file's type says octet-stream; the
	// name's extension (sitnis-2026-11.pdf) knows better.
	ct := info.ContentType
	if ct == "" || ct == "application/octet-stream" {
		if byExt := mime.TypeByExtension(path.Ext(q.AttachmentName)); byExt != "" {
			ct = byExt
		}
	}

	if ct == "" {
		ct = "application/octet-stream"
	}

	return mailer.Attachment{Name: q.AttachmentName, ContentType: ct, Data: data}, nil
}

// idempotencyKey is <kind>/<outbox ID>, e.g. verify/0193…: Resend's
// suggested <event-type>/<entity-id> form. Empty without an ID.
func idempotencyKey(kind models.EmailKind, id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}

	return string(kind) + "/" + id.String()
}
