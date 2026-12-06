package reading_test

import (
	"context"
	"errors"
	"testing"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- mock for reading.UserRepository ---

type mockReadingRepo struct {
	user            *model.User
	getUserErr      error
	trackErr        error
	incrementErr    error
	trackCalls      []trackCall
	incrementCalls  []int
	pagesThisCircle int
	khatmCount      int
	repairable      bool
	todayPages      int
	repairsRecorded int
}

type trackCall struct {
	userID        int64
	pagesReceived int
	pagesRead     int
}

func (m *mockReadingRepo) GetUserByID(_ context.Context, _ int64) (*model.User, error) {
	return m.user, m.getUserErr
}

func (m *mockReadingRepo) UpdateUserLastPage(_ context.Context, _ int64, _ int) error { return nil }
func (m *mockReadingRepo) UpdateUserPagesPerPrayer(_ context.Context, _ int64, _ int) error {
	return nil
}
func (m *mockReadingRepo) IncrementLastPage(_ context.Context, _ int64) error { return nil }

// IncrementLastPageBy mirrors the SQL in repository.IncrementLastPageBy: the
// position wraps at the last page, the circle accumulator resets on every wrap,
// and a khatm is awarded only when a full Quran was confirmed inside the circle.
func (m *mockReadingRepo) IncrementLastPageBy(_ context.Context, _ int64, n int) (int, bool, error) {
	m.incrementCalls = append(m.incrementCalls, n)
	if m.incrementErr != nil {
		return 0, false, m.incrementErr
	}

	prevPage, prevCircle := m.user.LastPage, m.pagesThisCircle
	if prevPage+n > reading.TotalQuranPages {
		m.user.LastPage = 1
		m.pagesThisCircle = 0
		if prevCircle+n >= reading.TotalQuranPages {
			m.khatmCount++
			return m.user.LastPage, true, nil
		}
		return m.user.LastPage, false, nil
	}

	m.user.LastPage = prevPage + n
	m.pagesThisCircle = prevCircle + n
	return m.user.LastPage, false, nil
}

func (m *mockReadingRepo) TrackReading(_ context.Context, userID int64, pagesReceived, pagesRead int) error {
	m.trackCalls = append(m.trackCalls, trackCall{userID, pagesReceived, pagesRead})
	return m.trackErr
}

func (m *mockReadingRepo) GetTotalPagesRead(_ context.Context, _ int64) (int, error) { return 0, nil }
func (m *mockReadingRepo) GetUserStreak(_ context.Context, _ int64) (int, error)     { return 0, nil }
func (m *mockReadingRepo) GetTodayReadCount(_ context.Context, _ int64) (int, error) { return 0, nil }
func (m *mockReadingRepo) GetTodayPagesRead(_ context.Context, _ int64) (int, error) {
	return m.todayPages, nil
}
func (m *mockReadingRepo) GetWeeklyPagesRead(_ context.Context, _ int64) (int, error) { return 0, nil }

func (m *mockReadingRepo) RepairableYesterday(_ context.Context, _ int64) (bool, error) {
	return m.repairable, nil
}

func (m *mockReadingRepo) RecordStreakRepair(_ context.Context, _ int64) (bool, error) {
	m.repairsRecorded++
	return true, nil
}

func newReadingSvc(repo reading.UserRepository) *reading.Service {
	return reading.NewService(repo)
}

// --- ConfirmReading tests ---

func TestConfirmReading_ReturnsNewLastPage(t *testing.T) {
	repo := &mockReadingRepo{
		user: &model.User{ID: 1, LastPage: 100, PagesPerPrayer: 2},
	}
	svc := newReadingSvc(repo)

	newPage, _, err := svc.ConfirmReading(context.Background(), 1, 2)
	require.NoError(t, err)
	assert.Equal(t, 102, newPage)
}

func TestConfirmReading_TracksReadingWithCorrectPages(t *testing.T) {
	repo := &mockReadingRepo{
		user: &model.User{ID: 1, LastPage: 50, PagesPerPrayer: 3},
	}
	svc := newReadingSvc(repo)

	_, _, err := svc.ConfirmReading(context.Background(), 1, 3)
	require.NoError(t, err)

	require.Len(t, repo.trackCalls, 1)
	assert.Equal(t, int64(1), repo.trackCalls[0].userID)
	assert.Equal(t, 3, repo.trackCalls[0].pagesReceived, "pagesReceived = user.PagesPerPrayer")
	assert.Equal(t, 3, repo.trackCalls[0].pagesRead)
}

func TestConfirmReading_IncrementsByPagesRead(t *testing.T) {
	repo := &mockReadingRepo{
		user: &model.User{ID: 1, LastPage: 50, PagesPerPrayer: 2},
	}
	svc := newReadingSvc(repo)

	_, _, err := svc.ConfirmReading(context.Background(), 1, 2)
	require.NoError(t, err)

	require.Len(t, repo.incrementCalls, 1)
	assert.Equal(t, 2, repo.incrementCalls[0])
}

func TestConfirmReading_WrapAroundAt604(t *testing.T) {
	repo := &mockReadingRepo{
		user: &model.User{ID: 1, LastPage: 603, PagesPerPrayer: 2},
	}
	svc := newReadingSvc(repo)

	newPage, _, err := svc.ConfirmReading(context.Background(), 1, 2)
	require.NoError(t, err)
	assert.Equal(t, 1, newPage, "page 605 should wrap to 1")
}

func TestConfirmReading_ExactlyAtLastPage(t *testing.T) {
	repo := &mockReadingRepo{
		user: &model.User{ID: 1, LastPage: 604, PagesPerPrayer: 1},
	}
	svc := newReadingSvc(repo)

	newPage, _, err := svc.ConfirmReading(context.Background(), 1, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, newPage, "reading page 604 should wrap to page 1")
}

func TestConfirmReading_ReadPartialPages(t *testing.T) {
	// User receives 2 pages but only confirms reading 1
	repo := &mockReadingRepo{
		user: &model.User{ID: 1, LastPage: 100, PagesPerPrayer: 2},
	}
	svc := newReadingSvc(repo)

	newPage, _, err := svc.ConfirmReading(context.Background(), 1, 1)
	require.NoError(t, err)
	assert.Equal(t, 101, newPage)

	require.Len(t, repo.trackCalls, 1)
	assert.Equal(t, 2, repo.trackCalls[0].pagesReceived, "pagesReceived always = PagesPerPrayer")
	assert.Equal(t, 1, repo.trackCalls[0].pagesRead)
}

func TestConfirmReading_GetUserError(t *testing.T) {
	repo := &mockReadingRepo{getUserErr: errors.New("db error")}
	svc := newReadingSvc(repo)

	_, _, err := svc.ConfirmReading(context.Background(), 1, 1)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "get user")
}

