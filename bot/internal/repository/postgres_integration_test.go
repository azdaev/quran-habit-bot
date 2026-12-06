package repository_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/repository"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	"github.com/azdaev/quran-habit-bot/internal/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newRepo starts a fresh Postgres container and returns a ready repository and its pool.
// Cleanup (container termination, pool close) is registered via t.Cleanup automatically.
func newRepo(t *testing.T) (*repository.Repository, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.NewTestDB(t)
	log := logrus.New()
	log.SetLevel(logrus.ErrorLevel)
	return repository.NewRepository(pool, log), pool
}

// insertUser creates a user and fails the test on error.
func insertUser(t *testing.T, repo *repository.Repository, u *model.User) {
	t.Helper()
	require.NoError(t, repo.CreateUser(context.Background(), u))
}

// insertReadAt inserts a reading record timestamped daysAgo days in the past.
// TrackReading always stamps NOW(); we override read_at afterwards via the pool.
func insertReadAt(t *testing.T, repo *repository.Repository, pool *pgxpool.Pool, userID int64, daysAgo int) {
	t.Helper()
	insertReadAtTime(t, repo, pool, userID, time.Now().AddDate(0, 0, -daysAgo))
}

// insertReadAtTime inserts a reading record at an exact instant.
func insertReadAtTime(t *testing.T, repo *repository.Repository, pool *pgxpool.Pool, userID int64, ts time.Time) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, repo.TrackReading(ctx, userID, 1, 1))
	_, err := pool.Exec(ctx,
		`UPDATE user_confirmed_read SET read_at = $1
		 WHERE id = (SELECT MAX(id) FROM user_confirmed_read WHERE user_id = $2)`,
		ts, userID,
	)
	require.NoError(t, err)
}

// insertZeroReadAt inserts a skipped confirmation (pages_read=0 — the "0"/"Нет"
// tap) timestamped daysAgo days back. It records engagement but no reading.
func insertZeroReadAt(t *testing.T, repo *repository.Repository, pool *pgxpool.Pool, userID int64, daysAgo int) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, repo.TrackReading(ctx, userID, 1, 0))
	_, err := pool.Exec(ctx,
		`UPDATE user_confirmed_read SET read_at = $1
		 WHERE id = (SELECT MAX(id) FROM user_confirmed_read WHERE user_id = $2)`,
		time.Now().AddDate(0, 0, -daysAgo), userID,
	)
	require.NoError(t, err)
}

