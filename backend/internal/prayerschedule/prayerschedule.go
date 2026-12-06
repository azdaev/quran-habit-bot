package prayerschedule

import (
	"context"
	"fmt"
	"time"

	"github.com/azdaev/quran-habit-bot/backend/internal/prayercache"
)

// NextPrayerOccurrence returns the first strictly future UTC occurrence of the
// requested prayer across today and the next two local-date buckets.
func NextPrayerOccurrence(ctx context.Context, cache prayercache.Cache, lat, lng float64, prayerName string, now time.Time) (time.Time, error) {
	for offset := 0; offset <= 2; offset++ {
		dateStr := now.AddDate(0, 0, offset).Format("2006-01-02")
		pt, err := cache.GetPrayerTime(ctx, lat, lng, dateStr, prayerName)
		if err != nil {
			continue
		}
		if pt.After(now) {
			return pt, nil
		}
	}
	return time.Time{}, fmt.Errorf("no upcoming %s occurrence found", prayerName)
}

// UpcomingPrayerTimes returns the first strictly future UTC occurrence for each
// prayer available across today and tomorrow.
func UpcomingPrayerTimes(ctx context.Context, cache prayercache.Cache, lat, lng float64, now time.Time) (map[string]time.Time, error) {
	prayerMap, err := cache.GetDayPrayers(ctx, lat, lng, now.Format("2006-01-02"), true)
	if err != nil {
		return nil, err
	}

	tomorrowMap, err := cache.GetDayPrayers(ctx, lat, lng, now.AddDate(0, 0, 1).Format("2006-01-02"), true)
	if err != nil {
		return prayerMap, nil
	}

	for name, t := range tomorrowMap {
		if _, ok := prayerMap[name]; !ok {
			prayerMap[name] = t
		}
	}
	return prayerMap, nil
}
