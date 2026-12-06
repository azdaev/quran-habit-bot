package producer

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/azdaev/quran-habit-bot/backend/internal/models"
	"github.com/azdaev/quran-habit-bot/backend/internal/prayercache"
	"github.com/azdaev/quran-habit-bot/backend/internal/services"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testProducer() *Producer {
	log := logrus.New()
	log.SetLevel(logrus.ErrorLevel)
	return &Producer{log: log}
}

func futureTime(d time.Duration) time.Time {
	return time.Now().UTC().Add(d)
}

func TestCreateTasksForUserFromMap_EnabledPrayersOnly(t *testing.T) {
	user := &models.User{
		ID:                 1,
		EnabledPrayersMask: models.PrayerMaskMaghrib,
	}
	prayerMap := map[string]time.Time{
		"fajr":    futureTime(1 * time.Hour),
		"dhuhr":   futureTime(2 * time.Hour),
		"asr":     futureTime(3 * time.Hour),
		"maghrib": futureTime(4 * time.Hour),
		"isha":    futureTime(5 * time.Hour),
	}

	tasks := testProducer().createTasksForUserFromMap(user, prayerMap)

	require.Len(t, tasks, 1)
	assert.Equal(t, models.PrayerMaghrib, tasks[0].PrayerName)
	assert.Equal(t, int64(1), tasks[0].UserID)
	assert.Equal(t, models.PrayerTaskStatusPending, tasks[0].Status)
}

func TestCreateTasksForUserFromMap_AllPrayers(t *testing.T) {
	user := &models.User{
		ID:                 2,
		EnabledPrayersMask: models.PrayerMaskAll,
	}
	prayerMap := map[string]time.Time{
		"fajr":    futureTime(1 * time.Hour),
		"dhuhr":   futureTime(2 * time.Hour),
		"asr":     futureTime(3 * time.Hour),
		"maghrib": futureTime(4 * time.Hour),
		"isha":    futureTime(5 * time.Hour),
	}

	tasks := testProducer().createTasksForUserFromMap(user, prayerMap)

	assert.Len(t, tasks, 5)
}

func TestCreateTasksForUserFromMap_SkipsPastPrayers(t *testing.T) {
	user := &models.User{
		ID:                 3,
		EnabledPrayersMask: models.PrayerMaskAll,
	}
	// Only fajr is in the future; the rest are in the past
	prayerMap := map[string]time.Time{
		"fajr":    futureTime(1 * time.Hour),
		"dhuhr":   time.Now().UTC().Add(-3 * time.Hour),
		"asr":     time.Now().UTC().Add(-2 * time.Hour),
		"maghrib": time.Now().UTC().Add(-1 * time.Hour),
		"isha":    time.Now().UTC().Add(-30 * time.Minute),
	}

	tasks := testProducer().createTasksForUserFromMap(user, prayerMap)

	require.Len(t, tasks, 1)
	assert.Equal(t, models.PrayerFajr, tasks[0].PrayerName)
}

func TestCreateTasksForUserFromMap_NoPrayers(t *testing.T) {
	user := &models.User{
		ID:                 4,
		EnabledPrayersMask: 0, // nothing enabled
	}
	prayerMap := map[string]time.Time{
		"fajr":    futureTime(1 * time.Hour),
		"maghrib": futureTime(4 * time.Hour),
	}

	tasks := testProducer().createTasksForUserFromMap(user, prayerMap)

	assert.Empty(t, tasks)
}

func TestCreateTasksForUserFromMap_MissingPrayerInMap(t *testing.T) {
	user := &models.User{
		ID:                 5,
		EnabledPrayersMask: models.PrayerMaskFajr | models.PrayerMaskMaghrib,
	}
	// Maghrib missing from map
	prayerMap := map[string]time.Time{
		"fajr": futureTime(1 * time.Hour),
	}

	tasks := testProducer().createTasksForUserFromMap(user, prayerMap)

	require.Len(t, tasks, 1)
	assert.Equal(t, models.PrayerFajr, tasks[0].PrayerName)
}

func TestCreateTasksForUserFromMap_TaskFields(t *testing.T) {
	user := &models.User{
		ID:                 6,
		EnabledPrayersMask: models.PrayerMaskIsha,
	}
	ishaTime := futureTime(6 * time.Hour)
	prayerMap := map[string]time.Time{"isha": ishaTime}

	tasks := testProducer().createTasksForUserFromMap(user, prayerMap)

	require.Len(t, tasks, 1)
	t.Run("scheduled time matches prayer time", func(t *testing.T) {
		assert.Equal(t, ishaTime, tasks[0].ScheduledTime)
	})
	t.Run("status is pending", func(t *testing.T) {
		assert.Equal(t, models.PrayerTaskStatusPending, tasks[0].Status)
	})
	t.Run("created_at is set", func(t *testing.T) {
		assert.False(t, tasks[0].CreatedAt.IsZero())
	})
}

// --- east-of-UTC regression (summer Fajr) ---

type fakeGeocoder struct{ lat, lng float64 }