// insertCity registers a city row with its IANA timezone.
func insertCity(t *testing.T, pool *pgxpool.Pool, name, tz string) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO cities (name_normalized, lat, lng, tz) VALUES (LOWER(TRIM($1)), 0, 0, $2)
		 ON CONFLICT (name_normalized) DO UPDATE SET tz = EXCLUDED.tz`,
		name, tz,
	)
	require.NoError(t, err)
}

// --- CreateUser / GetUserByID ---

func TestCreateAndGetUser(t *testing.T) {
	repo, _ := newRepo(t)

	require.NoError(t, repo.CreateUser(context.Background(), &model.User{ID: 1, City: "Moscow"}))

	u, err := repo.GetUserByID(context.Background(), 1)
	require.NoError(t, err)
	assert.Equal(t, int64(1), u.ID)
	assert.Equal(t, "Moscow", u.City)
	assert.Equal(t, 1, u.LastPage)
	assert.Equal(t, 1, u.PagesPerPrayer)
	assert.Equal(t, "ru", u.Language)
	assert.True(t, u.IsActive)
	assert.Equal(t, model.PrayerMaskMaghrib, u.EnabledPrayersMask)
	assert.Nil(t, u.BlockedAt)
}

func TestGetUserByID_NotFound(t *testing.T) {
	repo, _ := newRepo(t)

	_, err := repo.GetUserByID(context.Background(), 999)
	assert.Error(t, err)
}

// --- CompleteOnboarding ---

func TestCompleteOnboarding(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 10})
	require.NoError(t, repo.CompleteOnboarding(context.Background(), 10, "en", "London", 50))

	u, err := repo.GetUserByID(context.Background(), 10)
	require.NoError(t, err)
	assert.Equal(t, "en", u.Language)
	assert.Equal(t, "London", u.City)
	assert.Equal(t, 50, u.LastPage)
	assert.Equal(t, model.PrayerMaskMaghrib, u.EnabledPrayersMask)
	assert.True(t, u.IsActive)
}

// --- SetUserBlocked ---

func TestSetUserBlocked_AndUnblock(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 2})

	require.NoError(t, repo.SetUserBlocked(context.Background(), 2, true))
	u, err := repo.GetUserByID(context.Background(), 2)
	require.NoError(t, err)
	assert.True(t, u.IsBlocked())

	require.NoError(t, repo.SetUserBlocked(context.Background(), 2, false))
	u, err = repo.GetUserByID(context.Background(), 2)
	require.NoError(t, err)
	assert.False(t, u.IsBlocked())
}

// --- TrackReading + GetTotalPagesRead ---

func TestTrackReading_TotalPages(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 3})
	require.NoError(t, repo.TrackReading(context.Background(), 3, 2, 2))
	require.NoError(t, repo.TrackReading(context.Background(), 3, 2, 1))

	total, err := repo.GetTotalPagesRead(context.Background(), 3)
	require.NoError(t, err)
	assert.Equal(t, 3, total)
}

// --- IncrementLastPageBy wrap-around ---

func TestIncrementLastPageBy_WrapAt604(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 4})
	require.NoError(t, repo.UpdateUserLastPage(context.Background(), 4, 603))
	newPage, _, err := repo.IncrementLastPageBy(context.Background(), 4, 2)
	require.NoError(t, err)
	assert.Equal(t, 1, newPage, "603+2=605 should wrap to 1")

	u, err := repo.GetUserByID(context.Background(), 4)
	require.NoError(t, err)
	assert.Equal(t, 1, u.LastPage, "603+2=605 should wrap to 1")
}

func TestIncrementLastPageBy_NoWrap(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 5})
	require.NoError(t, repo.UpdateUserLastPage(context.Background(), 5, 100))
	newPage, khatm, err := repo.IncrementLastPageBy(context.Background(), 5, 3)
	require.NoError(t, err)
	assert.Equal(t, 103, newPage)
	assert.False(t, khatm)

	u, err := repo.GetUserByID(context.Background(), 5)
	require.NoError(t, err)
	assert.Equal(t, 103, u.LastPage)
}

// --- khatm counting ---

func TestIncrementLastPageBy_FullCircleEarnsKhatm(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 40})
	require.NoError(t, repo.UpdateUserLastPage(context.Background(), 40, 1))

	_, khatm, err := repo.IncrementLastPageBy(context.Background(), 40, reading.TotalQuranPages)
	require.NoError(t, err)
	assert.True(t, khatm, "a full mushaf of confirmed pages from page 1 is a khatm")

	count, err := repo.GetKhatmCount(context.Background(), 40)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestIncrementLastPageBy_PartialCircleIsNotKhatm(t *testing.T) {
	// Onboarded at page 600: the position wraps five pages later, but only five
	// pages were confirmed inside the circle.
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 41})
	require.NoError(t, repo.UpdateUserLastPage(context.Background(), 41, 600))

	newPage, khatm, err := repo.IncrementLastPageBy(context.Background(), 41, 5)
	require.NoError(t, err)
	assert.Equal(t, 1, newPage)
	assert.False(t, khatm)

	count, err := repo.GetKhatmCount(context.Background(), 41)
	require.NoError(t, err)
	assert.Zero(t, count)
}

func TestIncrementLastPageBy_EditingPositionCannotManufactureKhatm(t *testing.T) {
	// UpdateUserLastPage is what the WebApp page picker calls. Jumping to the
	// last page and confirming one page must not award anything.
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 42})
	require.NoError(t, repo.UpdateUserLastPage(context.Background(), 42, reading.MaxPageNumber))

	_, khatm, err := repo.IncrementLastPageBy(context.Background(), 42, 1)
	require.NoError(t, err)
	assert.False(t, khatm)

	count, err := repo.GetKhatmCount(context.Background(), 42)
	require.NoError(t, err)
	assert.Zero(t, count)
}

func TestIncrementLastPageBy_ConcurrentTapsAwardOneKhatm(t *testing.T) {
	// Double tap on the confirm button, or a retried Telegram callback, at the
	// exact moment the circle closes. Both writes must not award a khatm each.
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 44})
	require.NoError(t, repo.UpdateUserLastPage(context.Background(), 44, 1))
	_, _, err := repo.IncrementLastPageBy(context.Background(), 44, reading.TotalQuranPages-1)
	require.NoError(t, err)

	var wg sync.WaitGroup
	results := make([]bool, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, khatm, err := repo.IncrementLastPageBy(context.Background(), 44, 1)
			assert.NoError(t, err)
			results[i] = khatm
		}(i)
	}
	wg.Wait()

	awarded := 0
	for _, khatm := range results {
		if khatm {
			awarded++
		}
	}
	assert.Equal(t, 1, awarded, "exactly one of the two writes should report a khatm")

	count, err := repo.GetKhatmCount(context.Background(), 44)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestIncrementLastPageBy_AccumulatorResetsBetweenCircles(t *testing.T) {
	// Two full passes one page at a time — the second must count too.
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 43})
	require.NoError(t, repo.UpdateUserLastPage(context.Background(), 43, 1))

	for i := 0; i < 2*reading.TotalQuranPages; i++ {
		_, _, err := repo.IncrementLastPageBy(context.Background(), 43, 1)
		require.NoError(t, err)
	}

	count, err := repo.GetKhatmCount(context.Background(), 43)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

// --- GetUserStreak ---

func TestGetUserStreak_ConsecutiveDays(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 20})
	insertReadAt(t, repo, pool, 20, 0) // today
	insertReadAt(t, repo, pool, 20, 1) // yesterday
	insertReadAt(t, repo, pool, 20, 2) // 2 days ago

	streak, err := repo.GetUserStreak(context.Background(), 20)
	require.NoError(t, err)
	assert.Equal(t, 3, streak)
}

func TestGetUserStreak_GapBreaksStreak(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 21})
	insertReadAt(t, repo, pool, 21, 0) // today
	insertReadAt(t, repo, pool, 21, 3) // 3 days ago — gap on days 1 and 2

	streak, err := repo.GetUserStreak(context.Background(), 21)
	require.NoError(t, err)
	assert.Equal(t, 1, streak, "gap should break the streak")
}

func TestGetUserStreak_NoReads(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 22})

	streak, err := repo.GetUserStreak(context.Background(), 22)
	require.NoError(t, err)
	assert.Equal(t, 0, streak)
}

func TestGetUserStreak_YesterdayOnly(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 23})
	insertReadAt(t, repo, pool, 23, 1) // read only yesterday

	streak, err := repo.GetUserStreak(context.Background(), 23)
	require.NoError(t, err)
	assert.Equal(t, 1, streak, "yesterday's read should count — user may not have prayed yet today")
}

func TestGetUserStreak_ZeroPageDayDoesNotHoldStreak(t *testing.T) {
	// Tapping "0"/"Нет" records a confirmation with no pages. It must not extend
	// the streak the way a real read does, so a zero-only day breaks the run.
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 24})
	insertReadAt(t, repo, pool, 24, 0)     // today — real read
	insertZeroReadAt(t, repo, pool, 24, 1) // yesterday — skipped
	insertReadAt(t, repo, pool, 24, 2)     // 2 days ago — real read

	streak, err := repo.GetUserStreak(context.Background(), 24)
	require.NoError(t, err)
	assert.Equal(t, 1, streak, "a zero-page day is a gap, not a link in the streak")
}

func TestGetUserStreak_RealReadCarriesADayThatAlsoHasAZeroTap(t *testing.T) {
	// A user who taps "0" and then actually reads on the same day still read that
	// day: the real confirmation keeps the day in the streak.
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 25})
	insertReadAt(t, repo, pool, 25, 0)     // today — real read
	insertZeroReadAt(t, repo, pool, 25, 1) // yesterday — a zero tap...
	insertReadAt(t, repo, pool, 25, 1)     // ...but also a real read that day

	streak, err := repo.GetUserStreak(context.Background(), 25)
	require.NoError(t, err)
	assert.Equal(t, 2, streak, "the real read carries the day the zero tap shares")
}

// TestGetUserStreak_LocalTimezoneNotUTC reproduces the production bug where a
// user east of UTC reads two consecutive LOCAL days that map onto a single UTC
// calendar date. Under UTC bucketing the two reads collapse into one day and the
// streak is pinned at 1; bucketing by the user's timezone must count two days.
func TestGetUserStreak_LocalTimezoneNotUTC(t *testing.T) {
	repo, pool := newRepo(t)

	loc, err := time.LoadLocation("Asia/Tashkent") // UTC+5, no DST
	require.NoError(t, err)

	insertUser(t, repo, &model.User{ID: 90, City: "Tashkent"})
	insertCity(t, pool, "Tashkent", "Asia/Tashkent")

	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	// Yesterday 06:00 local → UTC (yesterday) 01:00; today 02:00 local → UTC
	// (yesterday) 21:00. Both UTC instants fall on the SAME UTC date, but they
	// are two distinct local days.
	insertReadAtTime(t, repo, pool, 90, today.AddDate(0, 0, -1).Add(6*time.Hour))
	insertReadAtTime(t, repo, pool, 90, today.Add(2*time.Hour))

	streak, err := repo.GetUserStreak(context.Background(), 90)
	require.NoError(t, err)
	assert.Equal(t, 2, streak, "two consecutive local days must count as 2 even when they share a UTC date")
}

// --- GetActiveNonBlockedUserIDs ---

func TestGetActiveNonBlockedUserIDs(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 30})
	insertUser(t, repo, &model.User{ID: 31})
	insertUser(t, repo, &model.User{ID: 32})

	require.NoError(t, repo.SetUserBlocked(context.Background(), 31, true))
	require.NoError(t, repo.SetUserActive(context.Background(), 32, false))

	ids, err := repo.GetActiveNonBlockedUserIDs(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []int64{30}, ids)
}

// --- GetUserIDsWithoutCity ---

func TestGetUserIDsWithoutCity(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 40})                // no city
	insertUser(t, repo, &model.User{ID: 41, City: "Kazan"}) // has city → excluded
	insertUser(t, repo, &model.User{ID: 42})                // no city but blocked → excluded
	require.NoError(t, repo.SetUserBlocked(context.Background(), 42, true))

	ids, err := repo.GetUserIDsWithoutCity(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []int64{40}, ids)
}

// --- GetUserIDsInactive ---

func TestGetUserIDsInactive(t *testing.T) {
	repo, pool := newRepo(t)

	// User 50: read 40 days ago → inactive in the 30-day window
	insertUser(t, repo, &model.User{ID: 50})
	insertReadAt(t, repo, pool, 50, 40)

	// User 51: read today → active, excluded
	insertUser(t, repo, &model.User{ID: 51})
	insertReadAt(t, repo, pool, 51, 0)

	// User 52: never read → excluded (must have ≥1 historical read to qualify as inactive)
	insertUser(t, repo, &model.User{ID: 52})

	ids, err := repo.GetUserIDsInactive(context.Background(), 30)
	require.NoError(t, err)
	assert.Equal(t, []int64{50}, ids)
}

// --- CreateBroadcastTasks ---

func TestCreateBroadcastTasks(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 60})
	insertUser(t, repo, &model.User{ID: 61})
	require.NoError(t, repo.CreateBroadcastTasks(context.Background(), []int64{60, 61}, "hello"))

	var count int
	err := pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM broadcast_tasks WHERE message_text = 'hello'`).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

