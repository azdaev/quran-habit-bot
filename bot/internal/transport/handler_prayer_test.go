package transport

import (
	"context"
	"testing"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

type prayerReadingRepo struct {
	streak     int
	todayReads int
}

func (m *prayerReadingRepo) GetUserByID(_ context.Context, _ int64) (*model.User, error) {
	return nil, nil
}
func (m *prayerReadingRepo) UpdateUserLastPage(_ context.Context, _ int64, _ int) error { return nil }
func (m *prayerReadingRepo) UpdateUserPagesPerPrayer(_ context.Context, _ int64, _ int) error {
	return nil
}
func (m *prayerReadingRepo) IncrementLastPage(_ context.Context, _ int64) error { return nil }
func (m *prayerReadingRepo) IncrementLastPageBy(_ context.Context, _ int64, _ int) (int, bool, error) {
	return 0, false, nil
}
func (m *prayerReadingRepo) TrackReading(_ context.Context, _ int64, _, _ int) error   { return nil }
func (m *prayerReadingRepo) GetTotalPagesRead(_ context.Context, _ int64) (int, error) { return 0, nil }
func (m *prayerReadingRepo) GetUserStreak(_ context.Context, _ int64) (int, error) {
	return m.streak, nil
}
func (m *prayerReadingRepo) GetTodayReadCount(_ context.Context, _ int64) (int, error) {
	return m.todayReads, nil
}
func (m *prayerReadingRepo) GetTodayPagesRead(_ context.Context, _ int64) (int, error) { return 0, nil }
func (m *prayerReadingRepo) GetWeeklyPagesRead(_ context.Context, _ int64) (int, error) {
	return 0, nil
}
func (m *prayerReadingRepo) RepairableYesterday(_ context.Context, _ int64) (bool, error) {
	return false, nil
}
func (m *prayerReadingRepo) RecordStreakRepair(_ context.Context, _ int64) (bool, error) {
	return false, nil
}

func TestBuildPrayerConfirmationText_AddsIshaStreakRiskWarning(t *testing.T) {
	handler := &Handler{
		localizationService: localization.NewService(),
		readingService:      reading.NewService(&prayerReadingRepo{streak: 3, todayReads: 0}),
		log:                 logrus.New(),
	}
	user := &model.User{ID: 1, Language: "en", PagesPerPrayer: 2}

	text := handler.buildPrayerConfirmationText(context.Background(), user, "isha")

	assert.Contains(t, text, "Your 3-day streak is at risk")
	assert.Contains(t, text, "How many pages did you read?")
}

func TestBuildPrayerConfirmationText_LeavesBaseTextForNonIsha(t *testing.T) {
	handler := &Handler{
		localizationService: localization.NewService(),
		readingService:      reading.NewService(&prayerReadingRepo{streak: 5, todayReads: 0}),
		log:                 logrus.New(),
	}
	user := &model.User{ID: 1, Language: "en", PagesPerPrayer: 2}

	text := handler.buildPrayerConfirmationText(context.Background(), user, "maghrib")

	assert.Equal(t, "How many pages did you read?", text)
}