func (f *fakeGeocoder) GetCoordinates(_ context.Context, _ string) (*services.Coordinates, error) {
	return &services.Coordinates{Lat: f.lat, Lng: f.lng}, nil
}

// fakeDayCache serves prayer times keyed by local calendar date (like the real
// cache) and replicates its filterFuture behavior.
type fakeDayCache struct {
	days map[string]map[string]time.Time
}

func (f *fakeDayCache) GetDayPrayers(_ context.Context, _, _ float64, date string, filterFuture bool) (map[string]time.Time, error) {
	day, ok := f.days[date]
	if !ok {
		return nil, fmt.Errorf("no data for date %s", date)
	}
	now := time.Now().UTC()
	result := make(map[string]time.Time, len(day))
	for name, t := range day {
		if filterFuture && !t.After(now) {
			continue
		}
		result[name] = t
	}
	return result, nil
}

func (f *fakeDayCache) GetPrayerTime(_ context.Context, _, _ float64, date, prayerName string) (time.Time, error) {
	day, ok := f.days[date]
	if !ok {
		return time.Time{}, fmt.Errorf("no data for date %s", date)
	}
	t, ok := day[prayerName]
	if !ok {
		return time.Time{}, fmt.Errorf("prayer %q not found for %s", prayerName, date)
	}
	return t, nil
}

func (f *fakeDayCache) CurrentPrayerAt(_ context.Context, _, _ float64, _ time.Time) (string, error) {
	return "", fmt.Errorf("not implemented")
}
func (f *fakeDayCache) PrefetchNextMonthIfNeeded(_ context.Context, _, _ float64) {}

var (
	_ prayercache.Cache = (*fakeDayCache)(nil)
	_ services.Geocoder = (*fakeGeocoder)(nil)
)

// TestCreateTasksForCity_EastOfUTCFajr reproduces the summer-Fajr bug for cities
// east of UTC: the cache keys prayers by LOCAL date but stores UTC instants, so
// Kazan's Fajr at 01:30 local (UTC+3) lands at 22:30 UTC the PREVIOUS day. A
// producer run during the UTC day must fall through to tomorrow's local-date
// entry, otherwise Fajr tasks are never created at all.
func TestCreateTasksForCity_EastOfUTCFajr(t *testing.T) {
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	tomorrow := now.AddDate(0, 0, 1).Format("2006-01-02")

	cache := &fakeDayCache{days: map[string]map[string]time.Time{
		// Today's local-date entry: fajr already passed in UTC terms, maghrib ahead.
		today: {
			"fajr":    now.Add(-2 * time.Hour),
			"maghrib": now.Add(6 * time.Hour),
		},
		// Tomorrow's local-date entry: tonight's fajr (UTC) + tomorrow's maghrib.
		tomorrow: {
			"fajr":    now.Add(22 * time.Hour),
			"maghrib": now.Add(30 * time.Hour),
		},
	}}

	p := testProducer()
	p.geocodingService = &fakeGeocoder{lat: 55.79, lng: 49.11} // Kazan
	p.prayerCache = cache

	users := []*models.User{{
		ID:                 1,
		EnabledPrayersMask: models.PrayerMaskFajr | models.PrayerMaskMaghrib,
	}}

	tasks, err := p.createTasksForCity(context.Background(), "казань", users)
	require.NoError(t, err)

	byName := make(map[models.PrayerName]time.Time, len(tasks))
	for _, task := range tasks {
		byName[task.PrayerName] = task.ScheduledTime
	}

	require.Contains(t, byName, models.PrayerFajr, "fajr task must be created from tomorrow's local-date entry")
	assert.Equal(t, now.Add(22*time.Hour), byName[models.PrayerFajr], "fajr must use tonight's upcoming UTC instant")
	require.Contains(t, byName, models.PrayerMaghrib)
	assert.Equal(t, now.Add(6*time.Hour), byName[models.PrayerMaghrib], "maghrib must keep today's entry")
}

func TestCreateTasksForUserFromMap_DaytimeMask(t *testing.T) {
	// Dhuhr + Asr + Maghrib
	user := &models.User{
		ID:                 7,
		EnabledPrayersMask: models.PrayerMaskDhuhr | models.PrayerMaskAsr | models.PrayerMaskMaghrib,
	}
	prayerMap := map[string]time.Time{
		"fajr":    futureTime(1 * time.Hour),
		"dhuhr":   futureTime(2 * time.Hour),
		"asr":     futureTime(3 * time.Hour),
		"maghrib": futureTime(4 * time.Hour),
		"isha":    futureTime(5 * time.Hour),
	}

	tasks := testProducer().createTasksForUserFromMap(user, prayerMap)

	assert.Len(t, tasks, 3)
	names := make([]models.PrayerName, len(tasks))
	for i, tk := range tasks {
		names[i] = tk.PrayerName
	}
	assert.Contains(t, names, models.PrayerDhuhr)
	assert.Contains(t, names, models.PrayerAsr)
	assert.Contains(t, names, models.PrayerMaghrib)
	assert.NotContains(t, names, models.PrayerFajr)
	assert.NotContains(t, names, models.PrayerIsha)
}