func TestConfirmReading_TrackReadingError(t *testing.T) {
	repo := &mockReadingRepo{
		user:     &model.User{ID: 1, LastPage: 1, PagesPerPrayer: 1},
		trackErr: errors.New("write error"),
	}
	svc := newReadingSvc(repo)

	_, _, err := svc.ConfirmReading(context.Background(), 1, 1)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "track reading")
}

func TestConfirmReading_IncrementError(t *testing.T) {
	repo := &mockReadingRepo{
		user:         &model.User{ID: 1, LastPage: 1, PagesPerPrayer: 1},
		incrementErr: errors.New("increment error"),
	}
	svc := newReadingSvc(repo)

	_, _, err := svc.ConfirmReading(context.Background(), 1, 1)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "increment last page")
}

// --- khatm detection ---

func TestConfirmReading_NoWrapIsNoCircleEnd(t *testing.T) {
	repo := &mockReadingRepo{user: &model.User{ID: 1, LastPage: 100, PagesPerPrayer: 1}}
	svc := newReadingSvc(repo)

	_, circle, err := svc.ConfirmReading(context.Background(), 1, 1)
	require.NoError(t, err)
	assert.Equal(t, reading.CircleNone, circle)
}

func TestConfirmReading_PartialPassIsNotKhatm(t *testing.T) {
	// Onboarded at page 600, five pages later the position wraps. That is a
	// closed circle, not a completed Quran.
	repo := &mockReadingRepo{user: &model.User{ID: 1, LastPage: 600, PagesPerPrayer: 5}}
	svc := newReadingSvc(repo)

	newPage, circle, err := svc.ConfirmReading(context.Background(), 1, 5)
	require.NoError(t, err)
	assert.Equal(t, 1, newPage)
	assert.Equal(t, reading.CirclePartial, circle)
	assert.Zero(t, repo.khatmCount, "five pages must not earn a khatm")
}

