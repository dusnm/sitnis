package dataexport

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	repo "sitnis/pkg/repositories/dataexports"
	"sitnis/pkg/services/email"
	"sitnis/pkg/storage"
)

// Store keeps the exports and reads the data they hold;
// *repositories/dataexports.Repository implements it.
type Store interface {
	Request(ctx context.Context, userID pgtype.UUID, interval time.Duration) (models.DataExport, bool, error)
	List(ctx context.Context, userID pgtype.UUID) ([]models.DataExport, error)
	Get(ctx context.Context, userID, id pgtype.UUID) (models.DataExport, error)
	Claim(ctx context.Context, ttl time.Duration, build func(ctx context.Context, e models.DataExport) (repo.Built, error)) (models.DataExport, bool, error)
	Purge(ctx context.Context, ttl time.Duration) ([]string, error)
	Data(ctx context.Context, userID pgtype.UUID) (repo.Data, error)
}

// Notifier announces a ready export in the user's inbox and browsers;
// *services/notifications.Service implements it.
type Notifier interface {
	DataExportReady(ctx context.Context, e models.DataExport)
}

// Users reads a user, to email them; *repositories/users.Repository
// implements it.
type Users interface {
	GetByID(ctx context.Context, id pgtype.UUID) (models.User, error)
}

// Interval is how often the worker looks for exports left pending (by a
// restart, or another server's request) and purges expired ones.
const Interval = 5 * time.Minute

// Deps are the service's collaborators.
type Deps struct {
	Store    Store
	Files    storage.Storage
	Notifier Notifier
	// Mailer emails the user when their export is ready, with Users to
	// read them; nil, or not Enabled, sends none.
	Mailer email.Enqueuer
	Users  Users
	// Location is the time zone file names and README dates are in
	// (Belgrade).
	Location *time.Location
	Logger   *slog.Logger
}

// Service takes requests for exports, builds them in the background
// (Start, Close) and serves them.
type Service struct {
	d   Deps
	now func() time.Time
	// interval is how often the worker runs without being poked.
	interval time.Duration

	poke   chan struct{}
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	started bool
	closed  bool
	done    chan struct{}
}

// New creates the service; Start runs its worker.
func New(d Deps) *Service {
	if d.Location == nil {
		d.Location = time.UTC
	}

	d.Logger = d.Logger.With("component", "data-exports")
	ctx, cancel := context.WithCancel(context.Background())

	return &Service{
		d: d, now: time.Now, interval: Interval,
		poke: make(chan struct{}, 1), ctx: ctx, cancel: cancel, done: make(chan struct{}),
	}
}

// Request asks for a copy of the user's data and pokes the worker. It
// returns the user's pending export when there is one, or ErrTooSoon
// within models.DataExportInterval of their previous request.
func (s *Service) Request(ctx context.Context, userID pgtype.UUID) (models.DataExport, error) {
	e, created, err := s.d.Store.Request(ctx, userID, models.DataExportInterval)
	if errors.Is(err, repo.ErrTooSoon) {
		return e, ErrTooSoon
	}
	if err != nil {
		return e, err
	}

	if created {
		s.d.Logger.Info("data export requested", slog.String("user", userID.String()), slog.String("export", e.ID.String()))
	}

	s.Poke()

	return e, nil
}

// List returns the user's exports, newest first. Expired ones are listed
// until purged, and can't be downloaded.
func (s *Service) List(ctx context.Context, userID pgtype.UUID) ([]models.DataExport, error) {
	return s.d.Store.List(ctx, userID)
}

// Open returns one of the user's exports' ZIP and the export; the caller
// closes the reader. ErrNotFound when there is no such export of theirs,
// ErrNotReady when it is pending, failed or expired.
func (s *Service) Open(ctx context.Context, userID, id pgtype.UUID) (io.ReadCloser, models.DataExport, error) {
	e, err := s.d.Store.Get(ctx, userID, id)
	if errors.Is(err, repositories.ErrNotFound) {
		return nil, e, ErrNotFound
	}
	if err != nil {
		return nil, e, err
	}

	if e.Status != models.DataExportReady || !s.now().Before(e.ExpiresAt) {
		return nil, e, ErrNotReady
	}

	body, _, err := s.d.Files.Get(ctx, e.StorageKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, e, ErrNotReady
	}

	return body, e, err
}
