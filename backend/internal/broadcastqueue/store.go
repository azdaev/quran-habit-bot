package broadcastqueue

import (
	"context"
	"fmt"

	"github.com/azdaev/quran-habit-bot/backend/internal/models"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Store {
	return &Store{db: db}
}

func (s *Store) Pending(ctx context.Context, limit int) ([]*models.BroadcastTask, error) {
	query := `
		SELECT id, user_id, message_text, status, created_at, updated_at, attempts, error_message
		FROM broadcast_tasks
		WHERE status = $1
		ORDER BY created_at
		FOR UPDATE SKIP LOCKED
		LIMIT $2`

	rows, err := s.db.Query(ctx, query, models.BroadcastTaskStatusPending, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query pending broadcast tasks: %w", err)
	}
	defer rows.Close()

	var tasks []*models.BroadcastTask
	for rows.Next() {
		var task models.BroadcastTask
		if err := rows.Scan(&task.ID, &task.UserID, &task.MessageText, &task.Status, &task.CreatedAt, &task.UpdatedAt, &task.Attempts, &task.ErrorMessage); err != nil {
			return nil, fmt.Errorf("failed to scan broadcast task: %w", err)
		}
		tasks = append(tasks, &task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating broadcast task rows: %w", err)
	}
	return tasks, nil
}

func (s *Store) Update(ctx context.Context, taskID int64, status models.BroadcastTaskStatus, errorMsg *string, attempts int) error {
	query := `
		UPDATE broadcast_tasks
		SET status = $1, error_message = $2, attempts = $3, updated_at = NOW()
		WHERE id = $4`

	result, err := s.db.Exec(ctx, query, status, errorMsg, attempts, taskID)
	if err != nil {
		return fmt.Errorf("failed to update broadcast task: %w", err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("broadcast task not found")
	}
	return nil
}