func TestConfirmReading_FullPassIsKhatm(t *testing.T) {
	// 603 pages confirmed since the last wrap, sitting on the final page.
	repo := &mockReadingRepo{
		user:            &model.User{ID: 1, LastPage: reading.TotalQuranPages, PagesPerPrayer: 1},
		pagesThisCircle: reading.TotalQuranPages - 1,
	}
	svc := newReadingSvc(repo)

	newPage, circle, err := svc.ConfirmReading(context.Background(), 1, 1)
	require.NoError(t, err)
	assert.Equal(t, 1, newPage)
	assert.Equal(t, reading.CircleKhatm, circle)
	assert.Equal(t, 1, repo.khatmCount)
}

func TestConfirmReading_OnePageShortIsNotKhatm(t *testing.T) {
	repo := &mockReadingRepo{
		user:            &model.User{ID: 1, LastPage: reading.TotalQuranPages, PagesPerPrayer: 1},
		pagesThisCircle: reading.TotalQuranPages - 2,
	}
	svc := newReadingSvc(repo)

	_, circle, err := svc.ConfirmReading(context.Background(), 1, 1)
	require.NoError(t, err)
	assert.Equal(t, reading.CirclePartial, circle, "603 confirmed pages is one short")
	assert.Zero(t, repo.khatmCount)
}

func TestConfirmReading_SecondPassEarnsSecondKhatm(t *testing.T) {
	// Reading the whole mushaf one page at a time, twice over.
	repo := &mockReadingRepo{user: &model.User{ID: 1, LastPage: 1, PagesPerPrayer: 1}}
	svc := newReadingSvc(repo)

	for i := 0; i < 2*reading.TotalQuranPages; i++ {
		_, _, err := svc.ConfirmReading(context.Background(), 1, 1)
		require.NoError(t, err)
	}

	assert.Equal(t, 2, repo.khatmCount)
}

// --- streak repair (када) ---

func repairUser(pagesPerPrayer int, prayers int) *model.User {
	mask := 0
	all := []int{model.PrayerMaskFajr, model.PrayerMaskDhuhr, model.PrayerMaskAsr, model.PrayerMaskMaghrib, model.PrayerMaskIsha}
	for i := 0; i < prayers; i++ {
		mask |= all[i]
	}
	return &model.User{ID: 1, LastPage: 10, PagesPerPrayer: pagesPerPrayer, EnabledPrayersMask: mask}
}

func TestDailyNorm_IsPagesTimesEnabledPrayers(t *testing.T) {
	assert.Equal(t, 1, reading.DailyNorm(repairUser(1, 1)), "new-user default: 1 page after Maghrib")
	assert.Equal(t, 10, reading.DailyNorm(repairUser(2, 5)))
}

func TestDailyNorm_NoPrayersEnabledDoesNotCollapseToZero(t *testing.T) {
	// A zero norm would make "read double your norm" true for any read at all.
	assert.Equal(t, 2, reading.DailyNorm(repairUser(2, 0)))
	assert.Equal(t, 1, reading.DailyNorm(&model.User{ID: 1}))
}

func TestTryRepairStreak_NotRepairableIsNoop(t *testing.T) {
	user := repairUser(1, 1)
	repo := &mockReadingRepo{user: user, repairable: false, todayPages: 99}
	svc := newReadingSvc(repo)

	repaired, err := svc.TryRepairStreak(context.Background(), user)
	require.NoError(t, err)
	assert.False(t, repaired)
	assert.Zero(t, repo.repairsRecorded)
}