func TestCreateBroadcastTasks_Empty(t *testing.T) {
	repo, _ := newRepo(t)

	// Empty list is a no-op; must not error
	require.NoError(t, repo.CreateBroadcastTasks(context.Background(), nil, "test"))
}

// --- ResetUserSettings ---

func TestResetUserSettings(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 70})
	require.NoError(t, repo.ResetUserSettings(context.Background(), 70, 1, model.PrayerMaskMaghrib))

	u, err := repo.GetUserByID(context.Background(), 70)
	require.NoError(t, err)
	assert.Equal(t, 1, u.PagesPerPrayer)
	assert.Equal(t, model.PrayerMaskMaghrib, u.EnabledPrayersMask)
}

// --- Sanity checks for real edge cases ---

// Reading twice on the same day must not inflate the streak count.
// The streak query uses DISTINCT DATE(read_at), so duplicates collapse.
func TestGetUserStreak_MultipleReadsOnSameDay(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 80})
	require.NoError(t, repo.TrackReading(context.Background(), 80, 2, 2))
	require.NoError(t, repo.TrackReading(context.Background(), 80, 2, 2))
	require.NoError(t, repo.TrackReading(context.Background(), 80, 2, 2))

	streak, err := repo.GetUserStreak(context.Background(), 80)
	require.NoError(t, err)
	assert.Equal(t, 1, streak, "three reads on same day should be one streak day, not three")
}

