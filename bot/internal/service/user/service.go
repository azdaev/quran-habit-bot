package user

import (
	"context"
	"errors"

	"github.com/azdaev/quran-habit-bot/internal/model"

	"github.com/jackc/pgx/v5"
	"github.com/sirupsen/logrus"
)

type Repository interface {
	CreateUser(ctx context.Context, user *model.User) error
	GetUserByID(ctx context.Context, id int64) (*model.User, error)
	GetAllUsers(ctx context.Context) ([]*model.User, error)

	UpdateUserLastPage(ctx context.Context, id int64, lastPage int) error
	IncrementLastPageBy(ctx context.Context, id int64, n int) (newLastPage int, khatmCompleted bool, err error)
	TrackReading(ctx context.Context, userID int64, pagesReceived int, pagesRead int) error
	SetUserActive(ctx context.Context, id int64, isActive bool) error
	SetUserBlocked(ctx context.Context, id int64, isBlocked bool) error
	CompleteOnboarding(ctx context.Context, id int64, language, city string, lastPage int) error
	GetInactiveUsers(ctx context.Context, days, cooldownDays int) ([]*model.User, error)
	MarkReengagementSent(ctx context.Context, userID int64) error
	ResetUserSettings(ctx context.Context, userID int64, pagesPerPrayer int, prayersMask int) error
}

type Service struct {
	repo Repository
	log  *logrus.Logger
}

func NewService(repo Repository, log *logrus.Logger) *Service {
	return &Service{
		repo: repo,
		log:  log,
	}
}

func (s *Service) EnsureUserExists(ctx context.Context, user *model.User) error {
	_, err := s.repo.GetUserByID(ctx, user.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s.repo.CreateUser(ctx, user)
		}
		return err
	}
	return nil
}

func (s *Service) EnsureUserExistsAndUnblock(ctx context.Context, userID int64, city string) error {
	err := s.EnsureUserExists(ctx, &model.User{
		ID:   userID,
		City: city,
	})
	if err != nil {
		return err
	}

	return s.UnblockUserIfNeeded(ctx, userID)
}

func (s *Service) UnblockUserIfNeeded(ctx context.Context, userID int64) error {
	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return nil
	}

	if user.IsBlocked() {
		s.log.Infof("User %d was blocked, unblocking as they're interacting with bot", userID)
		return s.repo.SetUserBlocked(ctx, userID, false)
	}

	return nil
}

func (s *Service) GetUserByID(ctx context.Context, id int64) (*model.User, error) {
	return s.repo.GetUserByID(ctx, id)
}

func (s *Service) GetAllUsers(ctx context.Context) ([]*model.User, error) {
	return s.repo.GetAllUsers(ctx)
}

func (s *Service) SetUserActive(ctx context.Context, id int64, isActive bool) error {
	return s.repo.SetUserActive(ctx, id, isActive)
}

func (s *Service) SetUserBlocked(ctx context.Context, id int64, isBlocked bool) error {
	return s.repo.SetUserBlocked(ctx, id, isBlocked)
}

func (s *Service) CompleteOnboarding(ctx context.Context, id int64, language, city string, lastPage int) error {
	return s.repo.CompleteOnboarding(ctx, id, language, city, lastPage)
}

func (s *Service) GetInactiveUsers(ctx context.Context, days, cooldownDays int) ([]*model.User, error) {
	return s.repo.GetInactiveUsers(ctx, days, cooldownDays)
}

func (s *Service) MarkReengagementSent(ctx context.Context, userID int64) error {
	return s.repo.MarkReengagementSent(ctx, userID)
}

func (s *Service) ResetUserSettings(ctx context.Context, userID int64, pagesPerPrayer int, prayersMask int) error {
	return s.repo.ResetUserSettings(ctx, userID, pagesPerPrayer, prayersMask)
}
