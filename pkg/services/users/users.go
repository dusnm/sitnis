// Package users manages user profiles (display names and photos) and
// interface settings.
package users

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/photos"
	"sitnis/pkg/repositories"
	"sitnis/pkg/storage"
)

var (
	// ErrNotFound means the user does not exist, or the viewer may not
	// see them.
	ErrNotFound = errors.New("user not found")

	// ErrNoPhoto means the user has no profile photo.
	ErrNoPhoto = errors.New("user has no photo")

	// ErrInvalidPhoto means an upload isn't a supported, well-formed image
	// (JPEG, PNG, WebP or HEIF/HEIC).
	ErrInvalidPhoto = errors.New("invalid photo")

	// ErrSameCurrency means the secondary currency is the user's own.
	ErrSameCurrency = errors.New("secondary currency is the display currency")

	// ErrPhotoTooLarge means the upload or its dimensions exceed the limits.
	ErrPhotoTooLarge = errors.New("photo too large")
)

// MaxPhotoSize limits uploaded photos (as sent, before processing).
const MaxPhotoSize = photos.MaxBytes

// Store persists profiles; *repositories/users.Repository implements it.
type Store interface {
	GetByID(ctx context.Context, id pgtype.UUID) (models.User, error)
	SetDisplayName(ctx context.Context, id pgtype.UUID, name string) error
	SetCurrency(ctx context.Context, id pgtype.UUID, currency string) error
	SetSecondaryCurrency(ctx context.Context, id pgtype.UUID, currency string) error
	SetReportScope(ctx context.Context, id pgtype.UUID, scope models.ReportScope) error
	SetPhotoKey(ctx context.Context, id pgtype.UUID, key string) (string, error)
	VisiblePhotoKey(ctx context.Context, userID, viewerID pgtype.UUID) (string, error)
	SetEmailPrefs(ctx context.Context, id pgtype.UUID, p models.EmailPrefs) error
	SetAppPrefs(ctx context.Context, id pgtype.UUID, p models.AppPrefs) error
	EmailByToken(ctx context.Context, token string) (string, error)
	UnsubscribeByToken(ctx context.Context, token string) (string, error)
	ResubscribeByToken(ctx context.Context, token string) (string, error)
}

// SettingsStore persists interface settings per user and device, found
// through a session; *repositories/settings.Repository implements it.
type SettingsStore interface {
	Get(ctx context.Context, sessionID pgtype.UUID) (models.Settings, error)
	Put(ctx context.Context, sessionID pgtype.UUID, s models.Settings) (models.Settings, error)
}

// Credentials reads whether two-factor is on; *repositories/auth.Repository
// implements it.
type Credentials interface {
	Get(ctx context.Context, userID pgtype.UUID) (models.Auth, error)
}

// Invites counts a user's remaining registration invites;
// *repositories/invites.Repository implements it.
type Invites interface {
	Left(ctx context.Context, userID pgtype.UUID) (int, error)
}

// Deps are the service's collaborators.
type Deps struct {
	Users       Store
	Settings    SettingsStore
	Credentials Credentials
	Invites     Invites
	// Files stores photos.
	Files storage.Storage
}

// Service manages profiles and settings.
type Service struct {
	d Deps
}

// New creates the service.
func New(d Deps) *Service {
	return &Service{d: d}
}

// Profile is what a user sees about their own account.
type Profile struct {
	User        models.User
	TOTPEnabled bool
	InvitesLeft int
}

// Settings returns the interface settings of the session's user on the
// session's device: the defaults until that device saves its own.
func (s *Service) Settings(ctx context.Context, sessionID pgtype.UUID) (models.Settings, error) {
	return s.d.Settings.Get(ctx, sessionID)
}

// PutSettings replaces the interface settings of the session's user on the
// session's device. The values are checked by the API (and the database);
// see models.Settings.
func (s *Service) PutSettings(ctx context.Context, sessionID pgtype.UUID, in models.Settings) (models.Settings, error) {
	return s.d.Settings.Put(ctx, sessionID, in)
}

func notFound(err error) error {
	if errors.Is(err, repositories.ErrNotFound) {
		return ErrNotFound
	}

	return err
}

// Get returns a user's profile.
func (s *Service) Get(ctx context.Context, id pgtype.UUID) (models.User, error) {
	u, err := s.d.Users.GetByID(ctx, id)
	return u, notFound(err)
}

// Profile returns the user's own account: profile, two-factor and invites.
func (s *Service) Profile(ctx context.Context, id pgtype.UUID) (Profile, error) {
	u, err := s.Get(ctx, id)
	if err != nil {
		return Profile{}, err
	}

	creds, err := s.d.Credentials.Get(ctx, id)
	if err != nil {
		return Profile{}, notFound(err)
	}

	left, err := s.d.Invites.Left(ctx, id)
	if err != nil {
		return Profile{}, err
	}

	return Profile{User: u, TOTPEnabled: creds.TOTPEnabled(), InvitesLeft: left}, nil
}

// SetDisplayName changes a user's display name (checked by the API).
func (s *Service) SetDisplayName(ctx context.Context, id pgtype.UUID, name string) (models.User, error) {
	if err := s.d.Users.SetDisplayName(ctx, id, name); err != nil {
		return models.User{}, notFound(err)
	}

	return s.Get(ctx, id)
}

// SetCurrency sets the currency the user sees amounts in (checked by the
// API against models.ReportCurrencies).
func (s *Service) SetCurrency(ctx context.Context, id pgtype.UUID, currency string) error {
	return notFound(s.d.Users.SetCurrency(ctx, id, currency))
}

