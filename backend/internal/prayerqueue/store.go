package prayerqueue

import (
	"context"
	"fmt"
	"time"

	"github.com/azdaev/quran-habit-bot/backend/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store owns prayer task queue state transitions.
type Store struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Store {
	return &Store{db: db}
}

// CancelIneligible stops existing rolling chains, including future tasks.
func (s *Store) CancelIneligible(ctx context.Context) (int64, error) {
	result, err := s.db.Exec(ctx, `
		UPDATE prayer_tasks t
		SET status = 'cancelled', error_message = 'user blocked, inactive, or prayer disabled', updated_at = NOW()
		FROM users u
		WHERE t.user_id = u.id AND t.status = 'pending'
		  AND (NOT u.is_active OR u.blocked_at IS NOT NULL OR
		       (u.enabled_prayers_mask & CASE t.prayer_name
		        WHEN 'fajr' THEN 1 WHEN 'dhuhr' THEN 2 WHEN 'asr' THEN 4
		        WHEN 'maghrib' THEN 8 WHEN 'isha' THEN 16 END) = 0)`)
	if err != nil {
		return 0, fmt.Errorf("cancel ineligible tasks: %w", err)
	}
	return result.RowsAffected(), nil
}

// CancelStale marks tasks older than cutoff as cancelled.
func (s *Store) CancelStale(ctx context.Context, cutoff time.Time) (int64, error) {
	result, err := s.db.Exec(ctx, `
		UPDATE prayer_tasks
		SET status = $1, error_message = 'stale: missed by more than the cutoff, skipped to avoid a late notification', updated_at = NOW()
		WHERE status = $2 AND scheduled_time <= $3`,
		models.PrayerTaskStatusCancelled, models.PrayerTaskStatusPending, cutoff)
	if err != nil {
		return 0, fmt.Errorf("cancel stale tasks: %w", err)
	}
	return result.RowsAffected(), nil
}

// Pending returns tasks that are ready to be processed now.
func (s *Store) Pending(ctx context.Context, limit int) ([]*models.PrayerTask, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, user_id, scheduled_time, prayer_name, status, created_at, updated_at, attempts, error_message
		FROM prayer_tasks
		WHERE status = $1 AND scheduled_time <= NOW()
		ORDER BY scheduled_time
		LIMIT $2`, models.PrayerTaskStatusPending, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query pending tasks: %w", err)
	}
	defer rows.Close()

	var tasks []*models.PrayerTask
	for rows.Next() {
		var task models.PrayerTask
		if err := rows.Scan(&task.ID, &task.UserID, &task.ScheduledTime, &task.PrayerName, &task.Status, &task.CreatedAt, &task.UpdatedAt, &task.Attempts, &task.ErrorMessage); err != nil {
			return nil, fmt.Errorf("failed to scan task: %w", err)
		}
		tasks = append(tasks, &task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating task rows: %w", err)
	}
	return tasks, nil
}

// Update applies a state transition to a task row.
func (s *Store) Update(ctx context.Context, taskID int64, status models.PrayerTaskStatus, scheduledTime *time.Time, errorMsg *string, attempts int) error {
	result, err := s.db.Exec(ctx, `
		UPDATE prayer_tasks
		SET status = $1, scheduled_time = COALESCE($2, scheduled_time), error_message = $3, attempts = $4, updated_at = NOW()
		WHERE id = $5`,
		status, scheduledTime, errorMsg, attempts, taskID)
	if err != nil {
		return fmt.Errorf("failed to update task: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("task not found")
	}
	return nil
}
