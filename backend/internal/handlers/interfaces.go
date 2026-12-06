package handlers

import (
	"context"

	"github.com/azdaev/quran-habit-bot/backend/internal/models"
)

// TaskManager abstracts prayer task scheduling. *producer.Producer implements this.
type TaskManager interface {
	RecreateUserTasks(ctx context.Context, userID int64) error
	DeleteUserPendingTasks(ctx context.Context, userID int64) error
	CreateTodayTasks(ctx context.Context) (map[string][]*models.User, error)
}

// UserStore abstracts user database operations for HTTP handlers.
type UserStore interface {
	GetUser(ctx context.Context, userID int64) (*models.User, error)
	UpdateCity(ctx context.Context, userID int64, city string) error
	UpdateLanguage(ctx context.Context, userID int64, language string) error
	UpdatePagesPerPrayer(ctx context.Context, userID int64, pages int) error
	UpdateActive(ctx context.Context, userID int64, isActive bool) error
	UpdateLastPage(ctx context.Context, userID int64, lastPage int) error
	UpdateEnabledPrayers(ctx context.Context, userID int64, mask int) error
	UpdateTheme(ctx context.Context, userID int64, theme string) error
}
