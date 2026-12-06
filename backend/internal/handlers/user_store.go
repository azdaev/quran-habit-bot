package handlers

import (
	"context"
	"fmt"
	"time"

	"github.com/azdaev/quran-habit-bot/backend/internal/models"

	"github.com/jackc/pgx/v5/pgxpool"
)

// pgxUserStore is the production UserStore backed by PostgreSQL.
type pgxUserStore struct {
	db *pgxpool.Pool
}

// NewPgxUserStore creates a UserStore backed by the given connection pool.
func NewPgxUserStore(db *pgxpool.Pool) UserStore {
	return &pgxUserStore{db: db}
}

func (s *pgxUserStore) GetUser(ctx context.Context, userID int64) (*models.User, error) {
	var u models.User
	err := s.db.QueryRow(ctx, `
		SELECT id, city, last_page, pages_per_prayer, language,
		       is_active, enabled_prayers_mask, blocked_at, created_at, updated_at, theme
		FROM users WHERE id = $1`, userID).Scan(
		&u.ID, &u.City, &u.LastPage, &u.PagesPerPrayer,
		&u.Language, &u.IsActive, &u.EnabledPrayersMask,
		&u.BlockedAt, &u.CreatedAt, &u.UpdatedAt, &u.Theme,
	)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	return &u, nil
}

func (s *pgxUserStore) UpdateCity(ctx context.Context, userID int64, city string) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET city = $1, updated_at = $2 WHERE id = $3`,
		city, time.Now(), userID)
	return err
}

func (s *pgxUserStore) UpdateLanguage(ctx context.Context, userID int64, language string) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET language = $1, updated_at = $2 WHERE id = $3`,
		language, time.Now(), userID)
	return err
}

func (s *pgxUserStore) UpdatePagesPerPrayer(ctx context.Context, userID int64, pages int) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET pages_per_prayer = $1, updated_at = $2 WHERE id = $3`,
		pages, time.Now(), userID)
	return err
}

func (s *pgxUserStore) UpdateActive(ctx context.Context, userID int64, isActive bool) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET is_active = $1, updated_at = $2 WHERE id = $3`,
		isActive, time.Now(), userID)
	return err
}

func (s *pgxUserStore) UpdateLastPage(ctx context.Context, userID int64, lastPage int) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET last_page = $1, updated_at = $2 WHERE id = $3`,
		lastPage, time.Now(), userID)
	return err
}

func (s *pgxUserStore) UpdateEnabledPrayers(ctx context.Context, userID int64, mask int) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `UPDATE users SET enabled_prayers_mask = $1, updated_at = $2 WHERE id = $3`,
		mask, time.Now(), userID); err != nil {
		return err
	}

	// Cancel pending tasks for prayers the user just disabled. Without this the
	// rolling chain would fire one more notification per disabled prayer before
	// the consumer's mask check stops it; this makes the change take effect now.
	enabled := models.MaskToPrayerNames(mask)
	if _, err := tx.Exec(ctx, `
		UPDATE prayer_tasks
		SET status = 'cancelled', updated_at = $1
		WHERE user_id = $2
		  AND status = 'pending'
		  AND prayer_name <> ALL($3)`,
		time.Now(), userID, enabled); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (s *pgxUserStore) UpdateTheme(ctx context.Context, userID int64, theme string) error {
	_, err := s.db.Exec(ctx, `UPDATE users SET theme = $1, updated_at = $2 WHERE id = $3`,
		theme, time.Now(), userID)
	return err
}