// Inserting a duplicate user ID must fail with an error.
// Verifies the PRIMARY KEY constraint is enforced and CreateUser propagates the error.
func TestCreateUser_DuplicateID_ReturnsError(t *testing.T) {
	repo, _ := newRepo(t)

	require.NoError(t, repo.CreateUser(context.Background(), &model.User{ID: 90}))

	err := repo.CreateUser(context.Background(), &model.User{ID: 90})
	assert.Error(t, err, "duplicate user ID must return an error")
}

// A user who read 1 day inside the inactivity window must NOT be considered inactive.
// Stamps the read at 29 days ago (well inside the 30-day active window) to avoid
// millisecond-level clock-skew between the UPDATE and the query.
func TestGetUserIDsInactive_ReadInsideWindowIsNotInactive(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 91})
	require.NoError(t, repo.TrackReading(context.Background(), 91, 1, 1))
	_, err := pool.Exec(context.Background(),
		`UPDATE user_confirmed_read SET read_at = NOW() - INTERVAL '29 days'
		 WHERE id = (SELECT MAX(id) FROM user_confirmed_read WHERE user_id = 91)`)
	require.NoError(t, err)

	ids, err := repo.GetUserIDsInactive(context.Background(), 30)
	require.NoError(t, err)
	assert.NotContains(t, ids, int64(91),
		"read 29 days ago is inside the 30-day window — user should not be inactive")
}