// SetSecondaryCurrency sets the currency the app can switch amounts to
// (checked by the API against models.ReportCurrencies), or clears it ("").
// The user's own currency gives ErrSameCurrency.
func (s *Service) SetSecondaryCurrency(ctx context.Context, id pgtype.UUID, currency string) error {
	if currency != "" {
		u, err := s.Get(ctx, id)
		if err != nil {
			return err
		}

		if u.Currency == currency {
			return ErrSameCurrency
		}
	}

	return notFound(s.d.Users.SetSecondaryCurrency(ctx, id, currency))
}

// SetReportScope sets whose expenses the user's monthly report covers
// (checked by the API).
func (s *Service) SetReportScope(ctx context.Context, id pgtype.UUID, scope models.ReportScope) error {
	return notFound(s.d.Users.SetReportScope(ctx, id, scope))
}

// SetEmailPrefs changes which notification emails the user wants:
// change gets the current preferences and returns the new ones (e.g. a
// partial update's Apply).
func (s *Service) SetEmailPrefs(ctx context.Context, id pgtype.UUID, change func(models.EmailPrefs) models.EmailPrefs) error {
	u, err := s.Get(ctx, id)
	if err != nil {
		return err
	}

	p := change(u.EmailPrefs)
	if p == u.EmailPrefs {
		return nil
	}

	return notFound(s.d.Users.SetEmailPrefs(ctx, id, p))
}

// SetAppPrefs changes which notifications reach the user's inbox (and
// devices): change gets the current preferences and returns the new ones.
func (s *Service) SetAppPrefs(ctx context.Context, id pgtype.UUID, change func(models.AppPrefs) models.AppPrefs) error {
	u, err := s.Get(ctx, id)
	if err != nil {
		return err
	}

	p := change(u.AppPrefs)
	if p == u.AppPrefs {
		return nil
	}

	return notFound(s.d.Users.SetAppPrefs(ctx, id, p))
}

// UnsubscribeAddress returns the address an unsubscribe link (its
// token) belongs to, changing nothing; ErrNotFound for an unknown one.
func (s *Service) UnsubscribeAddress(ctx context.Context, token string) (string, error) {
	email, err := s.d.Users.EmailByToken(ctx, token)
	return email, notFound(err)
}

// Unsubscribe turns every notification email off for the user whose
// unsubscribe link this token is from, and returns their address;
// ErrNotFound for an unknown token. Mail the account needs is still sent.
func (s *Service) Unsubscribe(ctx context.Context, token string) (string, error) {
	email, err := s.d.Users.UnsubscribeByToken(ctx, token)
	return email, notFound(err)
}

// Resubscribe turns every notification email back on, as Unsubscribe
// turns them off.
func (s *Service) Resubscribe(ctx context.Context, token string) (string, error) {
	email, err := s.d.Users.ResubscribeByToken(ctx, token)
	return email, notFound(err)
}

// SetPhoto makes an uploaded picture the user's profile photo: it is
// decoded and re-encoded (see package photos), stored under a fresh key
// (so caches never serve the old one), recorded, and the previous file is
// deleted.
func (s *Service) SetPhoto(ctx context.Context, id pgtype.UUID, upload []byte) (models.User, error) {
	if s.d.Files == nil {
		return models.User{}, errors.New("users: no file storage configured")
	}

	jpg, err := photos.Process(ctx, upload)
	switch {
	case errors.Is(err, photos.ErrTooLarge):
		return models.User{}, fmt.Errorf("%w: %v", ErrPhotoTooLarge, err)
	case errors.Is(err, photos.ErrInvalid):
		return models.User{}, fmt.Errorf("%w: %v", ErrInvalidPhoto, err)
	case err != nil:
		return models.User{}, err
	}

	key := fmt.Sprintf("users/%s/photo-%s.jpg", id.String(), models.NewID().String())
	if err := s.d.Files.Put(ctx, key, bytesReader(jpg), storage.Info{ContentType: "image/jpeg", Size: int64(len(jpg))}); err != nil {
		return models.User{}, fmt.Errorf("storing the photo: %w", err)
	}

	old, err := s.d.Users.SetPhotoKey(ctx, id, key)
	if err != nil {
		_ = s.d.Files.Delete(context.WithoutCancel(ctx), key)
		return models.User{}, notFound(err)
	}

	if old != "" && old != key {
		// Best effort: a leftover file is harmless.
		_ = s.d.Files.Delete(context.WithoutCancel(ctx), old)
	}

	return s.Get(ctx, id)
}

// Photo opens the profile photo of userID for viewer, who may see their
// own and their household members'. It returns the photo's version (for
// ETags), ErrNotFound for anyone else, and ErrNoPhoto without a photo.
func (s *Service) Photo(ctx context.Context, viewer, userID pgtype.UUID) (io.ReadCloser, storage.Info, string, error) {
	key, err := s.d.Users.VisiblePhotoKey(ctx, userID, viewer)
	if err != nil {
		return nil, storage.Info{}, "", notFound(err)
	}

	if key == "" || s.d.Files == nil {
		return nil, storage.Info{}, "", ErrNoPhoto
	}

	r, info, err := s.d.Files.Get(ctx, key)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, storage.Info{}, "", ErrNoPhoto
	}

	return r, info, models.PhotoVersion(key), err
}

// DeletePhoto removes a user's profile photo.
func (s *Service) DeletePhoto(ctx context.Context, id pgtype.UUID) error {
	old, err := s.d.Users.SetPhotoKey(ctx, id, "")
	if err != nil {
		return notFound(err)
	}

	if old != "" && s.d.Files != nil {
		_ = s.d.Files.Delete(context.WithoutCancel(ctx), old)
	}

	return nil
}
