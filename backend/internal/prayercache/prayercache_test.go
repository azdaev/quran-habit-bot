package prayercache

import (
	"testing"
	"time"
)

func TestPickCurrentPrayer(t *testing.T) {
	// 2026-05-10, prayer times in UTC for a fictional location.
	prayers := map[string]time.Time{
		"fajr":    time.Date(2026, 5, 10, 1, 30, 0, 0, time.UTC),  // 04:30 local
		"dhuhr":   time.Date(2026, 5, 10, 9, 0, 0, 0, time.UTC),   // 12:00 local
		"asr":     time.Date(2026, 5, 10, 12, 30, 0, 0, time.UTC), // 15:30 local
		"maghrib": time.Date(2026, 5, 10, 16, 0, 0, 0, time.UTC),  // 19:00 local
		"isha":    time.Date(2026, 5, 10, 18, 0, 0, 0, time.UTC),  // 21:00 local
	}

	cases := []struct {
		name string
		now  time.Time
		want string
	}{
		{"pre-fajr → isha (yesterday carry-over)", time.Date(2026, 5, 10, 0, 30, 0, 0, time.UTC), "isha"},
		{"exactly at fajr", prayers["fajr"], "fajr"},
		{"after fajr before dhuhr", time.Date(2026, 5, 10, 5, 0, 0, 0, time.UTC), "fajr"},
		{"between dhuhr and asr", time.Date(2026, 5, 10, 11, 0, 0, 0, time.UTC), "dhuhr"},
		{"between asr and maghrib", time.Date(2026, 5, 10, 14, 0, 0, 0, time.UTC), "asr"},
		{"between maghrib and isha", time.Date(2026, 5, 10, 17, 0, 0, 0, time.UTC), "maghrib"},
		{"after isha", time.Date(2026, 5, 10, 22, 0, 0, 0, time.UTC), "isha"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := pickCurrentPrayer(prayers, tc.now)
			if got != tc.want {
				t.Errorf("pickCurrentPrayer(now=%s) = %q, want %q", tc.now.Format(time.RFC3339), got, tc.want)
			}
		})
	}
}

func TestPickCurrentPrayer_EmptyMap(t *testing.T) {
	// Cache failure or missing data — caller still gets a sensible default.
	got := pickCurrentPrayer(map[string]time.Time{}, time.Date(2026, 5, 10, 14, 0, 0, 0, time.UTC))
	if got != "isha" {
		t.Errorf("empty prayers should fall back to isha, got %q", got)
	}
}

func TestPickCurrentPrayer_PartialDay(t *testing.T) {
	// Some prayers missing (e.g. high-latitude edge case): still picks the latest passed.
	prayers := map[string]time.Time{
		"fajr":  time.Date(2026, 5, 10, 1, 0, 0, 0, time.UTC),
		"dhuhr": time.Date(2026, 5, 10, 9, 0, 0, 0, time.UTC),
	}
	now := time.Date(2026, 5, 10, 18, 0, 0, 0, time.UTC)
	if got := pickCurrentPrayer(prayers, now); got != "dhuhr" {
		t.Errorf("partial day at evening should return latest passed (dhuhr), got %q", got)
	}
}