// A user who read 31 days ago (just outside the 30-day window) must appear as inactive.
func TestGetUserIDsInactive_ReadJustOutsideBoundaryIsInactive(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 92})
	require.NoError(t, repo.TrackReading(context.Background(), 92, 1, 1))
	_, err := pool.Exec(context.Background(),
		`UPDATE user_confirmed_read SET read_at = NOW() - INTERVAL '31 days'
		 WHERE id = (SELECT MAX(id) FROM user_confirmed_read WHERE user_id = 92)`)
	require.NoError(t, err)

	ids, err := repo.GetUserIDsInactive(context.Background(), 30)
	require.NoError(t, err)
	assert.Contains(t, ids, int64(92),
		"read 31 days ago is outside the window — user should be inactive")
}

// GetTotalPagesRead with pages_read=0 entries should not count skipped confirmations.
func TestGetTotalPagesRead_SkippedReadingsNotCounted(t *testing.T) {
	repo, _ := newRepo(t)

	insertUser(t, repo, &model.User{ID: 93})
	require.NoError(t, repo.TrackReading(context.Background(), 93, 2, 0)) // skipped
	require.NoError(t, repo.TrackReading(context.Background(), 93, 2, 2)) // read

	total, err := repo.GetTotalPagesRead(context.Background(), 93)
	require.NoError(t, err)
	assert.Equal(t, 2, total, "skipped confirmations (pages_read=0) must not inflate total")
}

// Blocked users must not appear in GetUserIDsInactive results.
func TestGetUserIDsInactive_BlockedUserExcluded(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 94})
	require.NoError(t, repo.TrackReading(context.Background(), 94, 1, 1))
	_, err := pool.Exec(context.Background(),
		`UPDATE user_confirmed_read SET read_at = NOW() - INTERVAL '40 days'
		 WHERE id = (SELECT MAX(id) FROM user_confirmed_read WHERE user_id = 94)`)
	require.NoError(t, err)

	// Block the user after their last read.
	require.NoError(t, repo.SetUserBlocked(context.Background(), 94, true))

	ids, err := repo.GetUserIDsInactive(context.Background(), 30)
	require.NoError(t, err)
	assert.NotContains(t, ids, int64(94), "blocked users must not receive re-engagement messages")
}

