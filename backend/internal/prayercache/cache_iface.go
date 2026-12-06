package prayercache

import (
	"context"
	"time"
)

// Cache is the interface wrapping prayer time lookups.
// *PrayerCache implements this; use it in tests to inject a stub.
type Cache interface {
	GetPrayerTime(ctx context.Context, lat, lng float64, date, prayerName string) (time.Time, error)
	GetDayPrayers(ctx context.Context, lat, lng float64, date string, filterFuture bool) (map[string]time.Time, error)
	CurrentPrayerAt(ctx context.Context, lat, lng float64, now time.Time) (string, error)
	PrefetchNextMonthIfNeeded(ctx context.Context, lat, lng float64)
}