func TestTryRepairStreak_SingleNormIsNotEnough(t *testing.T) {
	user := repairUser(1, 1) // norm 1/day, repair costs 2
	repo := &mockReadingRepo{user: user, repairable: true, todayPages: 1}
	svc := newReadingSvc(repo)

	repaired, err := svc.TryRepairStreak(context.Background(), user)
	require.NoError(t, err)
	assert.False(t, repaired, "yesterday is paid back by doing the work twice, not once")
	assert.Zero(t, repo.repairsRecorded)
}

func TestTryRepairStreak_DoubleNormPaysTheDayBack(t *testing.T) {
	user := repairUser(1, 1)
	repo := &mockReadingRepo{user: user, repairable: true, todayPages: 2}
	svc := newReadingSvc(repo)

	repaired, err := svc.TryRepairStreak(context.Background(), user)
	require.NoError(t, err)
	assert.True(t, repaired)
	assert.Equal(t, 1, repo.repairsRecorded)
}

func TestRepairPagesRemaining_CountsDownAsTheDayGoes(t *testing.T) {
	user := repairUser(1, 1) // norm 1/day, repair costs 2

	svc := newReadingSvc(&mockReadingRepo{user: user, repairable: true, todayPages: 0})
	remaining, err := svc.RepairPagesRemaining(context.Background(), user)
	require.NoError(t, err)
	assert.Equal(t, 2, remaining)

	svc = newReadingSvc(&mockReadingRepo{user: user, repairable: true, todayPages: 1})
	remaining, err = svc.RepairPagesRemaining(context.Background(), user)
	require.NoError(t, err)
	assert.Equal(t, 1, remaining, "the prompt must not restate the full price after half of it is paid")
}

func TestRepairPagesRemaining_NothingToOfferWhenNotRepairable(t *testing.T) {
	user := repairUser(1, 1)
	svc := newReadingSvc(&mockReadingRepo{user: user, repairable: false, todayPages: 0})

	remaining, err := svc.RepairPagesRemaining(context.Background(), user)
	require.NoError(t, err)
	assert.Zero(t, remaining)
}

func TestTryRepairStreak_ScalesWithHeavierSettings(t *testing.T) {
	user := repairUser(2, 5) // norm 10/day, repair costs 20
	svc := newReadingSvc(&mockReadingRepo{user: user, repairable: true, todayPages: 19})

	repaired, err := svc.TryRepairStreak(context.Background(), user)
	require.NoError(t, err)
	assert.False(t, repaired, "19 of 20 pages is not a repaid day")

	svc = newReadingSvc(&mockReadingRepo{user: user, repairable: true, todayPages: 20})
	repaired, err = svc.TryRepairStreak(context.Background(), user)
	require.NoError(t, err)
	assert.True(t, repaired)
}

// --- SetCurrentPage / SetPagesPerPrayer delegation tests ---

func TestSetCurrentPage_ValidPage(t *testing.T) {
	repo := &mockReadingRepo{user: &model.User{ID: 1, LastPage: 1}}
	svc := newReadingSvc(repo)

	err := svc.SetCurrentPage(context.Background(), 1, 300)
	assert.NoError(t, err)
}

func TestSetCurrentPage_InvalidPage(t *testing.T) {
	repo := &mockReadingRepo{user: &model.User{ID: 1}}
	svc := newReadingSvc(repo)

	err := svc.SetCurrentPage(context.Background(), 1, 605)
	assert.Error(t, err)
}

func TestSetPagesPerPrayer_ValidRange(t *testing.T) {
	repo := &mockReadingRepo{user: &model.User{ID: 1}}
	svc := newReadingSvc(repo)

	for _, pages := range []int{1, 5, 10} {
		err := svc.SetPagesPerPrayer(context.Background(), 1, pages)
		assert.NoError(t, err, "pages=%d", pages)
	}
}

func TestSetPagesPerPrayer_OutOfRange(t *testing.T) {
	repo := &mockReadingRepo{user: &model.User{ID: 1}}
	svc := newReadingSvc(repo)

	assert.Error(t, svc.SetPagesPerPrayer(context.Background(), 1, 0))
	assert.Error(t, svc.SetPagesPerPrayer(context.Background(), 1, 31))
}