// --- streak repair (када) ---

// insertRepairAt records a repair for daysAgo, backdating created_at so the
// cooldown window can be exercised.
func insertRepairAt(t *testing.T, pool *pgxpool.Pool, userID int64, repairedDaysAgo, createdDaysAgo int) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO streak_repairs (user_id, repaired_date, created_at)
		 VALUES ($1, (NOW()::date - $2::int), NOW() - make_interval(days => $3))`,
		userID, repairedDaysAgo, createdDaysAgo,
	)
	require.NoError(t, err)
}

func TestRepairableYesterday_MissedExactlyYesterdayOffAStreak(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 60})
	for _, d := range []int{2, 3, 4} { // read three days, then missed yesterday
		insertReadAt(t, repo, pool, 60, d)
	}

	ok, err := repo.RepairableYesterday(context.Background(), 60)
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestRepairableYesterday_ReadYesterdayIsNothingToRepair(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 61})
	for _, d := range []int{1, 2, 3, 4} {
		insertReadAt(t, repo, pool, 61, d)
	}

	ok, err := repo.RepairableYesterday(context.Background(), 61)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestRepairableYesterday_ShortStreakIsBelowThreshold(t *testing.T) {
	// Two days is not yet a habit; offering an out here teaches skipping.
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 62})
	insertReadAt(t, repo, pool, 62, 2)
	insertReadAt(t, repo, pool, 62, 3)

	ok, err := repo.RepairableYesterday(context.Background(), 62)
	require.NoError(t, err)
	assert.False(t, ok, "streak of 2 is below the threshold of 3")
}

func TestRepairableYesterday_TwoDayGapIsTooDeep(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 63})
	for _, d := range []int{3, 4, 5, 6} { // missed both yesterday and the day before
		insertReadAt(t, repo, pool, 63, d)
	}

	ok, err := repo.RepairableYesterday(context.Background(), 63)
	require.NoError(t, err)
	assert.False(t, ok, "only yesterday is repairable")
}

func TestRepairableYesterday_CooldownBlocksARepeat(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 64})
	for _, d := range []int{2, 3, 4} {
		insertReadAt(t, repo, pool, 64, d)
	}
	insertRepairAt(t, pool, 64, 9, 3) // repaired something 3 days ago

	ok, err := repo.RepairableYesterday(context.Background(), 64)
	require.NoError(t, err)
	assert.False(t, ok, "one repair per 7 days")
}

func TestRepairableYesterday_CooldownExpires(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 65})
	for _, d := range []int{2, 3, 4} {
		insertReadAt(t, repo, pool, 65, d)
	}
	insertRepairAt(t, pool, 65, 30, 20) // last repair 20 days ago

	ok, err := repo.RepairableYesterday(context.Background(), 65)
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestRecordStreakRepair_IsIdempotent(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 66})
	insertReadAt(t, repo, pool, 66, 2)

	first, err := repo.RecordStreakRepair(context.Background(), 66)
	require.NoError(t, err)
	assert.True(t, first)

	second, err := repo.RecordStreakRepair(context.Background(), 66)
	require.NoError(t, err)
	assert.False(t, second, "the same day must not be repaid twice")
}

func TestGetUserStreak_RepairedDayBridgesTheGap(t *testing.T) {
	repo, pool := newRepo(t)

	insertUser(t, repo, &model.User{ID: 67})
	insertReadAt(t, repo, pool, 67, 0) // today
	insertReadAt(t, repo, pool, 67, 2) // and two days ago — yesterday is missing
	insertReadAt(t, repo, pool, 67, 3)

	broken, err := repo.GetUserStreak(context.Background(), 67)
	require.NoError(t, err)
	assert.Equal(t, 1, broken, "without the repair the gap resets the streak")

	_, err = repo.RecordStreakRepair(context.Background(), 67)
	require.NoError(t, err)

	healed, err := repo.GetUserStreak(context.Background(), 67)
	require.NoError(t, err)
	assert.Equal(t, 4, healed, "the repaired day joins today to the earlier run")
}
