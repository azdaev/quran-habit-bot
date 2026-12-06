package models

import "time"

type BroadcastTaskStatus string

const (
	BroadcastTaskStatusPending   BroadcastTaskStatus = "pending"
	BroadcastTaskStatusCompleted BroadcastTaskStatus = "completed"
	BroadcastTaskStatusFailed    BroadcastTaskStatus = "failed"
	BroadcastTaskStatusCancelled BroadcastTaskStatus = "cancelled"
)

type BroadcastTask struct {
	ID           int64               `db:"id" json:"id"`
	UserID       int64               `db:"user_id" json:"user_id"`
	MessageText  string              `db:"message_text" json:"message_text"`
	Status       BroadcastTaskStatus `db:"status" json:"status"`
	CreatedAt    time.Time           `db:"created_at" json:"created_at"`
	UpdatedAt    time.Time           `db:"updated_at" json:"updated_at"`
	Attempts     int                 `db:"attempts" json:"attempts"`
	ErrorMessage *string             `db:"error_message" json:"error_message,omitempty"`
}
