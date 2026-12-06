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
	UpdateUser(ctx context.Context, user *model.User) error
	GetUserByID(ctx context.Context, id int64) (*model.User, error)
	GetAllUsers(ctx context.Context) ([]*model.User, error)
	UsersByCity(ctx context.Context) (map[string][]*model.User, error)

	GetAllCities(ctx context.Context) ([]string, error)
	UpdateUserLastPage(ctx context.Context, id int64, lastPage int) error
	UpdateUserPagesPerPrayer(ctx context.Context, id int64, pagesPerPrayer int) error
	IncrementLastPage(ctx context.Context, id int64) error
	IncrementLastPageBy(ctx context.Context, id int64, n int) (newLastPage int, khatmCompleted bool, err error)
	UpdateUserLanguage(ctx context.Context, id int64, language string) error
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

func (s *Service) GetUniqueCities(ctx context.Context) ([]string, error) {
	return s.repo.GetAllCities(ctx)
}

func (s *Service) GetAllUsers(ctx context.Context) ([]*model.User, error) {
	return s.repo.GetAllUsers(ctx)
}

func (s *Service) UsersByCity(ctx context.Context) (map[string][]*model.User, error) {
	return s.repo.UsersByCity(ctx)
}

func (s *Service) UpdateUserLastPage(ctx context.Context, id int64, lastPage int) error {
	return s.repo.UpdateUserLastPage(ctx, id, lastPage)
}

func (s *Service) UpdateUserPagesPerPrayer(ctx context.Context, id int64, pagesPerPrayer int) error {
	return s.repo.UpdateUserPagesPerPrayer(ctx, id, pagesPerPrayer)
}

func (s *Service) IncrementLastPage(ctx context.Context, id int64) error {
	return s.repo.IncrementLastPage(ctx, id)
}

func (s *Service) UpdateUserCity(ctx context.Context, id int64, city string) error {
	user, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return err
	}
	user.City = city
	return s.repo.UpdateUser(ctx, user)
}

func (s *Service) UpdateUser(ctx context.Context, user *model.User) error {
	return s.repo.UpdateUser(ctx, user)
}

func (s *Service) UpdateUserLanguage(ctx context.Context, id int64, language string) error {
	return s.repo.UpdateUserLanguage(ctx, id, language)
}

func (s *Service) TrackReading(ctx context.Context, userID int64, pagesReceived int, pagesRead int) error {
	return s.repo.TrackReading(ctx, userID, pagesReceived, pagesRead)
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
