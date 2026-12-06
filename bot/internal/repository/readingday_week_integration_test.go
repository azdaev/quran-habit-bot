package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/readingday"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// noonUTCDaysAgo pins a reading to midday of a UTC calendar day. These tests run
// with no city row, so the store buckets by UTC; midday keeps a run near local
// midnight from landing the read in the neighbouring day and flaking the suite.
func noonUTCDaysAgo(daysAgo int) time.Time {
	d := time.Now().UTC().AddDate(0, 0, -daysAgo)
	return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, time.UTC)
}

func todayUTC() time.Time {
	n := time.Now().UTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// --- LastWeek ---

func TestLastWeek_AlwaysReturnsSevenDaysEndingToday(t *testing.T) {
	// The week strip is a fixed-width row: a user with no history still needs
	// seven slots to render, not an empty list.
	repo, pool := newRepo(t)
	insertUser(t, repo, &model.User{ID: 80})

	week, err := readingday.New(pool).LastWeek(context.Background(), 80)
	require.NoError(t, err)
	require.Len(t, week, 7)

	assert.Equal(t, todayUTC(), week[6].Date, "the strip ends on today")
	assert.Equal(t, todayUTC().AddDate(0, 0, -6), week[0].Date, "and starts six days back")

	for i, d := range week {
		assert.Zero(t, d.Pages, "day %d should have no pages", i)
		assert.False(t, d.Repaired, "day %d should not be repaired", i)
	}
	for i := 1; i < len(week); i++ {
		assert.True(t, week[i].Date.After(week[i-1].Date), "days must come oldest first")
	}
}

func TestLastWeek_BucketsPagesByLocalDay(t *testing.T) {
	repo, pool := newRepo(t)
	insertUser(t, repo, &model.User{ID: 81})

	// Two pages today, one three days ago, and one outside the window.
	insertReadAtTime(t, repo, pool, 81, noonUTCDaysAgo(0))
	insertReadAtTime(t, repo, pool, 81, noonUTCDaysAgo(0))
	insertReadAtTime(t, repo, pool, 81, noonUTCDaysAgo(3))
	insertReadAtTime(t, repo, pool, 81, noonUTCDaysAgo(9))

	week, err := readingday.New(pool).LastWeek(context.Background(), 81)
	require.NoError(t, err)
	require.Len(t, week, 7)

	assert.Equal(t, 2, week[6].Pages, "both of today's reads land on today")
	assert.Equal(t, 1, week[3].Pages, "the read three days ago lands three slots back")

	total := 0
	for _, d := range week {
		total += d.Pages
	}
	assert.Equal(t, 3, total, "the read from nine days ago stays outside the week")
}

func TestLastWeek_MarksARepairedDay(t *testing.T) {
	// A repaired day carries no pages but must still show as done — otherwise the
	// strip would contradict the streak it just rescued.
	repo, pool := newRepo(t)
	insertUser(t, repo, &model.User{ID: 82})
	insertRepairAt(t, pool, 82, 1, 0) // yesterday repaid today

	week, err := readingday.New(pool).LastWeek(context.Background(), 82)
	require.NoError(t, err)
	require.Len(t, week, 7)

	yesterday := week[5]
	assert.Equal(t, todayUTC().AddDate(0, 0, -1), yesterday.Date)
	assert.True(t, yesterday.Repaired, "yesterday was paid back")
	assert.Zero(t, yesterday.Pages, "a repair records no pages of its own")
	assert.False(t, week[6].Repaired, "today was not repaired")
}

// --- StreakAtRisk ---

func TestStreakAtRisk_CountsTheRunEndingBeforeYesterday(t *testing.T) {
	// This is the number the repair offer promises to restore, so it must count
	// the run that stopped the day before yesterday — not the current streak,
	// which is zero once yesterday is missed.
	repo, pool := newRepo(t)
	insertUser(t, repo, &model.User{ID: 83})
	for _, d := range []int{2, 3, 4} {
		insertReadAtTime(t, repo, pool, 83, noonUTCDaysAgo(d))
	}

	atRisk, err := readingday.New(pool).StreakAtRisk(context.Background(), 83)
	require.NoError(t, err)
	assert.Equal(t, 3, atRisk)
}

func TestStreakAtRisk_IgnoresAnEarlierDisconnectedRun(t *testing.T) {
	repo, pool := newRepo(t)
	insertUser(t, repo, &model.User{ID: 84})
	// A run that ends the day before yesterday...
	for _, d := range []int{2, 3} {
		insertReadAtTime(t, repo, pool, 84, noonUTCDaysAgo(d))
	}
	// ...and an older, separate run that must not be added to it.
	for _, d := range []int{7, 8, 9} {
		insertReadAtTime(t, repo, pool, 84, noonUTCDaysAgo(d))
	}

	atRisk, err := readingday.New(pool).StreakAtRisk(context.Background(), 84)
	require.NoError(t, err)
	assert.Equal(t, 2, atRisk, "only the run touching the day before yesterday counts")
}

func TestStreakAtRisk_ZeroWhenNothingEndsThere(t *testing.T) {
	repo, pool := newRepo(t)
	insertUser(t, repo, &model.User{ID: 85})
	insertReadAtTime(t, repo, pool, 85, noonUTCDaysAgo(0)) // read today only

	atRisk, err := readingday.New(pool).StreakAtRisk(context.Background(), 85)
	require.NoError(t, err)
	assert.Zero(t, atRisk, "there is no run ending the day before yesterday")
}

func TestStreakAtRisk_CountsARepairedDayAsPartOfTheRun(t *testing.T) {
	// Repairs are unioned into the reading dates everywhere else; the promise the
	// offer makes has to be computed the same way or it would understate the run.
	repo, pool := newRepo(t)
	insertUser(t, repo, &model.User{ID: 86})
	insertReadAtTime(t, repo, pool, 86, noonUTCDaysAgo(2))
	insertReadAtTime(t, repo, pool, 86, noonUTCDaysAgo(4))
	insertRepairAt(t, pool, 86, 3, 10) // day 3 was paid back earlier

	atRisk, err := readingday.New(pool).StreakAtRisk(context.Background(), 86)
	require.NoError(t, err)
	assert.Equal(t, 3, atRisk, "the repaired day joins days 2 and 4 into one run")
}
