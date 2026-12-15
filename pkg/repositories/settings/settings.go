// Package settings stores interface preferences per user and device.
package settings

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
)

// Repository reads and writes user_settings. Every method takes the
// request's session, which names the user and the device.
type Repository struct {
	db repositories.DBTX
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db}
}

// Get returns the settings of the session's user on the session's device:
// the defaults (zero UpdatedAt) when that device never saved any.
// repositories.ErrNotFound when the session doesn't exist.
func (r *Repository) Get(ctx context.Context, sessionID pgtype.UUID) (models.Settings, error) {
	var size pgtype.Int2
	var mode, accent, theme pgtype.Text
	var icons pgtype.Bool
	var updated pgtype.Timestamptz

	err := r.db.QueryRow(ctx, `
		SELECT us.font_size, us.color_mode, us.accent, us.theme, us.menu_icons, us.updated_at
		FROM sessions s
		LEFT JOIN user_settings us ON us.user_id = s.user_id AND us.device_id = s.device_id
		WHERE s.id = $1`, sessionID).Scan(&size, &mode, &accent, &theme, &icons, &updated)
	if err != nil {
		return models.Settings{}, repositories.NotFound(err)
	}

	if !updated.Valid {
		return models.DefaultSettings(), nil
	}

	return models.Settings{FontSize: int(size.Int16), ColorMode: mode.String, Accent: accent.String, Theme: theme.String, MenuIcons: icons.Bool, UpdatedAt: updated.Time}, nil
}

// Put replaces the settings of the session's user on the session's device
// and returns them as stored.
func (r *Repository) Put(ctx context.Context, sessionID pgtype.UUID, s models.Settings) (models.Settings, error) {
	out := s
	err := r.db.QueryRow(ctx, `
		INSERT INTO user_settings (user_id, device_id, font_size, color_mode, accent, theme, menu_icons)
		SELECT s.user_id, s.device_id, $2, $3, $4, $5, $6 FROM sessions s
		WHERE s.id = $1
		ON CONFLICT (user_id, device_id) DO UPDATE
		SET font_size = EXCLUDED.font_size, color_mode = EXCLUDED.color_mode, accent = EXCLUDED.accent, theme = EXCLUDED.theme, menu_icons = EXCLUDED.menu_icons, updated_at = now()
		RETURNING updated_at`, sessionID, int16(s.FontSize), s.ColorMode, s.Accent, s.Theme, s.MenuIcons).Scan(&out.UpdatedAt)
	if err != nil {
		return models.Settings{}, repositories.NotFound(err)
	}

	return out, nil
}
